package source

import (
	"regexp"
	"strings"
)

var (
	practicalGuide = regexp.MustCompile(`(?i)教程|入门指南|上手指南|最佳实践|客户案例|客户实践|客户故事|应用案例|实战指南|手把手|如何使用|如何用|如何搭建|如何部署|` +
		`\b(tutorial|walkthrough|step.by.step|getting started|how to|best practices|case study|customer stor(y|ies)|implementation guide)\b|` +
		`^how .{1,65}\b(uses?|used|built|deployed|saved|reduced|scaled|cut|boosted|improved)\b`)
	possibleEvent = regexp.MustCompile(`(?i)或将|拟推出|拟发布|计划发布|即将|传闻|据传|有望|疑似|辟谣|\b(may|might|rumou?rs?|reportedly|plans? to|expected to)\b`)
	industryEvent = regexp.MustCompile(`(?i)完成.{0,12}融资|获得.{0,12}融资|收购|并购|战略合作|提交上市申请|达成和解|监管新规|重大安全事件|` +
		`\b(acquires?|acquired|merger|strategic partnership|files? for (an )?ipo|raises? (usd |over )?[$€£]?[0-9][0-9.,]*(m|b|bn)?|settles? .{0,25}lawsuit)\b`)
	researchHeadline = regexp.MustCompile(`(?i)实测|评测|测评|独立评估|对比|研究发现|研究报告|技术报告|白皮书|论文|\b(benchmark(s|ing)?|evaluation|assessment|study|technical report|review)\b`)
	releaseVersion   = regexp.MustCompile(`(?i)^(release |patch release )?([a-z0-9_./-]+(==|@|-| ))?v?[0-9]+\.[0-9]+(\.[0-9]+)?([-+][a-z0-9._-]+)?$`)
	routineUpdate    = regexp.MustCompile(`(?i)修复|补丁|例行更新|维护版本|依赖更新|\b(bug ?fix(es)?|patch release|maintenance release|fix(es|ed)?|dependency updates?|bump(s|ed)?)\b`)
	majorChange      = regexp.MustCompile(`(?i)开源.{0,12}(权重|训练代码|推理框架|新模型|数据集)|开源\s+[a-z0-9]|开放权重|重大升级|全面开放|不兼容变更|停止服务|停止支持|正式下线|价格下调|降价|` +
		`\b(open[- ]sources|open[- ]sourced|open[- ]sourcing|breaking changes?|major (upgrade|release)|generally available|price cuts?|cuts? prices?|end of support)\b`)
	productEvent = regexp.MustCompile(`(?i)发布|推出|上线|首发|新增|正式开放|开放(公测|下载|申请)|现已支持|首次支持|价格调整|配额翻倍|开源了|` +
		`\b(launch(es|ed)?|unveils?|introducing|releases?|released|rolls? out|roll(?:ing|ed) out|now (available|supports?)|adds? support for|available to all)\b`)
	releaseFeature = regexp.MustCompile(`(?i)新增|新功能|支持了|首次支持|引入|\b(feat|features?|introduces?|introducing|now supports?|support for|adds?|added|enables?)\b`)
	sdkName        = regexp.MustCompile(`(?i)\bsdk\b|软件开发包`)
)

// newsPriority orders candidates, without deciding if the evidence is enough
// to publish them. Context in a tutorial or review can mention many releases.
func newsPriority(c candidate) int {
	title := strings.TrimSpace(c.Title)
	switch {
	case title == "" || practicalGuide.MatchString(title):
		return 0
	case possibleEvent.MatchString(title):
		return 1
	case industryEvent.MatchString(title):
		return 2
	case researchHeadline.MatchString(title):
		return 1
	}

	// A release tag alone says nothing about significance. Use the notes to
	// distinguish compatibility breaks and new capabilities from maintenance.
	githubRelease := strings.HasPrefix(c.URL, "https://github.com/") && strings.Contains(c.URL, "/releases/tag/")
	if githubRelease || releaseVersion.MatchString(title) || sdkName.MatchString(c.Source+" "+title) {
		notes := title + " " + c.Summary
		switch {
		case majorChange.MatchString(notes):
			return 2
		case releaseFeature.MatchString(notes) && !routineUpdate.MatchString(notes):
			return 1
		default:
			return 0
		}
	}

	switch {
	case routineUpdate.MatchString(title):
		return 0
	case majorChange.MatchString(title) || productEvent.MatchString(title):
		return 2
	default:
		return 1
	}
}
