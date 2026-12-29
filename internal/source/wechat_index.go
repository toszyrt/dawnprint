package source

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"
)

func wechatDay(t time.Time) string {
	return t.Format("1月2") + "·周" + string([]rune("日一二三四五六")[t.Weekday()])
}

// Headings omit the year. Require a recent, fully dated page and only look
// at the first group, or the one immediately following today's group.
func (s newsSource) wechatArticles(data []byte, now time.Time) ([]candidate, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	now = now.In(shanghai)
	yesterday := now.AddDate(0, 0, -1)
	var fresh, seenToday bool
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "meta" {
			switch attrValue(n, "property") {
			case "article:modified_time", "og:updated_time":
				updated, err := time.Parse(time.RFC3339, attrValue(n, "content"))
				if err == nil && (today(updated) == today(now) || today(updated) == today(yesterday)) {
					fresh = true
				}
			}
		}
		if n.Data != "div" || !slices.Contains(strings.Fields(attrValue(n, "class")), "news-date") {
			continue
		}
		if !fresh {
			return nil, errors.New("missing or stale WeChat index date")
		}
		heading := nodeText(n, 24)
		if !seenToday && heading == wechatDay(now) {
			seenToday = true
			continue
		}
		if heading != wechatDay(yesterday) {
			return nil, nil
		}
		var out []candidate
		seen := map[string]bool{}
		for row := n.NextSibling; row != nil; row = row.NextSibling {
			if row.Type != html.ElementNode {
				continue
			}
			if !slices.Contains(strings.Fields(attrValue(row, "class")), "news-item") {
				break
			}
			item := s.wechatHeadline(row)
			if item.URL != "" && !seen[item.URL] {
				seen[item.URL] = true
				out = append(out, item)
			}
		}
		return out, nil
	}
	if !seenToday {
		return nil, errors.New("missing WeChat index groups")
	}
	return nil, nil
}

// Only copy the headline and the index's attribution. Body links and article
// text are not used, and no discovered URLs are fetched.
func (s newsSource) wechatHeadline(row *html.Node) candidate {
	var title, link, label string
	for n := range row.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "a" && n.Parent.Data == "h2":
			if link != "" || !wechatLink(attrValue(n, "href")) {
				return candidate{}
			}
			title, link = nodeText(n, 160), attrValue(n, "href")
		case n.Data == "span" && slices.Contains(strings.Fields(attrValue(n, "class")), "news-time"):
			if source, ok := strings.CutPrefix(nodeText(n, 64), "来源："); ok {
				label = strings.TrimSpace(source)
			}
		}
	}
	if title == "" || label == "" {
		return candidate{}
	}
	return candidate{Title: title, Summary: "公众号线索，索引标注来源为" + label + "，未核验原文。", URL: link, Source: s.name}
}
