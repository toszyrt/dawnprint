package source

import (
	"strings"
	"testing"
	"time"
)

const sampleWechatLink = "https://mp.weixin.qq.com/s/0123456789ABCDEFGHIJ-_"

func TestWechatLink(t *testing.T) {
	if !wechatLink(sampleWechatLink) {
		t.Fatal("rejected a valid article URL")
	}
	for _, link := range []string{
		sampleWechatLink[:len(sampleWechatLink)-1], sampleWechatLink + "x", sampleWechatLink + "?from=abc",
		sampleWechatLink + "#post", sampleWechatLink + "\n", strings.Replace(sampleWechatLink, "https", "http", 1),
		strings.Replace(sampleWechatLink, ".com/", ".com.example/", 1),
		strings.Replace(sampleWechatLink, ".com/", ".com@elsewhere.example/", 1),
		strings.Replace(sampleWechatLink, "/s/", "/wiki/", 1), strings.Replace(sampleWechatLink, "J", ".", 1),
	} {
		if wechatLink(link) {
			t.Errorf("accepted invalid link %q", link)
		}
	}
}

const sampleWechatRow = `<div class="news-item"><div class="news-content">
<h2><a href="` + sampleWechatLink + `">模型 &amp; 工具</a></h2>
<p>正文不可采集<a href="https://mp.weixin.qq.com/s/0123456789ABCDEFabcdef">正文链接</a>
<span class="news-time text-xs">来源：示例团队</span></p></div></div>`

func TestWechatIndexUsesOnlyYesterdayHeadlines(t *testing.T) {
	now := time.Date(2026, 12, 22, 23, 0, 0, 0, time.UTC) // Beijing, December 23
	source := newsSource{"线索索引", "https://ai-bot.cn/daily-ai-news/"}
	body := `<meta property="article:modified_time" content="2026-12-23T06:40:00+08:00">
<div class="news-list"><div class="news-date">12月23·周三</div>` +
		strings.Replace(sampleWechatRow, "模型", "今日", 1) +
		`<div class="news-list"><div class="news-date">12月22·周二</div>` +
		strings.Replace(sampleWechatRow, sampleWechatLink, "https://example.org/", 1) +
		sampleWechatRow + sampleWechatRow +
		`<div class="news-list"><div class="news-date">12月21·周一</div>` +
		strings.Replace(sampleWechatRow, sampleWechatLink, "https://mp.weixin.qq.com/s/0123456789ABCDEFabcdef", 1)
	got, err := source.wechatArticles([]byte(body), now)
	want := candidate{Title: "模型 & 工具", Summary: "公众号线索，索引标注来源为示例团队，未核验原文。", URL: sampleWechatLink, Source: source.name}
	if err != nil || len(got) != 1 || got[0] != want {
		t.Fatalf("unexpected headlines: %#v, %v", got, err)
	}
}

func TestWechatIndexDates(t *testing.T) {
	source := newsSource{name: "索引"}
	now := time.Date(2026, 12, 31, 16, 10, 0, 0, time.UTC) // Beijing, January 1
	meta := `<meta property="og:updated_time" content="2026-12-31T12:00:00+08:00">`
	row := `<div class="news-date">12月31·周四</div>` + sampleWechatRow
	if got, err := source.wechatArticles([]byte(meta+row), now); err != nil || len(got) != 1 {
		t.Fatalf("missed yesterday at year boundary: %#v, %v", got, err)
	}
	for _, body := range []string{
		row, strings.Replace(meta, "2026", "2020", 1) + row, // Same weekday, different year.
		meta + strings.Replace(row, "周四", "周三", 1),
		meta + `<div class="news-date">12月30·周三</div>` + row,
		meta + strings.Replace(row, "来源：", "标签：", 1),
	} {
		if got, _ := source.wechatArticles([]byte(body), now); len(got) != 0 {
			t.Errorf("unexpected stale or unattributed item: %#v", got)
		}
	}
}
