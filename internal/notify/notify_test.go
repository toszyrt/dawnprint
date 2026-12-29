package notify

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/toszyrt/dawnprint/internal/brief"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func testEdition() brief.Edition {
	return brief.Edition{
		Date:  "2026-12-29",
		Title: "晨印 AI 早报",
		Articles: []brief.Article{
			{Title: "模型正式发布上线", Category: "要闻", Summary: "新版支持本地批量处理中文文档。", Publisher: "来源A", URL: "https://example.org/1"},
			{Title: "研究取得重要进展", Category: "要闻", Summary: "团队在公开数据集上验证了新方法。", Publisher: "来源B", URL: "https://example.org/2"},
			{Title: "开发工具全面升级", Category: "开发生态", Summary: "开发者可在编辑器里直接运行测试。", Publisher: "来源A", URL: "https://example.org/3"},
			{Title: "新产品面向公众开放", Category: "产品应用", Summary: "用户可上传录音按发言人导出纪要。", Publisher: "来源B", URL: "https://example.org/4"},
			{Title: "行业评测标准更新", Category: "行业动态", Summary: "新条款要求公开测试集版本与环境。", Publisher: "来源A", URL: "https://example.org/5"},
		},
	}
}

func TestBuildPayloads(t *testing.T) {
	ed := testEdition()
	cases := []struct {
		opts Options
		want string
	}{
		{Options{Channel: "feishu", WebhookURL: "https://open.feishu.cn/open-apis/bot/v2/hook/abc", SiteURL: "https://demo.example"}, `"msg_type": "interactive"`},
		{Options{Channel: "dingtalk", WebhookURL: "https://oapi.dingtalk.com/robot/send?access_token=abc"}, `"msgtype": "markdown"`},
		{Options{Channel: "telegram", TelegramToken: "123:ABC", TelegramChatID: "@mychannel"}, `"chat_id": "@mychannel"`},
		{Options{Channel: "webhook", WebhookURL: "https://hooks.example/brief"}, `"edition":`},
	}
	for _, tc := range cases {
		_, raw, err := BuildPayload(tc.opts, ed)
		if err != nil {
			t.Fatalf("%s build failed: %v", tc.opts.Channel, err)
		}
		if !json.Valid(raw) || !strings.Contains(string(raw), tc.want) {
			t.Fatalf("%s missing %q in %s", tc.opts.Channel, tc.want, raw)
		}
	}
}

func TestSendRedactsWebhookErrors(t *testing.T) {
	ed := testEdition()
	secret := "https://hooks.example/secret-token-xyz"
	tr := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader(secret))}, nil
	})
	err := Send(t.Context(), Options{Channel: "feishu", WebhookURL: secret}, ed, tr)
	if err == nil || strings.Contains(err.Error(), "secret-token-xyz") {
		t.Fatalf("error should redact secrets, got %v", err)
	}
}
