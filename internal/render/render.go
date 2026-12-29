package render

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"html/template"
	"io"
	"io/fs"
	"net/url"
	"strings"
	"time"

	"github.com/toszyrt/dawnprint/internal/brief"
	builtinThemes "github.com/toszyrt/dawnprint/themes"
)

type Edition = brief.Edition
type Article = brief.Article

var (
	pageSource    = mustReadThemeFile("newspaper/page.html")
	previewSource = mustReadThemeFile("newspaper/preview.html")
	previewScript = mustReadThemeFile("newspaper/preview.js")
	readingPage   = template.Must(template.Must(template.New("preview").Parse(previewSource)).New("newspaper").Parse(pageSource))
)

func mustReadThemeFile(path string) string {
	b, err := fs.ReadFile(builtinThemes.FS, path)
	if err != nil {
		panic("dawnprint: missing embedded theme asset " + path + ": " + err.Error())
	}
	return string(b)
}

type column struct {
	Name     string
	Articles []Article
}

type newspaper struct {
	Preview       template.JS
	ISODate       string
	Date, Weekday string
	Sample        bool
	Lead          Article
	Count         int
	Sections      []column
}

func sheet(e Edition) ([]byte, error) {
	return renderIssue(e, false)
}

// RenderPreview adds a responsive reader and a local PNG download to the paper.
func RenderPreview(e Edition) ([]byte, error) {
	return renderIssue(e, true)
}

// PreviewScriptHash returns the unquoted CSP hash for the embedded script.
func PreviewScriptHash() string {
	sum := sha256.Sum256([]byte(previewScript))
	return "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
}

func renderIssue(e Edition, preview bool) ([]byte, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}
	day, _ := time.Parse(time.DateOnly, e.Date)
	issue := newspaper{Date: day.Format("2006.01.02"), Weekday: string([]rune("日一二三四五六")[day.Weekday()]), Lead: e.Articles[0], Count: len(e.Articles)}
	if preview {
		// Only this fixed, embedded script is trusted. All article fields are
		// rendered separately by html/template, never inserted into JavaScript.
		issue.Preview = template.JS(previewScript)
		issue.ISODate = e.Date
	}
	index := map[string]int{}
	for n, a := range e.Articles {
		u, _ := url.Parse(a.URL)
		if strings.EqualFold(u.Hostname(), "example.org") {
			issue.Sample = true
		}
		if n == 0 {
			continue
		}
		i, ok := index[a.Category]
		if !ok {
			i = len(issue.Sections)
			index[a.Category] = i
			issue.Sections = append(issue.Sections, column{Name: a.Category})
		}
		sect := &issue.Sections[i]
		sect.Articles = append(sect.Articles, a)
	}
	var buf bytes.Buffer
	if err := readingPage.Execute(&buf, issue); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// RenderPNG writes the entire issue as a single 1080-pixel-wide newspaper.
// Links remain in Edition for readers that consume the accompanying JSON.
func RenderPNG(ctx context.Context, w io.Writer, e Edition) error {
	page, err := sheet(e)
	if err != nil {
		return err
	}
	return rasterize(ctx, w, page)
}
