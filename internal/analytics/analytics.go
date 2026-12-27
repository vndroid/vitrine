// Package analytics tells Google Analytics how often folders are opened and
// files are downloaded. The server sends the events with the Measurement
// Protocol, so they also count visitors whose browser blocks the script of
// Google. They are only counts: nothing in them tells visitors apart.
package analytics

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"sync/atomic"
	"time"
)

// endpoint is a variable, so a build for tests can have another one.
var endpoint = "https://www.google-analytics.com/mp/collect"

const (
	// clientID is the visitor that Google Analytics needs for each event. It is
	// the same for all of them: the server does not count visitors, and its
	// events don't change the numbers of those that the script counts. Google
	// only takes "<number>.<number>", and does not say so when it is wrong.
	clientID = "1000000000.1000000000"

	maxEvents = 25 // in one request, a limit of Google
	maxQueue  = 1000
	interval  = 10 * time.Second
	timeout   = 5 * time.Second
)

// placeholder is the ID in the default options.
const placeholder = "G-0000000000"

var reID = regexp.MustCompile(`^G-[A-Z0-9]{4,20}$`)

// ValidID reports whether events can be sent to a measurement ID.
func ValidID(id string) bool { return id != placeholder && reID.MatchString(id) }

// Event is something that happened, with parameters that Google Analytics
// knows, like "page_location".
type Event struct {
	Name   string            `json:"name"`
	Params map[string]string `json:"params"`
	// Country has two letters, or is empty. It is the only thing that the
	// events tell about a visitor.
	Country string `json:"-"`
}

// Reporter collects events and sends them every few seconds. A nil Reporter
// does nothing.
type Reporter struct {
	// Endpoint is the address of Google, only tests change it
	Endpoint string
	secret   string
	id       func() string
	client   *http.Client
	log      *slog.Logger
	queue    chan Event
	lost     atomic.Int64
	// waiting are the events from the queue that are not sent yet
	waiting []Event
	// failing is the reason why the last events could not be sent
	failing string
}

// New returns a Reporter for the API secret of a data stream. The measurement
// ID is asked for each time, because the configuration can change.
func New(secret string, id func() string, log *slog.Logger) *Reporter {
	return &Reporter{
		Endpoint: endpoint, secret: secret, id: id, log: log,
		client: &http.Client{
			Timeout:       timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		queue: make(chan Event, maxQueue),
	}
}

// Add notes an event. It never waits: when too many are in the queue, the
// event is lost.
func (r *Reporter) Add(ev Event) {
	if r == nil {
		return
	}
	select {
	case r.queue <- ev:
	default:
		r.lost.Add(1)
	}
}

// Run sends the events until ctx is done, and then the last ones within the
// given time.
func (r *Reporter) Run(ctx context.Context, last time.Duration) {
	if r == nil {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			r.flush(ctx)
		case <-ctx.Done():
			lastCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), last)
			defer cancel()
			r.flush(lastCtx)
			return
		}
	}
}

// flush sends what is in the queue. Events that can't be sent are dropped:
// a number that is a bit too low is better than a server full of them.
func (r *Reporter) flush(ctx context.Context) {
	if lost := r.lost.Swap(0); lost > 0 {
		r.log.Warn("google analytics: too many events at once, some are not counted", "events", lost)
	}
	for range len(r.queue) {
		r.waiting = append(r.waiting, <-r.queue)
	}
	// once ctx is done, the rest is for the last requests
	for len(r.waiting) > 0 && ctx.Err() == nil {
		err := r.send(ctx, r.next())
		if err != nil && ctx.Err() == nil {
			r.waiting = nil // Google can't be reached, or refuses them all
		}
		if errors.Is(err, context.Canceled) {
			return // the program ends
		}
		reason := ""
		if err != nil {
			reason = err.Error()
		}
		// once for each reason, not every few seconds
		if reason != r.failing {
			if err != nil {
				r.log.Warn("google analytics: folders and downloads are not counted", "err", reason)
			} else {
				r.log.Info("google analytics: folders and downloads are counted again")
			}
			r.failing = reason
		}
	}
}

// next takes the events for one request: they have to be from one country.
func (r *Reporter) next() []Event {
	country := r.waiting[0].Country
	var events, others []Event
	for _, ev := range r.waiting {
		if len(events) < maxEvents && ev.Country == country {
			events = append(events, ev)
		} else {
			others = append(others, ev)
		}
	}
	r.waiting = others
	return events
}

type payload struct {
	ClientID string    `json:"client_id"`
	Consent  consent   `json:"consent"`
	Location *location `json:"user_location,omitempty"`
	Events   []Event   `json:"events"`
}

type location struct {
	Country string `json:"country_id"`
}

type consent struct {
	AdUserData        string `json:"ad_user_data"`
	AdPersonalization string `json:"ad_personalization"`
}

func (r *Reporter) send(ctx context.Context, events []Event) error {
	id := r.id()
	if !ValidID(id) {
		return errors.New(`"google-tag-id.id" is not a measurement ID`)
	}
	p := payload{ClientID: clientID, Consent: consent{"DENIED", "DENIED"}, Events: events}
	if country := events[0].Country; country != "" {
		p.Location = &location{country}
	}
	body, err := json.Marshal(p)
	if err != nil {
		return err
	}
	query := url.Values{"measurement_id": {id}, "api_secret": {r.secret}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.Endpoint+"?"+query.Encode(), bytes.NewReader(body))
	if err != nil {
		return errors.New("the request can't be made") // err has the address with the secret
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "vitrine")
	res, err := r.client.Do(req)
	if err != nil {
		return Reason(err)
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	if res.StatusCode >= 300 {
		return fmt.Errorf("google answers with status %d", res.StatusCode)
	}
	return nil
}

// Reason returns why a request failed, without its address: that has the API
// secret, or what the script of Google knows about a visitor.
func Reason(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
