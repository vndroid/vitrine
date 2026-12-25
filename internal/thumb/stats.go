package thumb

import "github.com/vndroid/vitrine/internal/metrics"

// Stats counts what became of the requests for thumbnails of a category.
type Stats struct {
	Cached  metrics.Counter   // the cache had it
	Created metrics.Histogram // how long it took, with the time in the queue
	Failed  metrics.Counter   // a broken file, no converter, or too many at once
}

// Stats returns the counts of a category: "img", "mov" or "doc".
func (s *Service) Stats(category string) *Stats { return s.stats[category] }

// Waiting returns how many thumbnails wait for others to be finished.
func (s *Service) Waiting() int64 { return max(s.waiting.Load(), 0) }

// Usage returns the size of the cache and its limit in bytes.
func (s *Service) Usage() (used, limit int64) {
	s.usageMu.Lock()
	defer s.usageMu.Unlock()
	s.loadUsage()
	return s.usage, s.maxBytes()
}
