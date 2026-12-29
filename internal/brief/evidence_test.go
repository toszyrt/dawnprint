package brief

import (
	"strings"
	"testing"
)

func TestFiguresComeFromOneCandidate(t *testing.T) {
	for _, url := range []string{sampleWechatLink, "https://x.com/team/status/2000000000000000010"} {
		c := candidate{Title: "示例模型 5.2 支持更长上下文", Summary: "索引标注 89 分", URL: url}
		if !supportedFigures(c, "示例模型 5.2 升级") || supportedFigures(c, "示例模型获得 89 分") {
			t.Fatal("the index label and other stories cannot substantiate new figures")
		}
	}
	c := candidate{Title: "Model 5.2 update", Summary: "December 12. $0.30 per million, 277,000 tokens."}
	for _, text := range []string{"12月发布 5.2 版", "每百万 0.30 美元", "输出 27.7万 Token"} {
		if !supportedFigures(c, text) {
			t.Errorf("unexpected rejection of %s", text)
		}
	}
	for _, text := range []string{"价格 1.20 美元", "升级到 5.3 版", "10月中旬完成评估"} {
		if supportedFigures(c, text) {
			t.Errorf("missing support for %s", text)
		}
	}
}

func TestReleaseKeysDistinguishModelsAndFollowUps(t *testing.T) {
	key := releaseKey("要闻", "甲发布新模型 Example K3.2 Flash，支持长上下文")
	if key == "" || key != releaseKey("模型发布", "乙推出Example K3.2 Flash") {
		t.Fatal("same release across languages and publishers")
	}
	for _, title := range []string{"甲推出Example K3.2 Pro", "甲推出Example K3.3 Flash", "Example K3.2 Flash实测延迟降低"} {
		if releaseKey("模型发布", title) == key {
			t.Fatalf("unrelated headline matched: %s", title)
		}
	}
	if releaseKey("开发生态", "工具发布 Example K3.2 Flash 集成") != "" {
		t.Fatal("an SDK integration is not a model release")
	}
}

func TestComposeDropsUnsupportedAndDuplicateHeadlines(t *testing.T) {
	items := append(modelCandidates(),
		candidate{"Example K3.2 Flash 发布", "", sampleWechatLink, "公众号索引"},
		candidate{"Example K3.2 Flash", "性能改进", "https://a.example/", "甲"},
		candidate{"Example K3.2 Flash", "性能改进", "https://b.example/", "乙"},
	)
	extra := `{"id":6,"category":"要闻","title":"甲发布Example K3.2 Flash","summary":"新模型在独立评测中获得了 99 分。"},
		{"id":7,"category":"要闻","title":"甲发布Example K3.2 Flash","summary":"该模型面向开发者改进运行性能。"},
		{"id":8,"category":"模型发布","title":"乙报道甲推出Example K3.2 Flash","summary":"新模型面向开发者改进运行性能。"},`
	got, err := compose("2026-07-21", items, strings.Replace(modelOutput, `"items":[`, `"items":[`+extra, 1))
	if err != nil || len(got.Articles) != 6 || got.Articles[0].URL != items[6].URL {
		t.Fatalf("expected only the first supported release: %+v, %v", got, err)
	}
}
