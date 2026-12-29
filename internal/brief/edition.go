package brief

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const MaxEditionArticles = 30

// Edition contains the selected articles in publication order.
type Edition struct {
	Date       string    `json:"date"`
	Title      string    `json:"title,omitempty"`
	Tagline    string    `json:"tagline,omitempty"`
	Categories []string  `json:"categories,omitempty"`
	Overview   []string  `json:"overview,omitempty"`
	Articles   []Article `json:"articles"`
}

// SourceRef identifies a corroborating original publication for an article.
type SourceRef struct {
	Publisher string `json:"publisher"`
	URL       string `json:"url"`
}

// Table stores a structured comparison or pricing table for deep editions.
type Table struct {
	Headers []string   `json:"headers"`
	Rows    [][]string `json:"rows"`
}

type Article struct {
	Title      string      `json:"title"`
	Category   string      `json:"category"`
	Summary    string      `json:"summary"`
	Body       string      `json:"body,omitempty"`
	KeyPoints  []string    `json:"key_points,omitempty"`
	Table      *Table      `json:"table,omitempty"`
	Commentary string      `json:"commentary,omitempty"`
	ImageURL   string      `json:"image_url,omitempty"`
	Publisher  string      `json:"publisher"`
	URL        string      `json:"url"`
	Sources    []SourceRef `json:"sources,omitempty"`
}

// AllSources returns the primary source followed by any deduplicated corroborating sources.
func (a Article) AllSources() []SourceRef {
	out := []SourceRef{{Publisher: a.Publisher, URL: a.URL}}
	seen := map[string]bool{a.URL: true}
	for _, s := range a.Sources {
		if s.URL != "" && !seen[s.URL] {
			seen[s.URL] = true
			out = append(out, s)
		}
	}
	return out
}

// OverviewItems returns the explicit overview lines or falls back to article titles.
func (e Edition) OverviewItems() []string {
	if len(e.Overview) > 0 {
		return e.Overview
	}
	out := make([]string, len(e.Articles))
	for i, a := range e.Articles {
		out[i] = a.Title
	}
	return out
}

func validDay(date string) bool {
	day, err := time.Parse(time.DateOnly, date)
	return err == nil && day.Year() != 0
}

func plainText(s string, limit int) bool {
	return len(s) > 0 && strings.TrimSpace(s) == s && utf8.ValidString(s) && utf8.RuneCountInString(s) <= limit &&
		!strings.ContainsAny(s, "<>[]") && !strings.Contains(s, "://") &&
		!strings.ContainsFunc(s, func(r rune) bool { return r != '\n' && !unicode.IsPrint(r) })
}

func safeIssueLink(link string) bool {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		!utf8.ValidString(link) || strings.ContainsAny(link, "()<>\\") ||
		strings.ContainsFunc(link, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }) {
		return false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	for key := range query {
		if credentialParam(key) {
			return false
		}
	}
	return true
}

func validTable(t *Table) bool {
	if t == nil {
		return true
	}
	if len(t.Headers) < 2 || len(t.Headers) > 6 || len(t.Rows) < 1 || len(t.Rows) > 12 {
		return false
	}
	for _, h := range t.Headers {
		if !plainText(h, 80) || strings.Contains(h, "\n") {
			return false
		}
	}
	for _, row := range t.Rows {
		if len(row) != len(t.Headers) {
			return false
		}
		for _, cell := range row {
			if !plainText(cell, 120) || strings.Contains(cell, "\n") {
				return false
			}
		}
	}
	return true
}

// Validate checks the date, article content, attribution and section constraints.
// If e.Categories is set, articles are validated against that custom category list.
func (e Edition) Validate() error {
	if len(e.Categories) > 0 {
		return e.ValidateWithCategories(e.Categories)
	}
	return e.ValidateWithCategories(categories)
}

// ValidateWithCategories validates an edition against a specific category list.
func (e Edition) ValidateWithCategories(allowed []string) error {
	if len(allowed) == 0 {
		allowed = categories
	}
	if len(allowed) < 2 || len(allowed) > 20 {
		return errors.New("invalid category list")
	}
	seenAllowed := make(map[string]bool, len(allowed))
	for _, cat := range allowed {
		if !plainText(cat, 32) || strings.Contains(cat, "\n") || seenAllowed[cat] {
			return errors.New("invalid category definition")
		}
		seenAllowed[cat] = true
	}
	if !validDay(e.Date) || len(e.Articles) < 5 || len(e.Articles) > MaxEditionArticles || e.Articles[0].Category != allowed[0] {
		return errors.New("invalid date, size or lead section")
	}
	if e.Title != "" && (!plainText(e.Title, 80) || strings.Contains(e.Title, "\n")) {
		return errors.New("invalid edition title")
	}
	if e.Tagline != "" && (!plainText(e.Tagline, 160) || strings.Contains(e.Tagline, "\n")) {
		return errors.New("invalid edition tagline")
	}
	if len(e.Overview) > MaxEditionArticles {
		return errors.New("too many overview items")
	}
	for i, line := range e.Overview {
		if !plainText(line, 120) || strings.Contains(line, "\n") {
			return fmt.Errorf("invalid overview item %d", i+1)
		}
	}
	publishers, titles, links := map[string]int{}, map[string]bool{}, map[string]bool{}
	for i, a := range e.Articles {
		if publishers[a.Publisher] >= 3 || len(a.URL) > 1024 || !safeIssueLink(a.URL) ||
			!slices.Contains(allowed, a.Category) || !plainText(a.Publisher, 80) || strings.Contains(a.Publisher, "\n") ||
			!validModelText(a.Title, 1, 80) || strings.Contains(a.Title, "\n") ||
			!validModelText(a.Summary, 12, 320) ||
			a.Title == a.Summary || titles[a.Title] || links[a.URL] {
			return fmt.Errorf("invalid article %d", i+1)
		}
		if a.Body != "" && !validModelText(a.Body, 12, 2000) {
			return fmt.Errorf("invalid article body %d", i+1)
		}
		if len(a.KeyPoints) > 8 {
			return fmt.Errorf("too many key points in article %d", i+1)
		}
		for _, kp := range a.KeyPoints {
			if !plainText(kp, 200) || strings.Contains(kp, "\n") {
				return fmt.Errorf("invalid key point in article %d", i+1)
			}
		}
		if !validTable(a.Table) {
			return fmt.Errorf("invalid table in article %d", i+1)
		}
		if a.Commentary != "" && !validModelText(a.Commentary, 6, 300) {
			return fmt.Errorf("invalid commentary in article %d", i+1)
		}
		if a.ImageURL != "" && (len(a.ImageURL) > 1024 || !safeIssueLink(a.ImageURL)) {
			return fmt.Errorf("invalid image URL in article %d", i+1)
		}
		if len(a.Sources) > 5 {
			return fmt.Errorf("too many sources in article %d", i+1)
		}
		for _, src := range a.Sources {
			if !plainText(src.Publisher, 80) || strings.Contains(src.Publisher, "\n") || len(src.URL) > 1024 || !safeIssueLink(src.URL) {
				return fmt.Errorf("invalid extra source in article %d", i+1)
			}
		}
		publishers[a.Publisher]++
		titles[a.Title], links[a.URL] = true, true
	}
	if len(publishers) < 2 {
		return errors.New("insufficient publishers")
	}
	return nil
}

var categories = []string{"要闻", "模型发布", "开发生态", "产品应用", "技术与洞察", "行业动态", "前瞻与传闻"}

type headline struct {
	ID       int    `json:"id"`
	Category string `json:"category"`
	Title    string `json:"title"`
	Summary  string `json:"summary"`
}

// Compose validates a saved model reply offline. Candidate IDs are one-based.
// Publisher names and links always come from the original candidates.
func Compose(date string, items []Candidate, content string, limit int) (Edition, error) {
	return ComposeWithCategories(date, items, content, limit, categories)
}

func stripJSONFence(raw string) []byte {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		if nl := strings.IndexByte(s, '\n'); nl >= 0 {
			header := strings.TrimSpace(s[3:nl])
			if header == "" || strings.EqualFold(header, "json") {
				rest := strings.TrimSpace(s[nl+1:])
				if strings.HasSuffix(rest, "```") {
					s = strings.TrimSpace(strings.TrimSuffix(rest, "```"))
				}
			}
		}
	}
	return []byte(s)
}

// ComposeWithCategories validates a classic brief model reply using custom categories.
func ComposeWithCategories(date string, items []Candidate, content string, limit int, allowed []string) (Edition, error) {
	if len(allowed) == 0 {
		allowed = categories
	}
	if limit == 0 {
		limit = MaxEditionArticles
	}
	if !validDay(date) || len(items) > maxCandidates || limit < 5 || limit > MaxEditionArticles {
		return Edition{}, errors.New("invalid editorial limits or date")
	}
	var output struct {
		Items []headline `json:"items"`
	}
	if json.Unmarshal(stripJSONFence(content), &output) != nil || len(output.Items) > MaxEditionArticles {
		return Edition{}, errors.New("invalid headline list")
	}
	issue := Edition{Date: date}
	if !slices.Equal(allowed, categories) {
		issue.Categories = slices.Clone(allowed)
	}
	ids, titles := map[int]bool{}, map[string]bool{}
	counts := map[string]int{}
	releases := map[string]bool{}
	leadCat := allowed[0]
	// Apply quotas in the model's importance order, before grouping by section.
	var picked []Article
	for _, item := range output.Items {
		if len(picked) >= limit {
			break
		}
		if item.ID <= 0 || item.ID > len(items) || ids[item.ID] || !slices.Contains(allowed, item.Category) {
			continue
		}
		c := items[item.ID-1]
		title := strings.TrimSpace(item.Title)
		summary := strings.TrimSpace(strings.ReplaceAll(item.Summary, "\r\n", "\n"))
		if counts[c.Source] >= 3 || titles[title] || strings.ContainsAny(title, "\r\n") || !validModelText(title, 1, 80) ||
			!validModelText(summary, 12, 320) || strings.TrimRight(summary, "。！？!?") == strings.TrimRight(title, "。！？!?") {
			continue
		}
		key := releaseKey(item.Category, title)
		if releases[key] || !supportedFigures(c, title+" "+summary) ||
			!supportedAttribution(c, title) || !supportedAttribution(c, summary) {
			continue
		}
		if key != "" {
			releases[key] = true
		}
		ids[item.ID], titles[title] = true, true
		counts[c.Source]++
		picked = append(picked, Article{
			Title: title, Category: item.Category, Summary: summary, Publisher: c.Source, URL: c.URL,
		})
	}
	if len(picked) < 5 {
		return Edition{}, fmt.Errorf("only %d of %d headlines passed editorial checks", len(picked), len(output.Items))
	}
	// If validation removed all explicitly marked leads, promote the first
	// two remaining events from the model's importance ranking. No new facts.
	if !slices.ContainsFunc(picked, func(a Article) bool { return a.Category == leadCat }) {
		picked[0].Category, picked[1].Category = leadCat, leadCat
	}
	for _, category := range allowed {
		for _, article := range picked {
			if article.Category == category {
				issue.Articles = append(issue.Articles, article)
			}
		}
	}
	if err := issue.ValidateWithCategories(allowed); err != nil {
		return Edition{}, err
	}
	return issue, nil
}

type deepHeadline struct {
	ID         int      `json:"id,omitempty"`
	IDs        []int    `json:"ids,omitempty"`
	Category   string   `json:"category"`
	Title      string   `json:"title"`
	Summary    string   `json:"summary"`
	Body       string   `json:"body,omitempty"`
	KeyPoints  []string `json:"key_points,omitempty"`
	Table      *Table   `json:"table,omitempty"`
	Commentary string   `json:"commentary,omitempty"`
}

// ComposeDeep validates a Stage 2 deep editorial response against original candidates
// and optional fetched article excerpts keyed by one-based candidate ID.
func ComposeDeep(date string, items []Candidate, excerpts map[int]string, content string, limit int, allowed []string) (Edition, error) {
	if len(allowed) == 0 {
		allowed = categories
	}
	if limit == 0 {
		limit = 15
	}
	if !validDay(date) || len(items) > maxCandidates || limit < 5 || limit > MaxEditionArticles {
		return Edition{}, errors.New("invalid editorial limits or date")
	}
	var output struct {
		Overview []string       `json:"overview"`
		Items    []deepHeadline `json:"items"`
	}
	if json.Unmarshal(stripJSONFence(content), &output) != nil || len(output.Items) > MaxEditionArticles {
		return Edition{}, errors.New("invalid deep headline list")
	}
	usedIDs, titles, urls := map[int]bool{}, map[string]bool{}, map[string]bool{}
	counts := map[string]int{}
	releases := map[string]bool{}
	leadCat := allowed[0]

	type pickedItem struct {
		article  Article
		overview string
	}
	var picked []pickedItem

	for idx, item := range output.Items {
		if len(picked) >= limit {
			break
		}
		if !slices.Contains(allowed, item.Category) {
			continue
		}
		ids := item.IDs
		if len(ids) == 0 && item.ID > 0 {
			ids = []int{item.ID}
		}
		var linked []Candidate
		var linkedIDs []int
		seenLocal := map[int]bool{}
		for _, id := range ids {
			if id <= 0 || id > len(items) || seenLocal[id] || usedIDs[id] {
				continue
			}
			seenLocal[id] = true
			linkedIDs = append(linkedIDs, id)
			linked = append(linked, items[id-1])
			if len(linked) >= 4 {
				break
			}
		}
		if len(linked) == 0 {
			continue
		}
		primary := linked[0]
		title := strings.TrimSpace(item.Title)
		summary := strings.TrimSpace(strings.ReplaceAll(item.Summary, "\r\n", "\n"))
		if counts[primary.Source] >= 3 || titles[title] || urls[primary.URL] ||
			strings.ContainsAny(title, "\r\n") || !validModelText(title, 1, 80) ||
			!validModelText(summary, 12, 320) ||
			strings.TrimRight(summary, "。！？!?") == strings.TrimRight(title, "。！？!?") {
			continue
		}
		key := releaseKey(item.Category, title)
		if releases[key] {
			continue
		}
		evidenceTexts := make([]string, len(linkedIDs))
		for i, id := range linkedIDs {
			evidenceTexts[i] = excerpts[id]
		}
		if !supportedFiguresMulti(linked, evidenceTexts, title+" "+summary) ||
			!supportedAttributionMulti(linked, evidenceTexts, title) ||
			!supportedAttributionMulti(linked, evidenceTexts, summary) {
			continue
		}

		// Sanitize optional deep fields; drop an invalid optional section rather than losing a valid story.
		body := strings.TrimSpace(strings.ReplaceAll(item.Body, "\r\n", "\n"))
		if body != "" {
			if !validModelText(body, 12, 2000) ||
				!supportedFiguresMulti(linked, evidenceTexts, body) ||
				!supportedAttributionMulti(linked, evidenceTexts, body) {
				body = ""
			}
		}
		var keyPoints []string
		for _, kp := range item.KeyPoints {
			kp = strings.TrimSpace(kp)
			if kp == "" || strings.ContainsAny(kp, "\r\n") || !plainText(kp, 200) {
				continue
			}
			if !supportedFiguresMulti(linked, evidenceTexts, kp) || !supportedAttributionMulti(linked, evidenceTexts, kp) {
				continue
			}
			keyPoints = append(keyPoints, kp)
			if len(keyPoints) >= 8 {
				break
			}
		}
		var tbl *Table
		if item.Table != nil && validTable(item.Table) {
			var cellText strings.Builder
			for _, h := range item.Table.Headers {
				cellText.WriteString(h)
				cellText.WriteByte(' ')
			}
			for _, row := range item.Table.Rows {
				for _, cell := range row {
					cellText.WriteString(cell)
					cellText.WriteByte(' ')
				}
			}
			if supportedFiguresMulti(linked, evidenceTexts, cellText.String()) {
				tbl = item.Table
			}
		}
		commentary := strings.TrimSpace(strings.ReplaceAll(item.Commentary, "\r\n", "\n"))
		if commentary != "" {
			if !validModelText(commentary, 6, 300) || !supportedAttributionMulti(linked, evidenceTexts, commentary) {
				commentary = ""
			}
		}

		var extraSources []SourceRef
		seenURL := map[string]bool{primary.URL: true}
		for _, c := range linked[1:] {
			if !seenURL[c.URL] && safeIssueLink(c.URL) {
				seenURL[c.URL] = true
				extraSources = append(extraSources, SourceRef{Publisher: c.Source, URL: c.URL})
			}
		}

		for _, id := range linkedIDs {
			usedIDs[id] = true
		}
		if key != "" {
			releases[key] = true
		}
		titles[title] = true
		urls[primary.URL] = true
		counts[primary.Source]++

		ov := title
		if idx < len(output.Overview) {
			cand := strings.TrimSpace(output.Overview[idx])
			if cand != "" && plainText(cand, 120) && !strings.ContainsAny(cand, "\r\n") {
				ov = cand
			}
		}
		picked = append(picked, pickedItem{
			article: Article{
				Title:      title,
				Category:   item.Category,
				Summary:    summary,
				Body:       body,
				KeyPoints:  keyPoints,
				Table:      tbl,
				Commentary: commentary,
				Publisher:  primary.Source,
				URL:        primary.URL,
				Sources:    extraSources,
			},
			overview: ov,
		})
	}
	if len(picked) < 5 {
		return Edition{}, fmt.Errorf("only %d of %d deep stories passed editorial checks", len(picked), len(output.Items))
	}
	if !slices.ContainsFunc(picked, func(p pickedItem) bool { return p.article.Category == leadCat }) {
		picked[0].article.Category, picked[1].article.Category = leadCat, leadCat
	}
	issue := Edition{Date: date}
	if !slices.Equal(allowed, categories) {
		issue.Categories = slices.Clone(allowed)
	}
	for _, cat := range allowed {
		for _, p := range picked {
			if p.article.Category == cat {
				issue.Articles = append(issue.Articles, p.article)
				issue.Overview = append(issue.Overview, p.overview)
			}
		}
	}
	if err := issue.ValidateWithCategories(allowed); err != nil {
		return Edition{}, err
	}
	return issue, nil
}

func validModelText(text string, minLen, maxLen int) bool {
	n := utf8.RuneCountInString(text)
	return n >= minLen && plainText(text, maxLen) && !strings.Contains(text, "@") && !strings.Contains(strings.ToLower(text), "www.") &&
		strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) })
}
