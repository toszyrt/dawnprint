package render

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/toszyrt/dawnprint/internal/brief"
)

type jsonFeedDoc struct {
	Version     string         `json:"version"`
	Title       string         `json:"title"`
	HomePageURL string         `json:"home_page_url,omitempty"`
	FeedURL     string         `json:"feed_url,omitempty"`
	Description string         `json:"description,omitempty"`
	Language    string         `json:"language"`
	Items       []jsonFeedItem `json:"items"`
}

type jsonFeedItem struct {
	ID            string   `json:"id"`
	URL           string   `json:"url,omitempty"`
	Title         string   `json:"title"`
	Summary       string   `json:"summary,omitempty"`
	ContentHTML   string   `json:"content_html"`
	ContentText   string   `json:"content_text,omitempty"`
	DatePublished string   `json:"date_published"`
	Image         string   `json:"image,omitempty"`
	Tags          []string `json:"tags,omitempty"`
}

// RenderJSONFeed outputs a JSON Feed 1.1 document (feed.json) alongside rss.xml.
func RenderJSONFeed(editions []Edition, meta SiteMeta) ([]byte, error) {
	if len(editions) == 0 {
		return nil, errors.New("no editions to include in JSON Feed")
	}
	meta = meta.normalized()
	sorted := slices.Clone(editions)
	slices.SortFunc(sorted, func(a, b Edition) int {
		return strings.Compare(b.Date, a.Date)
	})

	items := make([]jsonFeedItem, 0, len(sorted))
	for _, e := range sorted {
		if err := e.Validate(); err != nil {
			return nil, fmt.Errorf("invalid edition %s: %w", e.Date, err)
		}
		wx, err := RenderWeChat(e)
		if err != nil {
			return nil, err
		}
		md, err := RenderMarkdown(e)
		if err != nil {
			return nil, err
		}
		day, _ := time.ParseInLocation(time.DateOnly, e.Date, brief.Shanghai)
		pub := time.Date(day.Year(), day.Month(), day.Day(), 7, 0, 0, 0, brief.Shanghai)

		var cats []string
		for _, a := range e.Articles {
			if !slices.Contains(cats, a.Category) {
				cats = append(cats, a.Category)
			}
		}
		var itemURL string
		if meta.BaseURL != "" {
			itemURL = meta.BaseURL + "/issues/" + e.Date + ".html"
		}
		items = append(items, jsonFeedItem{
			ID:            "dawnprint:" + e.Date,
			URL:           itemURL,
			Title:         fmt.Sprintf("%s %s（%d 则）", editionTitle(e), e.Date, len(e.Articles)),
			Summary:       e.Articles[0].Title,
			ContentHTML:   string(wx),
			ContentText:   string(md),
			DatePublished: pub.Format(time.RFC3339),
			Image:         e.Articles[0].ImageURL,
			Tags:          cats,
		})
	}

	doc := jsonFeedDoc{
		Version:     "https://jsonfeed.org/version/1.1",
		Title:       meta.Title,
		HomePageURL: meta.BaseURL,
		Description: meta.Description,
		Language:    "zh-CN",
		Items:       items,
	}
	if meta.BaseURL != "" {
		doc.FeedURL = meta.BaseURL + "/feed.json"
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}
