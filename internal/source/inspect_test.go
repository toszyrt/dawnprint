package source

import (
	"net/http"
	"testing"
	"time"
)

func TestListSourcesRespectsOptions(t *testing.T) {
	all := ListSources(DefaultOptions())
	if len(all) < 60 {
		t.Fatalf("expected full builtin catalog, got %d", len(all))
	}

	opts := Options{
		IncludeBuiltinOfficial:   true,
		IncludeThirdPartyIndexes: false,
		Disable:                  []string{"arXiv cs.AI", "OpenAI"},
		ExtraRSS:                 []Feed{{Name: "Custom AI Blog", URL: "https://custom.example/rss.xml"}},
	}
	got := ListSources(opts)
	hasCustom := false
	for _, s := range got {
		if s.Kind == "third-party-index" {
			t.Fatalf("third-party index should be excluded: %+v", s)
		}
		if s.Name == "arXiv cs.AI" || s.Name == "OpenAI" {
			t.Fatalf("disabled source still included: %+v", s)
		}
		if s.Name == "Custom AI Blog" && s.Kind == "custom-rss" {
			hasCustom = true
		}
	}
	if !hasCustom {
		t.Fatal("custom RSS missing from ListSources")
	}
}

func TestCheckFeed(t *testing.T) {
	now := time.Date(2026, 7, 21, 2, 0, 0, 0, time.UTC)
	client := &http.Client{Transport: newsTransport(func(r *http.Request) (*http.Response, error) {
		return newsResponse(`<rss><channel><item><title>New Model Launch</title><link>https://custom.example/p1</link><pubDate>Tue, 21 Jul 2026 01:00:00 GMT</pubDate></item></channel></rss>`), nil
	})}
	items, err := CheckFeed(t.Context(), "https://custom.example/feed.xml", "", now, client)
	if err != nil || len(items) != 1 || items[0].Title != "New Model Launch" {
		t.Fatalf("CheckFeed = %+v, %v", items, err)
	}
	if _, err := CheckFeed(t.Context(), "http://insecure.example/feed.xml", "", now, client); err == nil {
		t.Fatal("expected insecure HTTP feed URL to be rejected")
	}
}
