package render

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// CardOptions controls per-article social share card export.
type CardOptions struct {
	Theme Theme
	PNG   bool
}

// ThemeCardData is the documented template contract passed to themes/<id>/card.html.
type ThemeCardData struct {
	Theme       string
	Title       string
	Tagline     string
	Date        string
	MonthDay    string
	Weekday     string
	Total       int
	Number      int
	IsCover     bool
	Overview    []string
	Article     Article
	SourceLabel string
}

func resolveCardTemplate(theme Theme) (string, *template.Template, error) {
	spec := strings.TrimSpace(string(theme))
	if spec == "" {
		spec = "tea"
	}
	lt, err := resolveTheme(spec)
	if err != nil {
		return "", nil, err
	}
	if lt.CardTmpl != nil {
		return lt.Info.ID, lt.CardTmpl, nil
	}
	// Fallback to the built-in tea card template if a theme omits card.html (e.g. newspaper).
	fallback, err := resolveTheme("tea")
	if err != nil || fallback.CardTmpl == nil {
		return "", nil, errors.New("no card template available")
	}
	return fallback.Info.ID, fallback.CardTmpl, nil
}

// RenderCoverCardHTML renders card #00 containing the numbered daily overview.
func RenderCoverCardHTML(e Edition, theme Theme) ([]byte, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}
	id, tmpl, err := resolveCardTemplate(theme)
	if err != nil {
		return nil, err
	}
	day, _ := time.Parse(time.DateOnly, e.Date)
	var buf bytes.Buffer
	err = tmpl.Execute(&buf, ThemeCardData{
		Theme:    id,
		Title:    editionTitle(e),
		Tagline:  e.Tagline,
		Date:     e.Date,
		MonthDay: day.Format("01.02"),
		Weekday:  editionWeekday(e.Date),
		Total:    len(e.Articles),
		Number:   0,
		IsCover:  true,
		Overview: e.OverviewItems(),
	})
	return buf.Bytes(), err
}

// RenderCardHTML renders one standalone 1080px share card for article index (0-based).
func RenderCardHTML(e Edition, index int, theme Theme) ([]byte, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}
	if index < 0 || index >= len(e.Articles) {
		return nil, fmt.Errorf("article index %d out of range", index)
	}
	id, tmpl, err := resolveCardTemplate(theme)
	if err != nil {
		return nil, err
	}
	a := e.Articles[index]
	srcs := a.AllSources()
	names := make([]string, len(srcs))
	for i, s := range srcs {
		names[i] = s.Publisher
	}
	day, _ := time.Parse(time.DateOnly, e.Date)
	var buf bytes.Buffer
	err = tmpl.Execute(&buf, ThemeCardData{
		Theme:       id,
		Title:       editionTitle(e),
		Date:        e.Date,
		MonthDay:    day.Format("01.02"),
		Weekday:     editionWeekday(e.Date),
		Total:       len(e.Articles),
		Number:      index + 1,
		Article:     a,
		SourceLabel: strings.Join(names, " · "),
	})
	return buf.Bytes(), err
}

// RenderCards writes a cover overview card (00-overview) plus one share card per article
// into outDir. When opts.PNG is true, each card is also rasterized via local headless browser.
func RenderCards(ctx context.Context, outDir string, e Edition, opts CardOptions) ([]string, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return nil, err
	}
	var files []string
	writeCard := func(stem string, page []byte) error {
		htmlPath := filepath.Join(outDir, stem+".html")
		if err := os.WriteFile(htmlPath, page, 0644); err != nil {
			return err
		}
		files = append(files, htmlPath)
		if opts.PNG {
			var pngBuf bytes.Buffer
			if err := rasterize(ctx, &pngBuf, page); err != nil {
				return err
			}
			pngPath := filepath.Join(outDir, stem+".png")
			if err := os.WriteFile(pngPath, pngBuf.Bytes(), 0644); err != nil {
				return err
			}
			files = append(files, pngPath)
		}
		return nil
	}

	cover, err := RenderCoverCardHTML(e, opts.Theme)
	if err != nil {
		return nil, err
	}
	if err := writeCard("00-overview", cover); err != nil {
		return nil, err
	}
	for i := range e.Articles {
		page, err := RenderCardHTML(e, i, opts.Theme)
		if err != nil {
			return nil, err
		}
		if err := writeCard(fmt.Sprintf("%02d", i+1), page); err != nil {
			return nil, err
		}
	}
	return files, nil
}
