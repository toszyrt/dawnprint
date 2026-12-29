package render

import (
	"bytes"
	"fmt"
	"strings"
	"time"
)

func editionTitle(e Edition) string {
	if strings.TrimSpace(e.Title) != "" {
		return e.Title
	}
	return "晨印 AI 早报"
}

func editionWeekday(date string) string {
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return ""
	}
	return "星期" + string([]rune("日一二三四五六")[day.Weekday()])
}

func escapeMDCell(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

// RenderMarkdown outputs a Juya-style structured Markdown issue (YYYY-MM-DD.md)
// with a numbered overview (#1..#N), lead blockquotes, key points, tables,
// optional commentary, and attributed original source links.
func RenderMarkdown(e Edition) ([]byte, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	title := editionTitle(e)
	weekday := editionWeekday(e.Date)

	fmt.Fprintf(&buf, "# %s %s\n\n", title, e.Date)
	var meta []string
	if weekday != "" {
		meta = append(meta, weekday)
	}
	meta = append(meta, fmt.Sprintf("共 %d 则", len(e.Articles)))
	if e.Tagline != "" {
		meta = append(meta, e.Tagline)
	}
	fmt.Fprintf(&buf, "> %s\n\n", strings.Join(meta, " · "))

	buf.WriteString("## 概览\n\n")
	overview := e.OverviewItems()
	for i, line := range overview {
		fmt.Fprintf(&buf, "- %s `#%d`\n", line, i+1)
	}
	buf.WriteString("\n---\n")

	for i, a := range e.Articles {
		num := i + 1
		fmt.Fprintf(&buf, "\n## %s #%d\n\n", a.Title, num)
		fmt.Fprintf(&buf, "**%s** · %s\n\n", a.Category, a.Publisher)
		if a.ImageURL != "" {
			fmt.Fprintf(&buf, "![%s](%s)\n\n", a.Title, a.ImageURL)
		}
		for _, para := range strings.Split(a.Summary, "\n") {
			if p := strings.TrimSpace(para); p != "" {
				fmt.Fprintf(&buf, "> %s\n", p)
			}
		}
		buf.WriteString("\n")
		if a.Body != "" {
			buf.WriteString(a.Body)
			buf.WriteString("\n\n")
		}
		if len(a.KeyPoints) > 0 {
			for _, kp := range a.KeyPoints {
				fmt.Fprintf(&buf, "- %s\n", kp)
			}
			buf.WriteString("\n")
		}
		if a.Table != nil {
			buf.WriteString("|")
			for _, h := range a.Table.Headers {
				fmt.Fprintf(&buf, " %s |", escapeMDCell(h))
			}
			buf.WriteString("\n|")
			for range a.Table.Headers {
				buf.WriteString(" --- |")
			}
			buf.WriteString("\n")
			for _, row := range a.Table.Rows {
				buf.WriteString("|")
				for _, cell := range row {
					fmt.Fprintf(&buf, " %s |", escapeMDCell(cell))
				}
				buf.WriteString("\n")
			}
			buf.WriteString("\n")
		}
		if a.Commentary != "" {
			fmt.Fprintf(&buf, "> **点评**：%s\n\n", a.Commentary)
		}
		srcs := a.AllSources()
		links := make([]string, len(srcs))
		for j, s := range srcs {
			links[j] = fmt.Sprintf("[%s](%s)", s.Publisher, s.URL)
		}
		fmt.Fprintf(&buf, "来源：%s\n\n---\n", strings.Join(links, " · "))
	}

	fmt.Fprintf(&buf, "\n*由 Dawnprint · 晨印 生成 · %s*\n", e.Date)
	return buf.Bytes(), nil
}
