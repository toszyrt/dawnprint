package source

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"
)

func (s newsSource) isIndex() bool { return slices.Contains(officialIndexes, s) }

// Only fixed origins and single slug segments from these two official
// catalogs can be used to retrieve descriptions. Never follow RSS item URLs.
var kimiCard = regexp.MustCompile(`"href":"/(?:en/)?blog/([a-zA-Z0-9-]{1,128})","date":"(\d{4}-\d{2}-\d{2})"`)
var anthropicCard = regexp.MustCompile(`"href":"/research/([a-z0-9-]{1,128})","title":"[^"]{1,320}","span":\d+,"date":"([A-Z][a-z]+ \d{1,2}, \d{4})"`)
var metrLink = regexp.MustCompile(`^/blog/(\d{4}-\d{2}-\d{2})-[a-z0-9-]{1,160}/$`)

func (s newsSource) indexArticles(ctx context.Context, now time.Time, data []byte, client *http.Client) ([]candidate, error) {
	day := now.In(shanghai).AddDate(0, 0, -1)
	if s.feed == metrIndex {
		return s.metrArticles(day.Format(time.DateOnly), data)
	}
	var cards *regexp.Regexp
	var prefix, date string
	switch s.feed {
	case kimiIndex:
		cards, prefix, date = kimiCard, "https://www.kimi.com/en/blog/", day.Format(time.DateOnly)
	case anthropicIndex:
		cards, prefix, date = anthropicCard, "https://www.anthropic.com/research/", day.Format("Jan 2, 2006")
	default:
		return nil, errors.New("unknown news index")
	}
	// Both sites expose their catalog as JSON embedded in a script string.
	matches := cards.FindAllStringSubmatch(strings.ReplaceAll(string(data), `\"`, `"`), 64)
	if len(matches) == 0 {
		return nil, errors.New("no dated catalog entries")
	}
	var out []candidate
	seen := map[string]bool{}
	for _, m := range matches {
		if m[2] != date || seen[m[1]] {
			continue
		}
		if len(seen) >= 3 {
			break
		}
		seen[m[1]] = true
		link := prefix + m[1]
		raw, err := (newsSource{s.name, link}).download(ctx, client)
		if err != nil {
			continue
		}
		title, description := articleMetadata(raw)
		if title != "" && description != "" {
			out = append(out, candidate{Title: title, Summary: description, URL: link, Source: s.name})
		}
	}
	if len(seen) > 0 && len(out) == 0 {
		return nil, errors.New("missing article metadata")
	}
	return out, nil
}

func attrValue(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func articleMetadata(raw []byte) (string, string) {
	z := html.NewTokenizer(bytes.NewReader(raw))
	var title, description string
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		t := z.Token()
		if t.Data == "body" {
			break
		}
		if t.Data != "meta" {
			continue
		}
		var name, content string
		for _, a := range t.Attr {
			switch a.Key {
			case "name", "property":
				name = a.Val
			case "content":
				content = a.Val
			}
		}
		switch name {
		case "og:title", "twitter:title":
			if title == "" {
				title = newsText(content, 160)
			}
		case "description", "og:description":
			if description == "" {
				description = newsText(content, 360)
			}
		}
	}
	return title, description
}

func (s newsSource) metrArticles(date string, raw []byte) ([]candidate, error) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	var out []candidate
	found := false
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "a" {
			continue
		}
		path := attrValue(n, "href")
		m := metrLink.FindStringSubmatch(path)
		if m == nil {
			continue
		}
		found = true
		if m[1] != date {
			continue
		}
		var title, summary string
		for el := range n.Descendants() {
			if el.Type != html.ElementNode {
				continue
			}
			switch {
			case slices.Contains(strings.Fields(attrValue(el, "class")), "card-title"):
				title = nodeText(el, 160)
			case el.Data == "p":
				summary = nodeText(el, 360)
			}
		}
		if title != "" && summary != "" {
			out = append(out, candidate{Title: title, Summary: summary, URL: "https://metr.org" + path, Source: s.name})
		}
	}
	if !found {
		return nil, errors.New("missing METR blog cards")
	}
	return out, nil
}

func nodeText(n *html.Node, limit int) string {
	var text strings.Builder
	for child := range n.Descendants() {
		if child.Type == html.TextNode {
			text.WriteString(child.Data)
			text.WriteByte(' ')
		}
	}
	return newsText(text.String(), limit)
}
