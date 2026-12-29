package render

import (
	"bytes"
	"context"
	"io"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Theme identifies a built-in theme ID, alias, or local theme directory path.
type Theme string

const (
	ThemeNewspaper Theme = "newspaper"
	ThemeTea       Theme = "tea"
	ThemeSwiss     Theme = "swiss"
	ThemeObsidian  Theme = "obsidian"

	// Legacy aliases preserved for backward compatibility.
	ThemeJuya      Theme = "tea"
	ThemeBlueprint Theme = "swiss"
	ThemeInk       Theme = "obsidian"
)

// ParseTheme validates a built-in theme ID, alias, or local theme directory path.
func ParseTheme(raw string) (Theme, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ThemeNewspaper, nil
	}
	lt, err := resolveTheme(raw)
	if err != nil {
		return "", err
	}
	if lt.Info.External {
		return Theme(raw), nil
	}
	return Theme(lt.Info.ID), nil
}

// ReaderLinks wires navigation and sharing links for multi-day static archive pages.
type ReaderLinks struct {
	HomeURL      string
	PrevURL      string
	NextURL      string
	MarkdownURL  string
	WeChatURL    string
	PaperURL     string
	RSSURL       string
	CanonicalURL string
}

// ThemePageData is the documented template contract passed to themes/<id>/page.html.
type ThemePageData struct {
	Theme        string
	Interactive  bool
	Title        string
	Tagline      string
	Description  string
	CoverImage   string
	Date         string
	Year         string
	MonthDay     string
	Weekday      string
	Count        int
	ReadMinutes  int
	Sample       bool
	Overview     []string
	Categories   []string
	Articles     []Article
	Themes       []ThemeInfo
	HomeURL      string
	PrevURL      string
	NextURL      string
	MarkdownURL  string
	WeChatURL    string
	PaperURL     string
	RSSURL       string
	CanonicalURL string
}

func isSampleEdition(e Edition) bool {
	for _, a := range e.Articles {
		u, _ := url.Parse(a.URL)
		if strings.EqualFold(u.Hostname(), "example.org") {
			return true
		}
	}
	return false
}

func estimateReadMinutes(e Edition) int {
	total := 0
	for _, a := range e.Articles {
		total += utf8.RuneCountInString(a.Title) + utf8.RuneCountInString(a.Summary) + utf8.RuneCountInString(a.Body) + utf8.RuneCountInString(a.Commentary)
		for _, kp := range a.KeyPoints {
			total += utf8.RuneCountInString(kp)
		}
	}
	mins := (total + 399) / 400
	if mins < 1 {
		return 1
	}
	return mins
}

func buildPageData(e Edition, themeID string, interactive bool, links ReaderLinks) ThemePageData {
	var cats []string
	for _, a := range e.Articles {
		if !slices.Contains(cats, a.Category) {
			cats = append(cats, a.Category)
		}
	}
	desc := e.Articles[0].Title
	if e.Tagline != "" {
		desc = e.Articles[0].Title + " — " + e.Tagline
	}
	day, _ := time.Parse(time.DateOnly, e.Date)
	return ThemePageData{
		Theme:        themeID,
		Interactive:  interactive,
		Title:        editionTitle(e),
		Tagline:      e.Tagline,
		Description:  desc,
		CoverImage:   e.Articles[0].ImageURL,
		Date:         e.Date,
		Year:         day.Format("2006"),
		MonthDay:     day.Format("01.02"),
		Weekday:      editionWeekday(e.Date),
		Count:        len(e.Articles),
		ReadMinutes:  estimateReadMinutes(e),
		Sample:       isSampleEdition(e),
		Overview:     e.OverviewItems(),
		Categories:   cats,
		Articles:     e.Articles,
		Themes:       ListThemes(),
		HomeURL:      links.HomeURL,
		PrevURL:      links.PrevURL,
		NextURL:      links.NextURL,
		MarkdownURL:  links.MarkdownURL,
		WeChatURL:    links.WeChatURL,
		PaperURL:     links.PaperURL,
		RSSURL:       links.RSSURL,
		CanonicalURL: links.CanonicalURL,
	}
}

func renderThemeHTML(e Edition, theme Theme, interactive bool, links ReaderLinks) ([]byte, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}
	lt, err := resolveTheme(string(theme))
	if err != nil {
		return nil, err
	}
	if lt.Info.Mode == "newspaper" {
		if interactive {
			return RenderPreview(e)
		}
		return sheet(e)
	}
	data := buildPageData(e, lt.Info.ID, interactive, links)
	var buf bytes.Buffer
	if err := lt.PageTmpl.Execute(&buf, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// RenderHTML produces a standalone responsive reader page in any built-in or external theme.
func RenderHTML(e Edition, theme Theme) ([]byte, error) {
	return renderThemeHTML(e, theme, true, ReaderLinks{})
}

// RenderPNGWithTheme rasterizes an edition as a 1080px-wide PNG using any built-in or external theme.
func RenderPNGWithTheme(ctx context.Context, w io.Writer, e Edition, theme Theme) error {
	page, err := renderThemeHTML(e, theme, false, ReaderLinks{})
	if err != nil {
		return err
	}
	return rasterize(ctx, w, page)
}
