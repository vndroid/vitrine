package tree

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/vndroid/vitrine/internal/config"
	"github.com/vndroid/vitrine/web"
)

// sizeTree has the folders /a/1 to /a/4 and /b, whose sizes take some time.
func sizeTree(t *testing.T, wait time.Duration) (tr *Tree, asked func() []string) {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"a/1", "a/2", "a/3", "a/4", "b"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := config.Load("", web.Conf())
	if err != nil {
		t.Fatal(err)
	}
	tr, err = New(root, cfg)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var paths []string
	tr.sizeOf = func(path string) *int64 {
		mu.Lock()
		rel, _ := filepath.Rel(tr.Root(), path)
		paths = append(paths, rel)
		mu.Unlock()
		time.Sleep(wait)
		size := int64(5)
		return &size
	}
	return tr, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(paths)
	}
}

func sizesOf(items []*Item) (known int) {
	for _, it := range items {
		if it.Size != nil {
			known++
		}
	}
	return known
}

func TestFolderSizesHaveOneLimit(t *testing.T) {
	tr, _ := sizeTree(t, 200*time.Millisecond)
	path := filepath.Join(tr.Root(), "a")
	start := time.Now()
	_, items, _ := tr.Listing(path, 300*time.Millisecond)
	if took := time.Since(start); took > 600*time.Millisecond {
		t.Errorf("took %v", took)
	}
	if n := sizesOf(items); len(items) != 4 || n != 1 || items[0].Size == nil {
		t.Errorf("%d sizes of %d folders, want the one of the first", n, len(items))
	}
	// the second one is calculated to its end although nobody waits for it
	time.Sleep(200 * time.Millisecond)
	if _, items, _ = tr.Listing(path, 0); sizesOf(items) != 2 {
		t.Errorf("%d sizes afterwards, want 2", sizesOf(items))
	}
	if _, items, _ = tr.Listing(path, 5*time.Second); sizesOf(items) != 4 {
		t.Errorf("%d sizes in the end, want 4", sizesOf(items))
	}
}

func TestFolderSizesAreShared(t *testing.T) {
	tr, asked := sizeTree(t, 50*time.Millisecond)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if items := tr.Items("/a/", 1); sizesOf(items) != len(items) {
				t.Errorf("%d sizes of %d folders", sizesOf(items), len(items))
			}
		})
	}
	wg.Wait()
	// each of them once, the shown folder before its parents
	want := []string{"a/1", "a/2", "a/3", "a/4", "a", "b", "."}
	if got := asked(); !slices.Equal(got, want) {
		t.Errorf("calculated %v, want %v", got, want)
	}
	if tr.Listing(filepath.Join(tr.Root(), "a"), time.Second); len(asked()) != len(want) {
		t.Error("calculated again")
	}
}
