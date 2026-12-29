package source

import "testing"

func TestNewsPriority(t *testing.T) {
	for _, tc := range []struct {
		title string
		want  int
	}{
		{"研究团队发布新模型，开放权重", 2},
		{"团队开源训练代码与数据集", 2},
		{"推理 API 价格下调一半", 2},
		{"面向企业的编程助手正式上线", 2},
		{"New speech model now available to all developers", 2},
		{"AI startup raises $150M for inference chips", 2},
		{"两家芯片厂商达成战略合作", 2},
		{"新模型即将发布", 1},
		{"独立评测刚发布的开源模型", 1},
		{"An independent safety assessment of a new release", 1},
		{"Exploring a new debugging tool", 1},
		{"如何用新发布的模型搭建客服系统", 0},
		{"客户案例：企业上线文档助手", 0},
		{"How a bank reduced inference costs with AI", 0},
		{"Getting started with open-source models", 0},
		{"SDK 常规修复更新", 0},
	} {
		if got := newsPriority(candidate{Title: tc.title}); got != tc.want {
			t.Errorf("newsPriority(%q) = %d, want %d", tc.title, got, tc.want)
		}
	}
}

func TestNewsPriorityReleaseNotes(t *testing.T) {
	c := candidate{Title: "v2.0.0", URL: "https://github.com/example/library/releases/tag/v2.0.0"}
	for _, tc := range []struct {
		notes string
		want  int
	}{
		{"Release v2.0.0", 0},
		{"Bug fixes and dependency updates", 0},
		{"Added offline inference support", 1},
		{"新增多模态输入", 1},
		{"Breaking changes: the legacy inference endpoint was removed", 2},
	} {
		c.Summary = tc.notes
		if got := newsPriority(c); got != tc.want {
			t.Errorf("newsPriority(%q) = %d, want %d", tc.notes, got, tc.want)
		}
	}
}
