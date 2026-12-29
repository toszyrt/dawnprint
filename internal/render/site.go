package render

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

//go:embed templates/site_index.html
var siteIndexSource string

var siteIndexTmpl = template.Must(template.New("site_index").Funcs(template.FuncMap{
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
}).Parse(siteIndexSource))

// ArchiveEntry is written to archive.json and used in the site sidebar.
type ArchiveEntry struct {
	Date       string   `json:"date"`
	Title      string   `json:"title"`
	Count      int      `json:"count"`
	LeadTitle  string   `json:"lead_title"`
	Overview   []string `json:"overview"`
	SearchBlob string   `json:"-"`
}

// LoadEditionsDir reads all valid edition JSON files from a directory.
func LoadEditionsDir(dir string) ([]Edition, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	byDate := map[string]Edition{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		var e Edition
		if err := json.Unmarshal(raw, &e); err != nil {
			continue
		}
		if err := e.Validate(); err != nil {
			continue
		}
		byDate[e.Date] = e
	}
	if len(byDate) == 0 {
		return nil, errors.New("no valid edition JSON files found in directory")
	}
	editions := make([]Edition, 0, len(byDate))
	for _, e := range byDate {
		editions = append(editions, e)
	}
	slices.SortFunc(editions, func(a, b Edition) int {
		return strings.Compare(b.Date, a.Date)
	})
	return editions, nil
}

// BuildSite generates a self-contained static archive website (HTML, Retro Paper HTML,
// Markdown, WeChat HTML, JSON, archive.json, rss.xml, and feed.json) ready for GitHub Pages.
func BuildSite(editions []Edition, outDir string, meta SiteMeta) error {
	if len(editions) == 0 {
		return errors.New("no editions to build site")
	}
	meta = meta.normalized()
	sorted := slices.Clone(editions)
	slices.SortFunc(sorted, func(a, b Edition) int {
		return strings.Compare(b.Date, a.Date)
	})
	for _, e := range sorted {
		if err := e.Validate(); err != nil {
			return fmt.Errorf("invalid edition %s: %w", e.Date, err)
		}
	}

	issuesDir := filepath.Join(outDir, "issues")
	if err := os.MkdirAll(issuesDir, 0755); err != nil {
		return err
	}

	archive := make([]ArchiveEntry, 0, len(sorted))
	for i, e := range sorted {
		ov := e.OverviewItems()
		archive = append(archive, ArchiveEntry{
			Date:       e.Date,
			Title:      editionTitle(e),
			Count:      len(e.Articles),
			LeadTitle:  e.Articles[0].Title,
			Overview:   ov,
			SearchBlob: strings.Join(ov, " "),
		})

		links := ReaderLinks{
			HomeURL:     "../index.html",
			MarkdownURL: e.Date + ".md",
			WeChatURL:   e.Date + ".wechat.html",
			PaperURL:    e.Date + ".paper.html",
			RSSURL:      "../rss.xml",
		}
		if meta.BaseURL != "" {
			links.CanonicalURL = meta.BaseURL + "/issues/" + e.Date + ".html"
		}
		if i+1 < len(sorted) {
			links.PrevURL = sorted[i+1].Date + ".html"
		}
		if i > 0 {
			links.NextURL = sorted[i-1].Date + ".html"
		}

		page, err := renderThemeHTML(e, meta.DefaultTheme, true, links)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(issuesDir, e.Date+".html"), page, 0644); err != nil {
			return err
		}
		paper, err := RenderPreview(e)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(issuesDir, e.Date+".paper.html"), paper, 0644); err != nil {
			return err
		}
		md, err := RenderMarkdown(e)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(issuesDir, e.Date+".md"), md, 0644); err != nil {
			return err
		}
		wx, err := RenderWeChat(e)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(issuesDir, e.Date+".wechat.html"), wx, 0644); err != nil {
			return err
		}
		rawJSON, err := json.MarshalIndent(e, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(issuesDir, e.Date+".json"), append(rawJSON, '\n'), 0644); err != nil {
			return err
		}
	}

	archiveJSON, err := json.MarshalIndent(archive, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "archive.json"), append(archiveJSON, '\n'), 0644); err != nil {
		return err
	}

	rssBytes, err := RenderRSS(sorted, meta)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "rss.xml"), rssBytes, 0644); err != nil {
		return err
	}

	feedJSON, err := RenderJSONFeed(sorted, meta)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "feed.json"), feedJSON, 0644); err != nil {
		return err
	}

	if strings.TrimSpace(meta.AssetsDir) != "" {
		if err := copyAssetsDir(meta.AssetsDir, filepath.Join(outDir, "assets")); err != nil {
			return err
		}
	}

	latest := sorted[0]
	var indexBuf bytes.Buffer
	err = siteIndexTmpl.Execute(&indexBuf, struct {
		Meta           SiteMeta
		DefaultTheme   string
		Archive        []ArchiveEntry
		Latest         Edition
		LatestTitle    string
		LatestLead     string
		LatestWeekday  string
		LatestReadMins int
		LatestOverview []string
	}{
		Meta:           meta,
		DefaultTheme:   string(meta.DefaultTheme),
		Archive:        archive,
		Latest:         latest,
		LatestTitle:    editionTitle(latest),
		LatestLead:     latest.Articles[0].Title,
		LatestWeekday:  editionWeekday(latest.Date),
		LatestReadMins: estimateReadMinutes(latest),
		LatestOverview: latest.OverviewItems(),
	})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outDir, "index.html"), indexBuf.Bytes(), 0644)
}

func copyAssetsDir(srcDir, dstDir string) error {
	entries, err := os.ReadDir(srcDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dstDir, 0755); err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".png" && ext != ".jpg" && ext != ".jpeg" && ext != ".webp" && ext != ".svg" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(srcDir, entry.Name()))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dstDir, entry.Name()), raw, 0644); err != nil {
			return err
		}
	}
	return nil
}
