package source

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// Collector uses only the catalog's endpoints. Proxy is optional and is used
// only after direct retrieval fails. History supplies previously published items.
type Collector struct {
	Direct     *http.Client
	Proxy      *http.Client
	History    func(context.Context, time.Time) (History, error)
	Location   *time.Location
	CutoffHour int
	sources    []newsSource
}

// NewProxyClient validates an optional proxy URL (http, https, or socks5)
// without logging credentials in returned errors.
func NewProxyClient(rawURL string) (*http.Client, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, nil
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return nil, errors.New("invalid proxy URL")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil, errors.New("unsupported proxy scheme")
	}
	return &http.Client{
		Transport: &http.Transport{
			Proxy:             http.ProxyURL(u),
			DisableKeepAlives: true,
		},
	}, nil
}

type sourceResult struct {
	Source string      `json:"source"`
	Status string      `json:"status"`
	Items  []Candidate `json:"items,omitempty"`
	Older  []Candidate `json:"older,omitempty"`
}

func (c Collector) catalog() []newsSource {
	if c.sources != nil {
		return c.sources
	}
	return slices.Concat(officialIndexes, discoverySources, newsSources)
}

func prioritize(items []Candidate) {
	// Bucket once: scoring runs several expressions over each headline.
	var group [3][]Candidate
	for _, item := range items {
		n := newsPriority(item)
		group[n] = append(group[n], item)
	}
	for i := len(group) - 1; i >= 0; i-- {
		items = items[copy(items, group[i]):]
	}
}

type httpFailure int

func (e httpFailure) Error() string { return fmt.Sprintf("feed HTTP %d", e) }

// Never persist raw transport errors. They may contain proxy credentials.
func sourceStatus(err error) string {
	var status httpFailure
	var network *url.Error
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, errRateLimited):
		return "rate_limited"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.As(err, &status):
		if status >= 500 {
			return "http_5xx"
		}
		if status >= 400 {
			return "http_4xx"
		}
		return "other"
	case errors.As(err, &network):
		return "network"
	default:
		return "parse"
	}
}

func (c Collector) fetch(ctx context.Context, s newsSource, now, cutoff time.Time) sourceResult {
	r := sourceResult{Source: s.name}
	direct := ctx
	if c.Proxy != nil && strings.HasPrefix(s.feed, "https://github.com/") {
		var cancel context.CancelFunc
		direct, cancel = context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
	}
	var err error
	r.Items, err = s.fetchWindow(direct, now, cutoff, c.Direct, &r.Older)
	if err != nil && !errors.Is(err, errRateLimited) && c.Proxy != nil && ctx.Err() == nil {
		r.Older = nil
		r.Items, err = s.fetchWindow(ctx, now, cutoff, c.Proxy, &r.Older)
	}
	r.Status = sourceStatus(err)
	return r
}

func (c Collector) fetchAll(ctx context.Context, sources []newsSource, now, cutoff time.Time, budget time.Duration) ([]sourceResult, error) {
	if c.Direct == nil {
		return nil, errors.New("missing direct news client")
	}
	window, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	results := make([]sourceResult, len(sources))
	for i, s := range sources {
		results[i] = sourceResult{Source: s.name, Status: "window"}
		select {
		case <-window.Done():
			continue
		case slots <- struct{}{}:
		}
		wg.Go(func() {
			defer func() { <-slots }()
			if window.Err() == nil {
				results[i] = c.fetch(window, s, now, cutoff)
			}
		})
	}
	wg.Wait()
	return results, ctx.Err()
}

// CollectCandidates is a stateless, single-window preview without history.
// Scheduled readers should use Collector.Candidates to reuse earlier passes.
func CollectCandidates(ctx context.Context, now time.Time, direct, proxy *http.Client) ([]Candidate, error) {
	c := Collector{Direct: direct, Proxy: proxy}
	results, err := c.fetchAll(ctx, c.catalog(), now, now, 75*time.Second)
	if err != nil {
		return nil, err
	}
	batches := make([][]candidate, len(results))
	for i, r := range results {
		batches[i] = r.Items
	}
	return balanceCandidates(batches)
}
