package brief

import (
	"strings"
	"testing"
)

func TestAttributionUsesSelectedCandidate(t *testing.T) {
	article := candidate{Source: "人人都是产品经理 AI", Title: "模型升级", Summary: "新模型定价不变"}
	for _, text := range []string{
		"据量子位报道，新模型定价不变。",
		"模型已升级。 据 TestingCatalog，定价不变。",
		"根据《金融时报》消息，训练将推迟。",
		"另据某某科技报报道，定价不变。",
		"量子位报道称定价不变。", "TechCrunch 披露新定价。", "据9to5Mac，定价不变。",
	} {
		if supportedAttribution(article, text) {
			t.Errorf("unexpected support for %s", text)
		}
	}
	for _, text := range []string{
		"根据用户反馈修改。数据和凭据仅保存在设备本地。", "据报道，模型已开放。",
		"据官方公告，价格未变。", "另据多家媒体报道，未调整价格。",
		"据人人都是产品经理报道，定价保持不变。", "研究人员用量子位表示状态。",
	} {
		if !supportedAttribution(article, text) {
			t.Errorf("unexpected rejection of %s", text)
		}
	}
	for _, tc := range []struct {
		item candidate
		text string
		want bool
	}{
		{candidate{Source: "The Verge AI"}, "据《the verge》报道，产品已上线。", true},
		{candidate{Source: "The VergeAI"}, "据 The Verge，产品已上线。", false},
		{candidate{Source: "9to5Mac · Grok"}, "据 9to5Mac，产品已上线。", true},
		{candidate{Source: "The Decoder", Summary: "According to the Financial Times, …"}, "据The Decoder援引金融时报，产品已上线。", true},
		{candidate{Source: "The Decoder"}, "据The Decoder援引金融时报，产品已上线。", false},
		{candidate{Title: "据某某科技报报道"}, "据某某科技报报道，产品已上线。", true},
		{candidate{Source: "OpenAI"}, "据 AI 报道，产品已上线。", false},
		{candidate{Source: "Nova News AI"}, "据外媒 Nova News 报道，产品已上线。", true},
		{candidate{Source: "Kimi"}, "据外媒 TestingCatalog，产品已上线。", false},
		{candidate{Source: "The", Title: "Verge"}, "据The Verge，产品已上线。", false},
	} {
		if got := supportedAttribution(tc.item, tc.text); got != tc.want {
			t.Errorf("%s (%+v): got %t", tc.text, tc.item, got)
		}
	}
}

func TestSocialIndexIsOnlyALead(t *testing.T) {
	item := candidate{Source: "AI 工具集 · 公众号", URL: sampleWechatLink, Title: "模型升级", Summary: "公众号线索，索引标注来源为量子位，未核验原文。"}
	if !supportedAttribution(item, "据量子位线索，模型升级。") ||
		supportedAttribution(item, "据量子位报道，模型升级。") ||
		supportedAttribution(item, "据机器之心线索，模型升级。") {
		t.Fatal("an index label only supports a qualified lead from that outlet")
	}
}

func TestComposeRejectsBorrowedBylinesBeforeCounting(t *testing.T) {
	items := append(modelCandidates(), candidate{Title: "模型正式发布", Source: "量子位", URL: "https://example.com/news"})
	// Same ID and/or title as valid stories. A rejected item must not block them.
	extra := `{"id":2,"category":"要闻","title":"模型正式发布","summary":"模型面向开发者开放。据量子位报道，定价不变。"},
		{"id":3,"category":"要闻","title":"量子位报道开发工具上线","summary":"开发者可在编辑器里直接运行测试和检查失败原因。"},`
	got, err := compose("2026-07-21", items, strings.Replace(modelOutput, `"items":[`, `"items":[`+extra, 1))
	if err != nil || len(got.Articles) != 5 {
		t.Fatalf("expected all five valid stories: %+v, %v", got, err)
	}
	for _, article := range got.Articles {
		if strings.Contains(article.Title+article.Summary, "量子位") {
			t.Fatalf("borrowed byline: %+v", article)
		}
	}
}
