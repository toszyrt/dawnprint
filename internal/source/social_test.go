package source

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestRadarIndex(t *testing.T) {
	const stamp = "2026-07-21T01:00:00Z"
	const first = "https://x.com/ClaudeDevs/status/2000000000000000010"
	const second = "https://x.com/example/status/2000000000000000020"
	entry := func(date, title, url string) string {
		return fmt.Sprintf(`<li class="radar-entry flex"><time datetime="%s">today</time>
			<h2 class="radar-entry-title">%s</h2><p>不要复制正文</p>
			<a href="https://x.com/else/status/2000000000000000000">引用</a>
			<a href="%s"><span>查看 X 原帖</span></a></li>`, date, title, url)
	}
	body := entry(stamp, "新团队开源语音模型", second) +
		entry(stamp, "工具发布", first) +
		entry(stamp, "重复发布", strings.Replace(first, "ClaudeDevs", "renamed", 1)) +
		entry(stamp, "发布", first+"?token=NO") +
		entry(stamp, "发布", "https://x.com.example.org/user/status/2000000000000000001") +
		entry(stamp, "发布", "https://x.com/user/status/2000000000000000002/../img") +
		entry("2026-07-20T01:59:59Z", "过期发布", first+"7") +
		entry("2026-07-21T02:00:01Z", "未来发布", first+"8") +
		entry(stamp, "心情随笔", second+"9")
	source := newsSource{"Radar", radarIndex}
	got, err := source.radarArticles([]byte(body), newsNow)
	if err != nil || len(got) != 2 || got[0].URL != first || got[1].URL != second ||
		got[0].Title != "工具发布" || !strings.Contains(got[0].Summary, "ClaudeDevs") ||
		strings.Contains(got[0].Summary, "正文") {
		t.Fatalf("unexpected index: %#v, %v", got, err)
	}
	if _, err := source.radarArticles([]byte("<html>missing index</html>"), newsNow); err == nil {
		t.Fatal("index format changes must not go unnoticed")
	}
}

func TestWechatRSSIsOnlyALinkIndex(t *testing.T) {
	const link = "https://mp.weixin.qq.com/s/12345678901234567890ab"
	post := func(url string) string { return `<a href="` + url + `">示例团队</a>` }
	entry := func(title, anchors, date string) string {
		return fmt.Sprintf(`<item><title>%s</title><pubDate>%s</pubDate>
			<link>https://yunyingai.net/news/#item</link><description>勿复制</description>
			<content:encoded><![CDATA[<p>正文</p>%s<a href="https://yunyingai.net/news/#item">索引</a>]]></content:encoded></item>`, title, date, anchors)
	}
	const stamp = "Tue, 21 Jul 2026 01:00:00 GMT"
	body := `<rss xmlns:content="http://purl.org/rss/1.0/modules/content/"><channel>` +
		entry("千问办公推出新功能", post(link), stamp) +
		entry("AI 新闻", post(link)+post(sampleWechatLink), stamp) +
		entry("MiniMax 更新", post(link+"?token=1"), stamp) +
		entry("手机促销", post(sampleWechatLink), stamp) +
		entry("模型更新", post(sampleWechatLink), "Mon, 20 Jul 2026 01:00:00 GMT") +
		`</channel></rss>`
	source := newsSource{"公众号索引", wechatRSS}
	client := &http.Client{Transport: newsTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != wechatRSS {
			t.Fatalf("unexpected request to %s", r.URL)
		}
		return newsResponse(body), nil
	})}
	got, err := source.fetch(t.Context(), newsNow, client)
	if err != nil || len(got) != 1 || got[0].Title != "千问办公推出新功能" || got[0].URL != link ||
		!strings.Contains(got[0].Summary, "示例团队") || strings.Contains(got[0].Summary, "正文") || strings.Contains(got[0].Summary, "勿复制") {
		t.Fatalf("unexpected link selection: %#v, %v", got, err)
	}
}
