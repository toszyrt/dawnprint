package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/toszyrt/dawnprint/internal/brief"
)

// Options configures a push notification target.
type Options struct {
	Channel        string // feishu | dingtalk | telegram | webhook
	WebhookURL     string // used for feishu, dingtalk, webhook
	TelegramToken  string // bot token for telegram
	TelegramChatID string // chat/channel ID for telegram
	SiteURL        string // optional link to the web archive issue
}

func validTargetURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.User != nil {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	return u.Scheme == "http" && (strings.EqualFold(u.Hostname(), "localhost") || net.ParseIP(u.Hostname()).IsLoopback())
}

func editionHeading(e brief.Edition) string {
	title := strings.TrimSpace(e.Title)
	if title == "" {
		title = "晨印 AI 早报"
	}
	return fmt.Sprintf("%s %s（共 %d 则）", title, e.Date, len(e.Articles))
}

func digestLines(e brief.Edition, siteURL string) string {
	var b strings.Builder
	ov := e.OverviewItems()
	for i, line := range ov {
		fmt.Fprintf(&b, "%d. %s\n", i+1, line)
	}
	if siteURL != "" {
		issueURL := strings.TrimRight(siteURL, "/") + "/issues/" + e.Date + ".html"
		fmt.Fprintf(&b, "\n阅读全文：%s", issueURL)
	}
	return strings.TrimSpace(b.String())
}

// BuildPayload constructs the HTTP endpoint URL and JSON payload for the configured channel.
func BuildPayload(opts Options, e brief.Edition) (string, []byte, error) {
	if err := e.Validate(); err != nil {
		return "", nil, err
	}
	ch := strings.ToLower(strings.TrimSpace(opts.Channel))
	heading := editionHeading(e)
	summary := digestLines(e, opts.SiteURL)

	var target string
	var payload any

	switch ch {
	case "feishu":
		target = strings.TrimSpace(opts.WebhookURL)
		if !validTargetURL(target) {
			return "", nil, errors.New("invalid Feishu webhook URL")
		}
		elements := []map[string]any{
			{
				"tag":     "markdown",
				"content": fmt.Sprintf("**头条**：%s\n\n%s\n\n---\n%s", e.Articles[0].Title, e.Articles[0].Summary, summary),
			},
		}
		if opts.SiteURL != "" {
			issueURL := strings.TrimRight(opts.SiteURL, "/") + "/issues/" + e.Date + ".html"
			elements = append(elements, map[string]any{
				"tag": "action",
				"actions": []map[string]any{
					{
						"tag":  "button",
						"type": "primary",
						"text": map[string]string{"tag": "plain_text", "content": "阅读完整早报"},
						"url":  issueURL,
					},
				},
			})
		}
		payload = map[string]any{
			"msg_type": "interactive",
			"card": map[string]any{
				"header": map[string]any{
					"template": "orange",
					"title":    map[string]string{"tag": "plain_text", "content": heading},
				},
				"elements": elements,
			},
		}
	case "dingtalk":
		target = strings.TrimSpace(opts.WebhookURL)
		if !validTargetURL(target) {
			return "", nil, errors.New("invalid DingTalk webhook URL")
		}
		md := fmt.Sprintf("### %s\n\n> **头条**：%s\n\n%s", heading, e.Articles[0].Title, summary)
		payload = map[string]any{
			"msgtype": "markdown",
			"markdown": map[string]string{
				"title": heading,
				"text":  md,
			},
		}
	case "telegram":
		token := strings.TrimSpace(opts.TelegramToken)
		chatID := strings.TrimSpace(opts.TelegramChatID)
		if token == "" || chatID == "" {
			return "", nil, errors.New("telegram requires bot token and chat ID")
		}
		target = "https://api.telegram.org/bot" + token + "/sendMessage"
		if opts.WebhookURL != "" && validTargetURL(opts.WebhookURL) {
			target = strings.TrimSpace(opts.WebhookURL)
		}
		payload = map[string]any{
			"chat_id":                  chatID,
			"text":                     heading + "\n\n" + summary,
			"disable_web_page_preview": true,
		}
	case "webhook":
		target = strings.TrimSpace(opts.WebhookURL)
		if !validTargetURL(target) {
			return "", nil, errors.New("invalid webhook URL")
		}
		payload = map[string]any{
			"date":     e.Date,
			"title":    heading,
			"overview": e.OverviewItems(),
			"site_url": opts.SiteURL,
			"edition":  e,
		}
	default:
		return "", nil, errors.New("unsupported channel; expected feishu, dingtalk, telegram, or webhook")
	}

	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", nil, err
	}
	return target, append(raw, '\n'), nil
}

// Send delivers the edition digest to the configured notification channel.
func Send(ctx context.Context, opts Options, e brief.Edition, transport http.RoundTripper) error {
	target, body, err := BuildPayload(opts, e)
	if err != nil {
		return err
	}
	if transport == nil {
		transport = &http.Transport{DisableKeepAlives: true}
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return errors.New("cannot build notification request")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("notification request failed")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("notification HTTP %d", resp.StatusCode)
	}
	return nil
}
