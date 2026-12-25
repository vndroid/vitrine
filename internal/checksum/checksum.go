// Package checksum calculates the SHA-256 of files in the background. A large
// file on a slow disk takes longer than a proxy waits for an answer, so a
// client asks for the state until the result is there.
package checksum

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// a calculation stops when nobody asked for it for so long
	maxIdle = 5 * time.Second
	// Failed ones are forgotten after this time, so they can be tried again. So
	// is the result of a file that was just written: a second change within the
	// resolution of its times would not show.
	keepShort  = 5 * time.Second
	settleTime = 2 * time.Second
	maxResults = 10000
	bufferSize = 1 << 20
)

var (
	// ErrBusy: too many files are read at the same time.
	ErrBusy = errors.New("checksum: too many calculations")
	// ErrChanged: the file was written to in the meantime.
	ErrChanged = errors.New("checksum: the file changed")
)

// State of a calculation.
type State struct {
	Size int64  `json:"size"`
	Done int64  `json:"done"`          // bytes read so far
	Sum  string `json:"sum,omitempty"` // when it is finished
}

type job struct {
	info  os.FileInfo
	fresh bool // the file was just written
	read  atomic.Int64
	asked atomic.Int64 // when somebody asked last, unix nanoseconds
	done  chan struct{}
	// written before done is closed
	sum string
	err error
}

// Service calculates checksums and remembers them until it is restarted.
type Service struct {
	// Same reports whether a file is still the same version of itself.
	Same func(a, b os.FileInfo) bool

	mu   sync.Mutex
	jobs map[string]*job
}

// New returns a Service.
func New(same func(a, b os.FileInfo) bool) *Service {
	return &Service{Same: same, jobs: map[string]*job{}}
}

// Get returns the state of the checksum of f after at most the time wait. It
// starts the calculation if there is none, if acquire allows it. Get takes over
// f and closes it. The name identifies the file.
func (s *Service) Get(name string, f *os.File, wait time.Duration, acquire func() (func(), bool)) (State, error) {
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return State{}, err
	}
	s.mu.Lock()
	j := s.jobs[name]
	if j == nil || !s.Same(j.info, info) {
		release, ok := acquire()
		if !ok {
			s.mu.Unlock()
			f.Close()
			return State{}, ErrBusy
		}
		s.makeRoom()
		j = &job{info: info, fresh: time.Since(info.ModTime()) < settleTime, done: make(chan struct{})}
		j.asked.Store(time.Now().UnixNano())
		s.jobs[name] = j
		go s.run(name, j, f, release)
	} else {
		f.Close()
		j.asked.Store(time.Now().UnixNano())
	}
	s.mu.Unlock()

	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-j.done:
		return State{Size: info.Size(), Done: info.Size(), Sum: j.sum}, j.err
	case <-timer.C:
		return State{Size: info.Size(), Done: j.read.Load()}, nil
	}
}

// makeRoom forgets results, any of them: they can be calculated again.
func (s *Service) makeRoom() {
	for name, j := range s.jobs {
		if len(s.jobs) < maxResults {
			return
		}
		select {
		case <-j.done:
			delete(s.jobs, name)
		default:
		}
	}
}

func (s *Service) run(name string, j *job, f *os.File, release func()) {
	j.sum, j.err = s.sum(name, j, f)
	f.Close()
	release()
	close(j.done)
	if j.err != nil || j.fresh {
		time.AfterFunc(keepShort, func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.jobs[name] == j {
				delete(s.jobs, name)
			}
		})
	}
}

var errAbandoned = errors.New("checksum: nobody waits for it")

// abandon forgets a calculation that nobody asked for lately. The next one who
// asks starts a new one.
func (s *Service) abandon(name string, j *job) bool {
	isIdle := func() bool { return time.Since(time.Unix(0, j.asked.Load())) > maxIdle }
	if !isIdle() {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !isIdle() {
		return false
	}
	if s.jobs[name] == j {
		delete(s.jobs, name)
	}
	return true
}

func (s *Service) sum(name string, j *job, f *os.File) (string, error) {
	h := sha256.New()
	buf := make([]byte, bufferSize)
	for {
		n, err := f.Read(buf)
		h.Write(buf[:n])
		if j.read.Add(int64(n)) > j.info.Size() {
			return "", ErrChanged
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		if s.abandon(name, j) {
			return "", errAbandoned
		}
	}
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if j.read.Load() != j.info.Size() || !s.Same(j.info, info) {
		return "", ErrChanged
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
