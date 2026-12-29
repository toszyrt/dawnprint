package brief

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestGenerateDeepTwoStageWithMultiSourceAndFullText(t *testing.T) {
	items := []Candidate{
		{Title: "Alpha 2.5 Released", Summary: "New flagship model.", Source: "Alpha Lab", URL: "https://alpha.example/25"},
		{Title: "Alpha 2.5 Pricing Analysis", Summary: "Independent breakdown.", Source: "TechReview", URL: "https://techreview.example/alpha25"},
		{Title: "Beta IDE 3.0 Launches", Summary: "Adds multi-file agent mode.", Source: "Beta Dev", URL: "https://beta.example/ide3"},
		{Title: "Gamma Open-Sources Weights", Summary: "Apache 2.0 release for 8B model.", Source: "Gamma AI", URL: "https://gamma.example/8b"},
		{Title: "Delta Cloud Cuts GPU Prices", Summary: "H200 clusters now cheaper.", Source: "Delta Cloud", URL: "https://delta.example/h200"},
		{Title: "Epsilon Benchmark Study", Summary: "Evaluates long-context recall.", Source: "Epsilon Research", URL: "https://epsilon.example/study"},
	}

	triageJSON := `{"events":[
		{"ids":[1,2],"category":"要闻","topic":"Alpha 2.5 发布与定价"},
		{"ids":[3],"category":"开发生态","topic":"Beta IDE 3.0"},
		{"ids":[4],"category":"模型发布","topic":"Gamma 开源 8B 权重"},
		{"ids":[5],"category":"行业动态","topic":"Delta 降价"},
		{"ids":[6],"category":"技术与洞察","topic":"Epsilon 长上下文研究"}
	]}`
	deepJSON := `{"overview":[
		"Alpha 2.5 发布，定价低至每百万 0.40 美元",
		"Beta IDE 3.0 上线多文件 Agent 模式",
		"Gamma 以 Apache 2.0 开源 8B 权重",
		"Delta Cloud 下调 H200 算力集群定价",
		"Epsilon 发布长上下文召回率评测研究"
	],"items":[
		{
			"ids":[1,2],
			"category":"要闻",
			"title":"Alpha 正式发布 2.5 旗舰模型并公布分级定价",
			"summary":"新模型支持 256K 上下文，输入价格降至每百万 0.40 美元。",
			"body":"Alpha Lab 发布 2.5 旗舰版本，结合官方公告与 TechReview 拆解，输入定价每百万 0.40 美元，输出每百万 1.20 美元，面向所有 API 用户开放。",
			"key_points":["支持 256K 上下文窗口","输入 0.40 美元、输出 1.20 美元"],
			"table":{"headers":["计费项","价格"],"rows":[["输入","0.40 美元/百万"],["输出","1.20 美元/百万"]]},
			"commentary":"定价下探使长上下文工作流成本显著下降，对代码库级 Agent 尤为利好。"
		},
		{
			"ids":[3],
			"category":"开发生态",
			"title":"Beta IDE 3.0 上线多文件 Agent 协同编辑模式",
			"summary":"开发者可一次规划跨文件重构任务并逐步审查差异。"
		},
		{
			"ids":[4],
			"category":"模型发布",
			"title":"Gamma 以 Apache 2.0 协议开源 8B 模型权重",
			"summary":"8B 尺寸模型权重完整开放商用，适合端侧和中小规模私有部署。"
		},
		{
			"ids":[5],
			"category":"行业动态",
			"title":"Delta Cloud 宣布下调 H200 算力集群租用价格",
			"summary":"面向训练和推理用户的 H200 实例已同步启用新价目表。"
		},
		{
			"ids":[6],
			"category":"技术与洞察",
			"title":"Epsilon 发布长上下文召回率系统评测报告",
			"summary":"研究对比了不同位置信息在长文档问答中的召回衰减规律。"
		}
	]}`

	calls := 0
	tr := newsTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		body, _ := io.ReadAll(req.Body)
		if strings.Contains(string(body), "alpha.example") {
			t.Fatal("article URLs must never be sent to the model")
		}
		if calls == 1 {
			return newsResponse(fmt.Sprintf(`{"choices":[{"finish_reason":"stop","message":{"content":%q}}]}`, triageJSON)), nil
		}
		if !strings.Contains(string(body), "0.40") {
			t.Fatal("expected fetched article excerpt in stage 2 prompt")
		}
		return newsResponse(fmt.Sprintf(`{"choices":[{"finish_reason":"stop","message":{"content":%q}}]}`, deepJSON)), nil
	})

	fetcher := func(_ context.Context, rawURL string) (string, error) {
		if rawURL == "https://alpha.example/25" {
			return "Alpha 2.5 supports 256K context. Pricing: $0.40 input, $1.20 output per million tokens.", nil
		}
		return "", fmt.Errorf("skipped")
	}

	cfg := ModelConfig{
		Endpoint:     "https://llm.example/v1/chat/completions",
		Model:        "test-deep",
		Mode:         "deep",
		Limit:        10,
		Title:        "晨印 AI 早报",
		Tagline:      "开源深度早报",
		FetchArticle: fetcher,
	}
	ed, err := Generate(t.Context(), cfg, "2026-12-29", items, tr)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(ed.Articles) != 5 || len(ed.Overview) != 5 {
		t.Fatalf("unexpected deep edition: calls=%d articles=%d overview=%d", calls, len(ed.Articles), len(ed.Overview))
	}
	lead := ed.Articles[0]
	if lead.Publisher != "Alpha Lab" || lead.URL != "https://alpha.example/25" ||
		len(lead.Sources) != 1 || lead.Sources[0].Publisher != "TechReview" ||
		lead.Table == nil || len(lead.KeyPoints) != 2 || lead.Commentary == "" {
		raw, _ := json.MarshalIndent(lead, "", "  ")
		t.Fatalf("unexpected lead article:\n%s", raw)
	}
	if err := ed.Validate(); err != nil {
		t.Fatalf("deep edition failed validation: %v", err)
	}
}

func TestComposeDeepDropsUnsupportedTableWithoutDroppingArticle(t *testing.T) {
	items := modelCandidates()
	reply := `{"items":[
		{"ids":[1],"category":"要闻","title":"新产品正式上线","summary":"产品面向开发者开放测试并同步文档。","table":{"headers":["版本","价格"],"rows":[["专业版","99.99 美元"]]}},
		{"ids":[2],"category":"要闻","title":"模型正式发布","summary":"新版支持本地批量处理中文文档。"},
		{"ids":[3],"category":"开发生态","title":"开发工具上线","summary":"开发者可在编辑器里直接运行测试。"},
		{"ids":[4],"category":"行业动态","title":"行业标准新增评测要求","summary":"新条款要求公开测试集版本与环境。"},
		{"ids":[5],"category":"技术与洞察","title":"研究取得新进展","summary":"团队用公开数据集验证了新方法。"}
	]}`
	ed, err := ComposeDeep("2026-12-29", items, nil, reply, 10, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ed.Articles[0].Table != nil {
		t.Fatal("hallucinated decimal table should have been stripped")
	}
}

func TestJSONFenceAndCustomCategories(t *testing.T) {
	items := modelCandidates()
	customCats := []string{"今日头条", "开源模型", "工程工具"}
	fenced := "```json\n" + `{
		"items": [
			{"id":1,"category":"今日头条","title":"新产品正式上线","summary":"产品面向开发者开放测试并同步文档。"},
			{"id":2,"category":"开源模型","title":"模型正式发布","summary":"新版支持本地批量处理中文文档。"},
			{"id":3,"category":"工程工具","title":"开发工具上线","summary":"开发者可在编辑器里直接运行测试。"},
			{"id":4,"category":"工程工具","title":"行业标准新增评测要求","summary":"新条款要求公开测试集版本与环境。"},
			{"id":5,"category":"开源模型","title":"研究取得新进展","summary":"团队用公开数据集验证了新方法。"}
		]
	}` + "\n```"
	ed, err := ComposeWithCategories("2026-12-29", items, fenced, 10, customCats)
	if err != nil {
		t.Fatalf("fenced JSON with custom categories failed: %v", err)
	}
	if len(ed.Categories) != 3 || ed.Articles[0].Category != "今日头条" {
		t.Fatalf("expected custom categories preserved: %+v", ed)
	}
	// Downstream Validate() must succeed automatically using embedded Categories.
	if err := ed.Validate(); err != nil {
		t.Fatalf("downstream Validate() failed for custom categories: %v", err)
	}
}
