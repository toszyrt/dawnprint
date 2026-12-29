package source

import (
	"bytes"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"
)

var (
	xPostURL = regexp.MustCompile(`^https://x\.com/([A-Za-z0-9_]{1,15})/status/([1-9][0-9]{15,19})$`)
	// Prefer concrete changes over commentary, including announcements from
	// previously unseen accounts. Do not infer verified status from the index.
	changeSignal = regexp.MustCompile(`(?i)发布|上线|推出|开放|开源|支持|升级|新增|更新|测试版|限额|配额|定价|降价|额度|下线|停用|训练完成|完成训练|beta|release|launch`)
	aiTopic      = regexp.MustCompile(`(?i)人工智能|大模型|智能体|推理|模型|开源权重|混元|元宝|豆包|千问|通义|字节跳动.{0,8}AI|月之暗面|智谱|深度求索|阶跃星辰|生数科技|快手可灵|小米MiMo|\bAI\b|LLM|agent|GPT|OpenAI|Anthropic|Claude|Codex|Gemini|DeepMind|Grok|Mistral|DeepSeek|Kimi|MiniMax|Qwen|Qoder|TRAE|Seedance|Hunyuan|GLM-`)
)

// One public cross-vendor index, with no X API, credentials or per-user
// requests. Keep the editorial headline, not the post text or quoted posts.
func (s newsSource) radarArticles(data []byte, now time.Time) ([]candidate, error) {
	return s.radarBetween(data, now, now.Add(-24*time.Hour))
}

func (s newsSource) radarBetween(data []byte, now, since time.Time) ([]candidate, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var priority, updates, other []candidate
	seen := map[string]bool{}
	found := false
	for row := range doc.Descendants() {
		if row.Type != html.ElementNode || row.Data != "li" ||
			!slices.Contains(strings.Fields(attrValue(row, "class")), "radar-entry") {
			continue
		}
		var title, link, stamp string
		for n := range row.Descendants() {
			if n.Type != html.ElementNode {
				continue
			}
			switch {
			case n.Data == "time" && stamp == "":
				stamp = attrValue(n, "datetime")
			case n.Data == "h2" && slices.Contains(strings.Fields(attrValue(n, "class")), "radar-entry-title"):
				title = nodeText(n, 160)
			case n.Data == "a" && nodeText(n, 32) == "查看 X 原帖":
				link = attrValue(n, "href")
			}
		}
		match := xPostURL.FindStringSubmatch(link)
		published, err := time.Parse(time.RFC3339, stamp)
		if match == nil || err != nil || title == "" {
			continue
		}
		found = true
		if seen[match[2]] || published.After(now) || published.Before(since) {
			continue
		}
		seen[match[2]] = true
		c := candidate{Title: title, Summary: "X 线索，索引标注的发帖账号为 " + match[1] + "，仅有标题。", URL: link, Source: s.name}
		switch {
		case changeSignal.MatchString(title) && radarAccounts.MatchString(match[1]):
			priority = append(priority, c)
		case changeSignal.MatchString(title):
			updates = append(updates, c)
		case aiTopic.MatchString(title):
			other = append(other, c)
		}
	}
	if !found {
		return nil, errors.New("missing dated X index entries")
	}
	return slices.Concat(priority, updates, other), nil
}

// The feed's own links differ only by fragment. Use the unique attributed
// WeChat permalink from the item's HTML, without following it or copying prose.
func (s newsSource) wechatLead(item feedItem) (candidate, bool) {
	title := newsText(item.Title, 160)
	if !aiTopic.MatchString(title) || !strings.Contains(item.Encoded, "https://mp.weixin.qq.com/s/") {
		return candidate{}, false
	}
	doc, err := html.Parse(strings.NewReader(item.Encoded))
	if err != nil {
		return candidate{}, false
	}
	var link, label string
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "a" {
			continue
		}
		href := attrValue(n, "href")
		if !wechatLink(href) {
			continue
		}
		if link != "" && link != href {
			return candidate{}, false
		}
		link, label = href, nodeText(n, 64)
	}
	if link == "" || label == "" {
		return candidate{}, false
	}
	return candidate{Title: title, Summary: "公众号线索，索引标注来源为" + label + "，未核验原文。", URL: link, Source: s.name}, true
}
