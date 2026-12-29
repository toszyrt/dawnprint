package source

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// A single rolling file contains two issue windows, never an archive of feed bodies.
// The two lists are relative to the issue's fixed 07:00 boundary, not fetch time.
type collection struct {
	Date         string                  `json:"date"`
	Updated      time.Time               `json:"updated"`
	Results      map[string]sourceResult `json:"results"`
	History      History                 `json:"history"`
	HistoryReady bool                    `json:"history_ready"`
}

func (c Collector) location() *time.Location {
	if c.Location != nil {
		return c.Location
	}
	return shanghai
}

func (c Collector) cutoffHour() int {
	if c.CutoffHour > 0 && c.CutoffHour <= 23 {
		return c.CutoffHour
	}
	if c.Location != nil && c.CutoffHour == 0 {
		return 0
	}
	return 7
}

func (c Collector) cutoffFor(t time.Time) time.Time {
	loc := c.location()
	day := t.In(loc)
	return time.Date(day.Year(), day.Month(), day.Day(), c.cutoffHour(), 0, 0, 0, loc)
}

func readPrivateJSON(path string, v any) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 16<<20 {
		return errors.New("expected a bounded private data file")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func loadCollection(state string, now time.Time) (collection, string, error) {
	dir, err := snapshotDir(state, true)
	if err != nil {
		return collection{}, "", err
	}
	path := filepath.Join(dir, "collection.json")
	var saved collection
	err = readPrivateJSON(path, &saved)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return collection{}, "", err
	}
	if saved.Date == today(now) && saved.Results != nil && !saved.Updated.After(now) {
		return saved, path, nil
	}
	fresh := collection{Date: today(now), Results: map[string]sourceResult{}}
	if saved.Date == today(now.Add(-24*time.Hour)) {
		for k, r := range saved.Results {
			fresh.Results[k] = sourceResult{Source: k, Older: r.Items}
		}
	}
	return fresh, path, nil
}

// A partial feed or a timeout must not erase entries seen earlier this morning.
// Bound the per-source cache independently of the final selection quota.
func combine(newest, previous []Candidate) []Candidate {
	const capacity = 3 * perFeedCandidates
	seen := map[string]bool{}
	var result []Candidate
	for _, list := range [][]Candidate{newest, previous} {
		for _, item := range list {
			if !seen[item.URL] {
				result = append(result, item)
				seen[item.URL] = true
			}
		}
	}
	if len(result) > capacity {
		prioritize(result)
		result = result[:capacity]
	}
	return result
}

func (c Collector) refresh(ctx context.Context, state string, now time.Time, retryOnly bool, saved *collection, path string) error {
	cutoff := c.cutoffFor(now)
	var fetch []newsSource
	final := !now.Before(cutoff) && !saved.Updated.Before(cutoff.Add(-2*time.Minute))
	for _, source := range c.catalog() {
		status := saved.Results[source.name].Status
		if status == "rate_limited" || (status == "ok" && (retryOnly || final && (source.isIndex() || source.feed == wechatIndex))) {
			continue
		}
		fetch = append(fetch, source)
	}
	end := now
	if end.After(cutoff) {
		end = cutoff
	}
	budget := 75 * time.Second
	if final {
		budget = 20 * time.Second
	} else if !now.Before(cutoff) && now.Before(cutoff.Add(4*time.Minute)) {
		budget = 25 * time.Second
	}
	results, err := c.fetchAll(ctx, fetch, end, cutoff, budget)
	if err != nil {
		return err
	}
	for _, r := range results {
		prev := saved.Results[r.Source]
		r.Items = combine(r.Items, prev.Items)
		r.Older = combine(r.Older, prev.Older)
		saved.Results[r.Source] = r
	}
	if c.History != nil && !saved.HistoryReady {
		h, historyErr := c.History(ctx, now)
		if err := ctx.Err(); err != nil {
			return err
		}
		if historyErr == nil || saved.History.Empty() {
			saved.History = h
		} else {
			saved.History.merge(h)
		}
		saved.HistoryReady = historyErr == nil
	}
	saved.Updated = now
	if err := writePrivateJSON(path, saved); err != nil {
		return err
	}
	return recordSourceStats(state, now, results, nil, nil)
}

// Warm stores public candidates only. It never invokes a model. Pass retryOnly
// for the intermediate pass, between a full collection and the final refresh.
func (c Collector) Warm(ctx context.Context, state string, now time.Time, retryOnly bool) error {
	saved, path, err := loadCollection(state, now)
	if err != nil {
		return err
	}
	return c.refresh(ctx, state, now, retryOnly, &saved, path)
}

func (c Collector) selectFrom(saved collection) ([]Candidate, error) {
	var current [][]Candidate
	var previous []Candidate
	for _, src := range c.catalog() {
		r := saved.Results[src.name]
		batch := slices.DeleteFunc(slices.Clone(r.Items), saved.History.Contains)
		current = append(current, batch)
		if !saved.HistoryReady || saved.History.Empty() {
			continue
		}
		for _, entry := range r.Older {
			if saved.History.Contains(entry) || newsPriority(entry) != 2 || entry.Summary == "" || wechatLink(entry.URL) || xPostURL.MatchString(entry.URL) {
				continue
			}
			previous = append(previous, entry)
			break
		}
	}
	return selectCandidates(current, previous)
}

// Candidates closes the gap between prefetch and 07:00 with a bounded pass.
// After cutoff, replay the same pool unless it was too small to produce an issue.
func (c Collector) Candidates(ctx context.Context, state string, now time.Time) ([]Candidate, error) {
	saved, path, err := loadCollection(state, now)
	if err != nil {
		return nil, err
	}
	if !saved.Updated.Before(c.cutoffFor(now)) {
		if items, err := c.selectFrom(saved); err == nil {
			return items, recordSourceStats(state, now, nil, items, nil)
		}
		err = c.refresh(ctx, state, now, true, &saved, path)
	} else {
		err = c.refresh(ctx, state, now, false, &saved, path)
	}
	if err != nil {
		return nil, err
	}
	items, err := c.selectFrom(saved)
	if err != nil {
		return nil, err
	}
	return items, recordSourceStats(state, now, nil, items, nil)
}

// RecordSelection records the actual survivors of editorial validation.
func RecordSelection(state string, now time.Time, articles []Article) error {
	return recordSourceStats(state, now, nil, nil, articles)
}

func localCollectorWithOptions(state string, opts Options) (Collector, error) {
	if err := os.MkdirAll(state, 0700); err != nil {
		return Collector{}, err
	}
	proxy, err := NewProxyClient(opts.ProxyURL)
	if err != nil {
		return Collector{}, err
	}
	loc := opts.Location
	if loc == nil {
		loc = shanghai
	}
	cutoff := opts.CutoffHour
	if cutoff < 0 || cutoff > 23 {
		cutoff = 7
	}
	sources := buildCatalog(opts)
	if len(sources) == 0 {
		return Collector{}, errors.New("no enabled news sources")
	}
	return Collector{
		Direct:     &http.Client{Transport: &http.Transport{DisableKeepAlives: true}},
		Proxy:      proxy,
		History:    localHistory(state),
		Location:   loc,
		CutoffHour: cutoff,
		sources:    sources,
	}, nil
}

// WarmLocal prepares a private cache without invoking a model.
func WarmLocal(ctx context.Context, state string, now time.Time, retryOnly bool) error {
	return WarmWithOptions(ctx, state, now, retryOnly, DefaultOptions())
}

// WarmWithOptions prepares a private cache using customized sources, proxy, and cutoff.
func WarmWithOptions(ctx context.Context, state string, now time.Time, retryOnly bool, opts Options) error {
	c, err := localCollectorWithOptions(state, opts)
	if err != nil {
		return err
	}
	return c.Warm(ctx, state, now, retryOnly)
}

// CollectLocal uses the prior seven local issues as publication history.
// Each successful generate invocation counts as one local issue.
func CollectLocal(ctx context.Context, state string, now time.Time) (string, []Candidate, error) {
	return CollectWithOptions(ctx, state, now, DefaultOptions())
}

// CollectWithOptions collects candidates using customized sources, proxy, and cutoff.
func CollectWithOptions(ctx context.Context, state string, now time.Time, opts Options) (string, []Candidate, error) {
	c, err := localCollectorWithOptions(state, opts)
	if err != nil {
		return "", nil, err
	}
	items, err := c.Candidates(ctx, state, now)
	return todayIn(now, c.location()), items, err
}

func localHistory(state string) func(context.Context, time.Time) (History, error) {
	return func(ctx context.Context, now time.Time) (History, error) {
		h := NewHistory()
		dir, err := snapshotDir(state, false)
		if err != nil {
			return h, err
		}
		for i := 1; i <= 7; i++ {
			day := today(now.Add(-time.Duration(i) * 24 * time.Hour))
			var past History
			err := readPrivateJSON(filepath.Join(dir, day+".published.json"), &past)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return h, err
			}
			h.merge(past)
		}
		return h, ctx.Err()
	}
}

// RecordLocal stores normalized titles and links, never a key or model request.
func RecordLocal(state string, e Edition) error {
	if err := e.Validate(); err != nil {
		return err
	}
	if e.Date > today(time.Now()) {
		return errors.New("cannot record a future issue")
	}
	day, err := time.ParseInLocation(time.DateOnly, e.Date, shanghai)
	if err != nil {
		return err
	}
	dir, err := snapshotDir(state, true)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, e.Date+".published.json")
	h := NewHistory()
	var previous History
	if err := readPrivateJSON(path, &previous); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	h.merge(previous)
	for _, article := range e.Articles {
		h.Add(article.Title, article.URL)
	}
	if err := writePrivateJSON(path, h); err != nil {
		return err
	}
	if err := pruneLocalHistory(dir, day); err != nil {
		return err
	}
	return RecordSelection(state, day, e.Articles)
}

func pruneLocalHistory(dir string, day time.Time) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	before := day.AddDate(0, 0, -7)
	for _, entry := range entries {
		t, err := time.ParseInLocation("2006-01-02.published.json", entry.Name(), shanghai)
		if err == nil && entry.Type().IsRegular() && t.Before(before) {
			if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}
