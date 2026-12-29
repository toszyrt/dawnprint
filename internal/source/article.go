package source

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/net/html"

	"github.com/toszyrt/dawnprint/internal/brief"
)

const (
	maxArticleBytes = 2 << 20
	maxArticleRunes = 2600
)

// NewArticleFetcher returns a bounded, SSRF-safe HTTPS full-article extractor
// for Stage 2 deep brief generation. Social index URLs (WeChat/X) are skipped.
func NewArticleFetcher(direct, proxy *http.Client) brief.ArticleFetcher {
	if direct == nil {
		direct = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	}
	return func(ctx context.Context, rawURL string) (string, error) {
		if !safeArticleURL(rawURL) {
			return "", errors.New("unsafe or unsupported article URL")
		}
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		data, err := downloadArticle(ctx, direct, rawURL)
		if err != nil && proxy != nil && ctx.Err() == nil {
			data, err = downloadArticle(ctx, proxy, rawURL)
		}
		if err != nil {
			return "", err
		}
		text := ExtractArticleText(data, maxArticleRunes)
		if text == "" {
			return "", errors.New("empty extracted article text")
		}
		return text, nil
	}
}

func safeArticleURL(rawURL string) bool {
	if !brief.SafeIssueLink(rawURL) || brief.IsWeChatURL(rawURL) || brief.IsXPostURL(rawURL) {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return false
		}
	}
	return true
}

func downloadArticle(ctx context.Context, base *http.Client, rawURL string) ([]byte, error) {
	client := *base
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 || !safeArticleURL(req.URL.String()) {
			return http.ErrUseLastResponse
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Dawnprint/1.0)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,text/plain;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, httpFailure(resp.StatusCode)
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if ct != "" && !strings.Contains(ct, "text/html") && !strings.Contains(ct, "application/xhtml") && !strings.Contains(ct, "text/plain") {
		return nil, errors.New("non-text article content type")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxArticleBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxArticleBytes {
		data = data[:maxArticleBytes]
	}
	return data, nil
}

// ExtractArticleText extracts readable prose and table rows from an HTML article,
// preferring <article> or <main> containers and stripping navigation/chrome.
func ExtractArticleText(raw []byte, limit int) string {
	if limit <= 0 {
		limit = maxArticleRunes
	}
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return newsText(string(raw), limit)
	}
	root := selectMainNode(doc)
	if root == nil {
		root = doc
	}
	var blocks []string
	var collect func(*html.Node)
	collect = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "script", "style", "noscript", "svg", "nav", "footer", "aside", "form", "button", "iframe", "template":
				return
			case "header":
				// Skip top site headers outside <article>; keep headings inside <article>.
				if root.Data != "article" {
					return
				}
			case "tr":
				if row := extractTableRow(n); row != "" {
					blocks = append(blocks, row)
				}
				return
			case "p", "h1", "h2", "h3", "h4", "li", "blockquote", "pre":
				if text := cleanInlineText(n); text != "" {
					blocks = append(blocks, text)
				}
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			collect(c)
		}
	}
	collect(root)
	joined := strings.Join(blocks, "\n")
	if strings.TrimSpace(joined) == "" {
		joined = nodeText(root, limit)
	}
	runes := []rune(strings.TrimSpace(joined))
	if len(runes) > limit {
		return string(runes[:limit-1]) + "…"
	}
	return string(runes)
}

func selectMainNode(doc *html.Node) *html.Node {
	var bestArticle, bestMain, body *html.Node
	bestArticleLen, bestMainLen := 0, 0
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "article":
			if l := len(nodeText(n, 4000)); l > bestArticleLen {
				bestArticle, bestArticleLen = n, l
			}
		case n.Data == "main" || strings.EqualFold(attrValue(n, "role"), "main"):
			if l := len(nodeText(n, 4000)); l > bestMainLen {
				bestMain, bestMainLen = n, l
			}
		case n.Data == "body" && body == nil:
			body = n
		}
	}
	if bestArticle != nil && bestArticleLen >= 80 {
		return bestArticle
	}
	if bestMain != nil && bestMainLen >= 80 {
		return bestMain
	}
	return body
}

func extractTableRow(tr *html.Node) string {
	var cells []string
	for c := tr.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && (c.Data == "td" || c.Data == "th") {
			if txt := cleanInlineText(c); txt != "" {
				cells = append(cells, txt)
			}
		}
	}
	if len(cells) == 0 {
		return ""
	}
	return strings.Join(cells, " | ")
}

func cleanInlineText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if cur.Type == html.ElementNode {
			if slices.Contains([]string{"script", "style", "noscript", "svg", "button"}, cur.Data) {
				return
			}
		}
		if cur.Type == html.TextNode {
			b.WriteString(cur.Data)
			b.WriteByte(' ')
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	fields := strings.FieldsFunc(b.String(), func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) })
	return strings.Join(fields, " ")
}
