package tree

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// MaxSizeWait is how long a request waits for the sizes of its folders, all
// of them together.
const MaxSizeWait = 10 * time.Second

const (
	folderSizeTTL     = time.Minute
	folderSizeTimeout = 10 * time.Second // for one folder
	maxSizeCache      = 10000
)

type sizeEntry struct {
	size    *int64
	expires time.Time
}

// sizeJob calculates the size of a folder, once for all requests that wait
// for it. It goes on without them, so the next request has the size.
type sizeJob struct {
	done chan struct{}
	size *int64 // when done
}

// addFolderSizes sets the sizes of the folders among the items if "foldersize" is
// enabled. After sizeWait the other folders stay without one.
func (t *Tree) addFolderSizes(items []*Item, sizeWait time.Duration) {
	if !t.cfg.Bool("foldersize.enabled", false) {
		return
	}
	until := time.Now().Add(sizeWait)
	for _, it := range items {
		if it.IsFolder {
			it.Size = t.folderSize(it.Path, until)
		}
	}
}

// folderSize returns the size of a folder, or nil if it is not known in time.
// It is cached for a short time since it walks the whole subtree.
func (t *Tree) folderSize(path string, until time.Time) *int64 {
	t.sizeMu.Lock()
	now := time.Now()
	if e, ok := t.sizeCache[path]; ok && now.Before(e.expires) {
		t.sizeMu.Unlock()
		return e.size
	}
	if !now.Before(until) {
		t.sizeMu.Unlock()
		return nil
	}
	job, ok := t.sizeJobs[path]
	if !ok {
		job = &sizeJob{done: make(chan struct{})}
		t.sizeJobs[path] = job
		go t.runSizeJob(path, job)
	}
	t.sizeMu.Unlock()

	timer := time.NewTimer(until.Sub(now))
	defer timer.Stop()
	select {
	case <-job.done:
		return job.size
	case <-timer.C:
		return nil
	}
}

func (t *Tree) runSizeJob(path string, job *sizeJob) {
	switch {
	case t.sizeOf != nil:
		job.size = t.sizeOf(path)
	case t.cfg.String("foldersize.type", "") == "shell-du":
		job.size = duSize(path)
	default:
		job.size = walkSize(path)
	}
	t.sizeMu.Lock()
	t.storeSize(path, job.size)
	delete(t.sizeJobs, path)
	t.sizeMu.Unlock()
	close(job.done)
}

func (t *Tree) storeSize(path string, size *int64) {
	now := time.Now()
	if len(t.sizeCache) >= maxSizeCache {
		for k, e := range t.sizeCache {
			if now.After(e.expires) {
				delete(t.sizeCache, k)
			}
		}
		if len(t.sizeCache) >= maxSizeCache {
			t.sizeCache = map[string]sizeEntry{}
		}
	}
	t.sizeCache[path] = sizeEntry{size, now.Add(folderSizeTTL)}
}

// walkSize sums up the sizes of all regular files below path. Symbolic
// links are not followed, so link cycles can't loop.
func walkSize(path string) *int64 {
	var total int64
	deadline := time.Now().Add(folderSizeTimeout)
	// the folder itself may be a link, WalkDir wouldn't descend into it
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	err := filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if time.Now().After(deadline) {
			return context.DeadlineExceeded
		}
		if d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				total += fi.Size()
			}
		}
		return nil
	})
	if err != nil {
		return nil
	}
	return &total
}

// duSize runs "du -sb" (GNU coreutils). Symbolic links inside the folder are
// not followed ("-L" would add the size of what they point to, also outside
// of the root and in hidden folders, to a size every visitor sees); the
// folder itself may be a link, like for walkSize.
func duSize(path string) *int64 {
	ctx, cancel := context.WithTimeout(context.Background(), folderSizeTimeout)
	defer cancel()
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	out, err := exec.CommandContext(ctx, "du", "-sb", "--", path).Output()
	// du fails when it can't read one of the subfolders, but it goes on and
	// prints the size of the others, which is what walkSize counts
	var exit *exec.ExitError
	if err != nil && (ctx.Err() != nil || !errors.As(err, &exit)) {
		return nil
	}
	field, _, _ := bytes.Cut(out, []byte("\t"))
	n, err := strconv.ParseInt(strings.TrimSpace(string(field)), 10, 64)
	if err != nil {
		return nil
	}
	return &n
}
