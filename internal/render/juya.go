package render

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

// Theme selects the visual style for HTML, PNG, and share-card output.
type Theme string

const (
	ThemeNewspaper Theme = "newspaper"
	ThemeJuya      Theme = "juya"
	ThemeBlueprint Theme = "blueprint"
	ThemeInk       Theme = "ink"
)

// ParseTheme normalizes a CLI or config theme name.
func ParseTheme(raw string) (Theme, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "newspaper", "classic":
		return ThemeNewspaper, nil
	case "juya", "tea":
		return ThemeJuya, nil
	case "blueprint", "minimal":
		return ThemeBlueprint, nil
	case "ink", "dark":
		return ThemeInk, nil
	default:
		return "", errors.New("unsupported theme; expected newspaper, juya, blueprint, or ink")
	}
}

//go:embed templates/juya.html
var juyaSource string

var juyaTmpl = template.Must(template.New("juya").Funcs(template.FuncMap{
	"add1": func(i int) int { return i + 1 },
	"paragraphs": func(s string) []string {
		var out []string
		for _, p := range strings.Split(s, "\n") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return out
	},
}).Parse(juyaSource))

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

type juyaPageData struct {
	Theme        string
	Interactive  bool
	Title        string
	Tagline      string
	Description  string
	CoverImage   string
	Date         string
	Weekday      string
	Count        int
	ReadMinutes  int
	Sample       bool
	Overview     []string
	Categories   []string
	Articles     []Article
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

func renderJuyaHTML(e Edition, theme Theme, interactive bool, links ReaderLinks) ([]byte, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}
	if theme != ThemeInk && theme != ThemeBlueprint {
		theme = ThemeJuya
	}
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
	data := juyaPageData{
		Theme:        string(theme),
		Interactive:  interactive,
		Title:        editionTitle(e),
		Tagline:      e.Tagline,
		Description:  desc,
		CoverImage:   e.Articles[0].ImageURL,
		Date:         e.Date,
		Weekday:      editionWeekday(e.Date),
		Count:        len(e.Articles),
		ReadMinutes:  estimateReadMinutes(e),
		Sample:       isSampleEdition(e),
		Overview:     e.OverviewItems(),
		Categories:   cats,
		Articles:     e.Articles,
		HomeURL:      links.HomeURL,
		PrevURL:      links.PrevURL,
		NextURL:      links.NextURL,
		MarkdownURL:  links.MarkdownURL,
		WeChatURL:    links.WeChatURL,
		PaperURL:     links.PaperURL,
		RSSURL:       links.RSSURL,
		CanonicalURL: links.CanonicalURL,
	}
	var buf bytes.Buffer
	if err := juyaTmpl.Execute(&buf, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// RenderHTML produces a standalone responsive reader page in the requested theme.
func RenderHTML(e Edition, theme Theme) ([]byte, error) {
	if theme == ThemeNewspaper {
		return RenderPreview(e)
	}
	return renderJuyaHTML(e, theme, true, ReaderLinks{})
}

// RenderPNGWithTheme rasterizes an edition as a 1080px-wide PNG using the given theme.
func RenderPNGWithTheme(ctx context.Context, w io.Writer, e Edition, theme Theme) error {
	var page []byte
	var err error
	switch theme {
	case "", ThemeNewspaper:
		page, err = sheet(e)
	case ThemeJuya, ThemeBlueprint, ThemeInk:
		page, err = renderJuyaHTML(e, theme, false, ReaderLinks{})
	default:
		return errors.New("unsupported theme")
	}
	if err != nil {
		return err
	}
	return rasterize(ctx, w, page)
}
