package source

import (
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"sort"
	"strings"

	"time"
	"unicode"

	"golang.org/x/net/html"
)

type newsSource struct{ name, feed string }

const (
	perFeedCandidates = 8
)

// Take one fresh, unique item per source each round in fixed source order.
// Cap high-volume feeds (notably arXiv) even on otherwise quiet days.
func balanceCandidates(batches [][]candidate) ([]candidate, error) {
	return selectCandidates(batches, nil)
}

func selectCandidates(batches [][]candidate, backfill []candidate) ([]candidate, error) {
	// Stable sorting preserves feed order on ties. Round robin still keeps
	// one very active publication from monopolizing the list.
	for _, batch := range batches {
		prioritize(batch)
	}
	var result []candidate
	titles, links, counts := map[string]int{}, map[string]bool{}, map[string]int{}
	for range perFeedCandidates {
		for i := range batches {
			for len(batches[i]) > 0 && len(result) < maxCandidates {
				item := batches[i][0]
				batches[i] = batches[i][1:]
				if counts[item.Source] >= perFeedCandidates {
					continue
				}
				key := historyTitle(item.Title)
				if pos := titles[key]; pos != 0 {
					// The same release often appears in multiple official
					// feeds. Keep the more informative excerpt and its URL.
					if !links[item.URL] && len(item.Summary) > len(result[pos-1].Summary) {
						counts[result[pos-1].Source]--
						counts[item.Source]++
						result[pos-1] = item
						links[item.URL] = true
					}
					continue
				}
				if links[item.URL] {
					continue
				}
				titles[key], links[item.URL] = len(result)+1, true
				counts[item.Source]++
				result = append(result, item)
				break
			}
		}
	}
	prioritize(result)
	// Never use yesterday’s material to hide a failed collection.
	active := 0
	for _, n := range counts {
		if n > 0 {
			active++
		}
	}
	if len(result) < 5 || active < 2 {
		return nil, fmt.Errorf("insufficient recent news: %d articles from %d sources", len(result), active)
	}
	added := 0
	for _, item := range backfill {
		if len(result) >= maxCandidates || added >= 5 {
			break
		}
		key := historyTitle(item.Title)
		if counts[item.Source] >= perFeedCandidates || titles[key] != 0 || links[item.URL] {
			continue
		}
		titles[key], links[item.URL] = len(result)+1, true
		counts[item.Source]++
		result = append(result, item)
		added++
	}
	return result, nil
}

const maxFeedBytes = 4 << 20

var errRateLimited = errors.New("feed rate limited")

func (source newsSource) fetch(ctx context.Context, now time.Time, client *http.Client) ([]candidate, error) {
	return source.fetchWindow(ctx, now, now, client, nil)
}

func (source newsSource) fetchWindow(ctx context.Context, now, cutoff time.Time, client *http.Client, older *[]candidate) ([]candidate, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	data, err := source.download(ctx, client)
	if err != nil {
		return nil, err
	}
	switch source.feed {
	case radarIndex:
		return source.radarBetween(data, now, cutoff.Add(-24*time.Hour))
	case wechatIndex:
		return source.wechatArticles(data, now)
	case miniMaxBlog:
		return source.minimaxBetween(data, now, cutoff.Add(-24*time.Hour))
	}
	if source.isIndex() {
		return source.indexArticles(ctx, now, data, client)
	}
	return source.parseWindow(data, now, cutoff, older)
}

func (source newsSource) download(ctx context.Context, client *http.Client) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source.feed, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Dawnprint/1.0)")
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml, text/xml, text/html;q=0.8")
	fixed := *client
	fixed.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := fixed.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, errRateLimited
	}
	if resp.StatusCode != http.StatusOK {
		return nil, httpFailure(resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFeedBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFeedBytes {
		return nil, errors.New("feed too large")
	}
	return data, nil
}

type feedItem struct {
	Title       string `xml:"title"`
	Announce    string `xml:"announce_type"`
	Description string `xml:"description"`
	Content     string `xml:"content"`
	Encoded     string `xml:"encoded"`
	Summary     string `xml:"summary"`
	PubDate     string `xml:"pubDate"`
	Published   string `xml:"published"`
	Updated     string `xml:"updated"`
	DCDate      string `xml:"date"`
	Links       []struct {
		Text string `xml:",chardata"`
		Href string `xml:"href,attr"`
		Rel  string `xml:"rel,attr"`
	} `xml:"link"`
}

var feedTimeLayouts = []string{
	time.RFC3339Nano,
	time.RFC1123Z,
	time.RFC1123,
	"Mon, 2 Jan 2006 15:04:05 -0700",
	"Mon, 2 Jan 2006 15:04:05 MST",
	"02 Jan 2006 15:04:05 -0700",
	"2 Jan 2006 15:04:05 -0700",
	"2 Jan 2006 15:04:05 MST",
	"2006-01-02T15:04:05-0700",
	"2006-01-02 15:04:05 -0700",
	"2006-01-02 15:04:05Z07:00",
	"2006-01-02 15:04:05",
}

func parseFeedTime(raw string) time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range feedTimeLayouts {
		if layout == "2006-01-02 15:04:05" {
			if parsed, err := time.ParseInLocation(layout, s, shanghai); err == nil {
				return parsed
			}
			continue
		}
		if parsed, err := time.Parse(layout, s); err == nil {
			return parsed
		}
	}
	return time.Time{}
}

func (source newsSource) parse(data []byte, now time.Time) ([]candidate, error) {
	return source.parseWindow(data, now, now, nil)
}

func (source newsSource) parseWindow(data []byte, now, cutoff time.Time, older *[]candidate) ([]candidate, error) {
	var doc struct {
		XMLName  xml.Name
		Items    []feedItem `xml:"channel>item"`
		RDFItems []feedItem `xml:"item"`
		Entries  []feedItem `xml:"entry"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	var items []feedItem
	switch doc.XMLName.Local {
	case "rss":
		items = doc.Items
	case "RDF":
		items = doc.RDFItems
	case "feed":
		items = doc.Entries
	default:
		return nil, errors.New("expected RSS or Atom")
	}
	type article struct {
		candidate
		published time.Time
	}
	var fresh []article
	for _, item := range items {
		// arXiv republishes revisions with the current announcement date.
		if strings.HasPrefix(item.Announce, "replace") {
			continue
		}
		date := strings.TrimSpace(cmp.Or(item.PubDate, item.Published, item.Updated, item.DCDate))
		published := parseFeedTime(date)
		if published.IsZero() || published.After(now) || cutoff.Sub(published) > 48*time.Hour {
			continue
		}
		if source.feed == wechatRSS {
			if c, ok := source.wechatLead(item); ok {
				fresh = append(fresh, article{c, published})
			}
			continue
		}
		title, link := newsText(item.Title, 160), item.articleURL()
		if title == "" || link == "" {
			continue
		}
		summary := newsText(cmp.Or(item.Summary, item.Description, item.Encoded, item.Content), 360)
		if source.releaseNoise(link, title, summary) {
			// An Atom summary can echo the version while the body has release notes.
			if item.Summary == "" || item.Content == "" {
				continue
			}
			summary = newsText(item.Content, 360)
			if source.releaseNoise(link, title, summary) {
				continue
			}
		}
		fresh = append(fresh, article{candidate{Title: title, Summary: summary, URL: link, Source: source.name}, published})
	}
	sort.SliceStable(fresh, func(i, j int) bool { return fresh[i].published.After(fresh[j].published) })
	var out []candidate
	for _, item := range fresh {
		if cutoff.Sub(item.published) <= 24*time.Hour {
			out = append(out, item.candidate)
		} else if older != nil {
			*older = append(*older, item.candidate)
		}
	}
	return out, nil
}

func (item feedItem) articleURL() string {
	for _, link := range item.Links {
		if link.Rel != "" && link.Rel != "alternate" {
			continue
		}
		raw := strings.TrimSpace(cmp.Or(link.Href, link.Text))
		if len(raw) > 1024 || strings.ContainsAny(raw, "()<>\\") ||
			strings.ContainsFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }) {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			continue
		}
		u.Host = strings.ToLower(u.Host)
		if u.Host != "platform.claude.com" {
			u.Fragment = ""
		}
		query := u.Query()
		for key := range query {
			if credentialParam(key) {
				return ""
			}
			if strings.HasPrefix(strings.ToLower(key), "utm_") {
				query.Del(key)
			}
		}
		u.RawQuery = query.Encode()
		if link := u.String(); len(link) <= 1024 {
			return link
		}
	}
	return ""
}

func newsText(raw string, limit int) string {
	z := html.NewTokenizer(strings.NewReader(raw))
	var text strings.Builder
	skipDepth := 0
	var skipTag string
	for token := z.Next(); token != html.ErrorToken; token = z.Next() {
		switch token {
		case html.StartTagToken:
			tag, _ := z.TagName()
			name := string(tag)
			if skipDepth > 0 {
				if name == skipTag {
					skipDepth++
				}
				continue
			}
			switch name {
			case "script", "style", "iframe", "noscript":
				skipDepth = 1
				skipTag = name
			}
		case html.EndTagToken:
			if skipDepth > 0 {
				tag, _ := z.TagName()
				if string(tag) == skipTag {
					skipDepth--
					if skipDepth == 0 {
						skipTag = ""
					}
				}
			}
		case html.TextToken:
			if skipDepth == 0 {
				text.Write(z.Text())
				text.WriteByte(' ')
			}
		}
	}
	fields := strings.FieldsFunc(text.String(), func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) })
	runes := []rune(strings.Join(fields, " "))
	if len(runes) > limit {
		return string(runes[:limit-1]) + "…"
	}
	return string(runes)
}
