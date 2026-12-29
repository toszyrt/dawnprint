package render

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/toszyrt/dawnprint/internal/brief"
)

// SiteMeta configures public metadata for RSS, JSON Feed, and static archive sites.
type SiteMeta struct {
	Title        string
	Description  string
	BaseURL      string
	DefaultTheme Theme
	AssetsDir    string
}

func (m SiteMeta) normalized() SiteMeta {
	if strings.TrimSpace(m.Title) == "" {
		m.Title = "晨印 AI 早报"
	}
	if strings.TrimSpace(m.Description) == "" {
		m.Description = "开源 AI 行业早报与多端归档"
	}
	m.BaseURL = strings.TrimRight(strings.TrimSpace(m.BaseURL), "/")
	if strings.TrimSpace(string(m.DefaultTheme)) == "" {
		m.DefaultTheme = ThemeTea
	} else if t, err := ParseTheme(string(m.DefaultTheme)); err == nil {
		m.DefaultTheme = t
	} else {
		m.DefaultTheme = ThemeTea
	}
	return m
}

type rssDocument struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	AtomNS  string     `xml:"xmlns:atom,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssAtomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
	Type string `xml:"type,attr"`
}

type rssChannel struct {
	Title         string       `xml:"title"`
	Link          string       `xml:"link"`
	Description   string       `xml:"description"`
	Language      string       `xml:"language"`
	LastBuildDate string       `xml:"lastBuildDate"`
	AtomLink      *rssAtomLink `xml:"atom:link,omitempty"`
	Items         []rssItem    `xml:"item"`
}

type rssCDATA struct {
	Value string `xml:",cdata"`
}

type rssGUID struct {
	IsPermaLink bool   `xml:"isPermaLink,attr"`
	Value       string `xml:",chardata"`
}

type rssItem struct {
	Title       string   `xml:"title"`
	Link        string   `xml:"link,omitempty"`
	GUID        rssGUID  `xml:"guid"`
	PubDate     string   `xml:"pubDate"`
	Description rssCDATA `xml:"description"`
}

// RenderRSS builds a standard RSS 2.0 feed from a collection of editions,
// ordered newest-first with full WeChat-compatible HTML bodies.
func RenderRSS(editions []Edition, meta SiteMeta) ([]byte, error) {
	if len(editions) == 0 {
		return nil, errors.New("no editions to include in RSS feed")
	}
	meta = meta.normalized()
	sorted := slices.Clone(editions)
	slices.SortFunc(sorted, func(a, b Edition) int {
		return strings.Compare(b.Date, a.Date)
	})

	items := make([]rssItem, 0, len(sorted))
	var latest time.Time
	for _, e := range sorted {
		if err := e.Validate(); err != nil {
			return nil, fmt.Errorf("invalid edition %s: %w", e.Date, err)
		}
		htmlBody, err := RenderWeChat(e)
		if err != nil {
			return nil, err
		}
		day, _ := time.ParseInLocation(time.DateOnly, e.Date, brief.Shanghai)
		pub := time.Date(day.Year(), day.Month(), day.Day(), 7, 0, 0, 0, brief.Shanghai)
		if pub.After(latest) {
			latest = pub
		}
		issueLink := fmt.Sprintf("issues/%s.html", e.Date)
		guidPerma := false
		if meta.BaseURL != "" {
			issueLink = meta.BaseURL + "/" + issueLink
			guidPerma = true
		}
		items = append(items, rssItem{
			Title:       fmt.Sprintf("%s %s（%d 则）", editionTitle(e), e.Date, len(e.Articles)),
			Link:        issueLink,
			GUID:        rssGUID{IsPermaLink: guidPerma, Value: "dawnprint:" + e.Date},
			PubDate:     pub.Format(time.RFC1123Z),
			Description: rssCDATA{Value: string(htmlBody)},
		})
	}

	channelLink := meta.BaseURL
	if channelLink == "" {
		channelLink = "https://github.com/toszyrt/dawnprint"
	}
	var atomSelf *rssAtomLink
	if meta.BaseURL != "" {
		atomSelf = &rssAtomLink{
			Href: meta.BaseURL + "/rss.xml",
			Rel:  "self",
			Type: "application/rss+xml",
		}
	}
	doc := rssDocument{
		Version: "2.0",
		AtomNS:  "http://www.w3.org/2005/Atom",
		Channel: rssChannel{
			Title:         meta.Title,
			Link:          channelLink,
			Description:   meta.Description,
			Language:      "zh-CN",
			LastBuildDate: latest.Format(time.RFC1123Z),
			AtomLink:      atomSelf,
			Items:         items,
		},
	}
	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}
