package render

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
)

// CardOptions controls per-article social share card export.
type CardOptions struct {
	Theme Theme
	PNG   bool
}

var cardTmpl = template.Must(template.New("card").Funcs(template.FuncMap{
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
}).Parse(`<!doctype html>
<html lang="zh-CN" data-theme="{{.Theme}}">
<head>
<meta charset="utf-8">
<title>{{.Title}} · {{.Date}} · #{{.Number}}</title>
<style>
* { box-sizing:border-box; margin:0; padding:0 }
:root {
  --bg: #f4ece0; --card: #fffdf8; --alt: #faf3e6; --ink: #241e18; --muted: #766656;
  --accent: #c85a17; --accent-soft: #f5e2cf; --sage: #2d6a4f; --sage-soft: #edf6f1; --border: #e5d8c4;
  --serif: "Songti SC", "Noto Serif CJK SC", "Source Han Serif SC", Georgia, serif;
  --sans: -apple-system, BlinkMacSystemFont, "PingFang SC", "Noto Sans CJK SC", "Microsoft YaHei", sans-serif;
}
html[data-theme="blueprint"] {
  --bg: #eaf2fb; --card: #ffffff; --alt: #f2f7fd; --ink: #132238; --muted: #526580;
  --accent: #1d4ed8; --accent-soft: #dbeafe; --sage: #0f766e; --sage-soft: #ecfdf5; --border: #cbd9ec;
}
html[data-theme="ink"] {
  --bg: #0c0e12; --card: #161a22; --alt: #1f2430; --ink: #f1ede4; --muted: #98a1b5;
  --accent: #f59e0b; --accent-soft: rgba(245,158,11,.15); --sage: #34d399; --sage-soft: rgba(52,211,153,.12); --border: #2c3342;
}
body {
  width: 1080px; background: var(--bg); color: var(--ink);
  font-family: var(--sans); padding: 48px; overflow-wrap: anywhere;
}
.card {
  background: var(--card); border: 2px solid var(--border); border-top: 10px solid var(--accent);
  border-radius: 28px; padding: 54px 56px 48px; min-height: 1180px;
  display: flex; flex-direction: column; justify-content: space-between;
}
.top { display: flex; justify-content: space-between; align-items: center; padding-bottom: 26px; border-bottom: 2px dashed var(--border) }
.brand { font-family: var(--serif); font-size: 34px; font-weight: 900; color: var(--accent); letter-spacing: .05em }
.stamp { font-size: 26px; color: var(--muted); font-variant-numeric: tabular-nums }
.content { flex: 1; padding: 36px 0 }
.badges { display: flex; gap: 14px; align-items: center; margin-bottom: 24px }
.num { background: var(--accent); color: #fff; font-size: 26px; font-weight: 800; padding: 6px 18px; border-radius: 10px }
.cat { background: var(--accent-soft); color: var(--accent); font-size: 26px; font-weight: 700; padding: 6px 18px; border-radius: 10px }
h1 { font-family: var(--serif); font-size: 54px; font-weight: 900; line-height: 1.32; margin-bottom: 28px; text-wrap: balance }
.quote {
  background: var(--alt); border-left: 8px solid var(--accent); border-radius: 0 16px 16px 0;
  padding: 26px 30px; font-size: 32px; line-height: 1.65; margin-bottom: 28px;
}
.body p { font-size: 30px; line-height: 1.72; margin-bottom: 18px; text-align: justify }
.kps { list-style: none; background: var(--alt); border: 1px solid var(--border); border-radius: 16px; padding: 20px 28px; margin: 22px 0 }
.kps li { font-size: 28px; line-height: 1.6; margin: 12px 0; padding-left: 34px; position: relative }
.kps li::before { content: "▸"; position: absolute; left: 0; color: var(--accent); font-weight: 900 }
.tbl { width: 100%; border-collapse: collapse; margin: 22px 0; font-size: 24px }
.tbl th, .tbl td { border: 1px solid var(--border); padding: 12px 16px; text-align: left }
.tbl th { background: var(--alt); font-weight: 800 }
.note { background: var(--sage-soft); border-left: 8px solid var(--sage); border-radius: 0 16px 16px 0; padding: 22px 26px; font-size: 28px; line-height: 1.62; margin-top: 22px }
.note strong { color: var(--sage) }
.overview-item { display: flex; gap: 18px; align-items: baseline; font-size: 31px; line-height: 1.55; margin: 20px 0 }
.ov-num { background: var(--accent); color: #fff; font-size: 24px; font-weight: 800; padding: 4px 12px; border-radius: 8px; flex-shrink: 0 }
.bottom { display: flex; justify-content: space-between; align-items: center; padding-top: 26px; border-top: 2px solid var(--border); font-size: 24px; color: var(--muted) }
</style>
</head>
<body>
<div class="card">
  <div class="top">
    <span class="brand">{{.Title}}</span>
    <span class="stamp">{{.Date}} · {{.Weekday}}</span>
  </div>
  <div class="content">
    {{if .IsCover}}
    <div class="badges"><span class="num">今日概览</span><span class="cat">共 {{.Total}} 则</span></div>
    <h1>{{.Date}} AI 行业速览</h1>
    {{range $i, $line := .Overview}}
    <div class="overview-item"><span class="ov-num">#{{add1 $i}}</span><span>{{$line}}</span></div>
    {{end}}
    {{else}}
    <div class="badges"><span class="num">#{{.Number}} / {{.Total}}</span><span class="cat">{{.Article.Category}}</span></div>
    <h1>{{.Article.Title}}</h1>
    <div class="quote">{{range paragraphs .Article.Summary}}<p>{{.}}</p>{{end}}</div>
    {{if .Article.Body}}<div class="body">{{range paragraphs .Article.Body}}<p>{{.}}</p>{{end}}</div>{{end}}
    {{if .Article.KeyPoints}}<ul class="kps">{{range .Article.KeyPoints}}<li>{{.}}</li>{{end}}</ul>{{end}}
    {{if .Article.Table}}
    <table class="tbl">
      <thead><tr>{{range .Article.Table.Headers}}<th>{{.}}</th>{{end}}</tr></thead>
      <tbody>{{range .Article.Table.Rows}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>{{end}}</tbody>
    </table>
    {{end}}
    {{if .Article.Commentary}}<div class="note"><strong>编辑点评：</strong>{{.Article.Commentary}}</div>{{end}}
    {{end}}
  </div>
  <div class="bottom">
    <span>{{if .IsCover}}{{.Tagline}}{{else}}来源：{{.SourceLabel}}{{end}}</span>
    <span>Dawnprint · 晨印</span>
  </div>
</div>
</body>
</html>
`))

type cardData struct {
	Theme       string
	Title       string
	Tagline     string
	Date        string
	Weekday     string
	Total       int
	Number      int
	IsCover     bool
	Overview    []string
	Article     Article
	SourceLabel string
}

// RenderCoverCardHTML renders card #00 containing the numbered daily overview.
func RenderCoverCardHTML(e Edition, theme Theme) ([]byte, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}
	if theme != ThemeInk && theme != ThemeBlueprint {
		theme = ThemeJuya
	}
	var buf bytes.Buffer
	err := cardTmpl.Execute(&buf, cardData{
		Theme:    string(theme),
		Title:    editionTitle(e),
		Tagline:  e.Tagline,
		Date:     e.Date,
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
	if theme != ThemeInk && theme != ThemeBlueprint {
		theme = ThemeJuya
	}
	a := e.Articles[index]
	srcs := a.AllSources()
	names := make([]string, len(srcs))
	for i, s := range srcs {
		names[i] = s.Publisher
	}
	var buf bytes.Buffer
	err := cardTmpl.Execute(&buf, cardData{
		Theme:       string(theme),
		Title:       editionTitle(e),
		Date:        e.Date,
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
