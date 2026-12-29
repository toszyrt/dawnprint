package source

import (
	"bytes"
	"errors"
	"regexp"
	"time"

	"golang.org/x/net/html"
)

var minimaxLink = regexp.MustCompile(`^/blog/[a-zA-Z0-9][a-zA-Z0-9-]{0,127}$`)

// MiniMax repeats featured links in its navigation. Only article cards carry
// publication times. Some cards have no excerpt, so leave that field empty.
func (s newsSource) minimaxArticles(data []byte, now time.Time) ([]candidate, error) {
	return s.minimaxBetween(data, now, now.Add(-24*time.Hour))
}

func (s newsSource) minimaxBetween(data []byte, now, since time.Time) ([]candidate, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	yesterday := now.In(shanghai).AddDate(0, 0, -1).Format(time.DateOnly)
	seen := map[string]bool{}
	found := false
	var out []candidate
	for card := range doc.Descendants() {
		if card.Type != html.ElementNode || card.Data != "article" || card.Parent.Data != "a" {
			continue
		}
		path := attrValue(card.Parent, "href")
		if !minimaxLink.MatchString(path) || seen[path] {
			continue
		}
		var title, summary, stamp string
		for el := range card.Descendants() {
			if el.Type != html.ElementNode {
				continue
			}
			switch el.Data {
			case "h2":
				title = nodeText(el, 160)
			case "p":
				summary = nodeText(el, 360)
			case "time":
				stamp = attrValue(el, "datetime")
			}
		}
		if title == "" {
			continue
		}
		published, err := time.Parse(time.RFC3339, stamp)
		if err == nil {
			found = true
			if published.After(now) || published.Before(since) {
				continue
			}
		} else if _, err := time.Parse(time.DateOnly, stamp); err == nil {
			found = true
			if stamp != yesterday {
				continue
			}
		} else {
			continue
		}
		seen[path] = true
		out = append(out, candidate{Title: title, Summary: summary, URL: "https://www.minimax.cn" + path, Source: s.name})
	}
	if !found {
		return nil, errors.New("missing dated MiniMax blog cards")
	}
	return out, nil
}
