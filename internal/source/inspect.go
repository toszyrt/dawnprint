package source

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/toszyrt/dawnprint/internal/brief"
)

// SourceInfo describes an enabled news source for CLI inspection and diagnostics.
type SourceInfo struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Kind string `json:"kind"`
}

// ListSources returns the resolved list of enabled sources for the given options.
func ListSources(opts Options) []SourceInfo {
	disabled := make(map[string]bool, len(opts.Disable))
	for _, name := range opts.Disable {
		disabled[strings.ToLower(strings.TrimSpace(name))] = true
	}
	var out []SourceInfo
	seen := map[string]bool{}
	add := func(list []newsSource, kind string) {
		for _, s := range list {
			key := strings.ToLower(strings.TrimSpace(s.name))
			if disabled[key] || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, SourceInfo{Name: s.name, URL: s.feed, Kind: kind})
		}
	}
	if opts.IncludeBuiltinOfficial {
		add(officialIndexes, "official-index")
	}
	if opts.IncludeThirdPartyIndexes {
		add(discoverySources, "third-party-index")
	}
	if opts.IncludeBuiltinOfficial {
		add(newsSources, "official-rss")
	}
	for _, extra := range opts.ExtraRSS {
		name := strings.TrimSpace(extra.Name)
		u := strings.TrimSpace(extra.URL)
		if name == "" || u == "" {
			continue
		}
		add([]newsSource{{name: name, feed: u}}, "custom-rss")
	}
	return out
}

// CheckFeed fetches and parses a single HTTPS RSS/Atom feed URL against a 24h window.
func CheckFeed(ctx context.Context, rawURL, proxyURL string, now time.Time, direct *http.Client) ([]Candidate, error) {
	rawURL = strings.TrimSpace(rawURL)
	if !brief.SafeIssueLink(rawURL) {
		return nil, errors.New("feed URL must be a safe HTTPS link without credentials")
	}
	if direct == nil {
		direct = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	}
	proxy, err := NewProxyClient(proxyURL)
	if err != nil {
		return nil, err
	}
	src := newsSource{name: "custom-check", feed: rawURL}
	items, err := src.fetch(ctx, now, direct)
	if err != nil && !errors.Is(err, errRateLimited) && proxy != nil && ctx.Err() == nil {
		items, err = src.fetch(ctx, now, proxy)
	}
	return items, err
}
