package source

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toszyrt/dawnprint/internal/brief"
)

func cacheItem(at time.Time, slug, title string) string {
	return fmt.Sprintf(`<item><title>%s</title><link>https://news.example/%s</link>
<description>公开更新说明</description><pubDate>%s</pubDate></item>`, title, slug, at.Format(time.RFC3339))
}

func cacheFeed(items string) *http.Response {
	return newsResponse("<rss><channel>" + items + "</channel></rss>")
}

func TestCollectorWarmRetryAndReplay(t *testing.T) {
	state := t.TempDir()
	cutoff := time.Date(2026, 7, 20, 23, 0, 0, 0, time.UTC) // 07:00 in Shanghai
	var mu sync.Mutex
	calls := map[string]int{}
	client := &http.Client{Transport: newsTransport(func(req *http.Request) (*http.Response, error) {
		host := req.URL.Hostname()
		mu.Lock()
		calls[host]++
		n := calls[host]
		mu.Unlock()
		switch host {
		case "a.example":
			if n == 1 {
				return cacheFeed(cacheItem(cutoff.Add(-24*time.Hour), "a", "A") +
					cacheItem(cutoff.Add(-time.Hour), "b", "B") +
					cacheItem(cutoff.Add(-time.Hour), "c", "C")), nil
			}
			return nil, errors.New("private transport failure")
		case "b.example":
			if n == 1 {
				return &http.Response{StatusCode: 503, Body: http.NoBody}, nil
			}
			d := cacheItem(cutoff.Add(-12*time.Minute), "d", "D")
			if n == 2 {
				return cacheFeed(d + cacheItem(cutoff.Add(-20*time.Minute), "e", "E")), nil
			}
			if n == 3 {
				return cacheFeed(d + cacheItem(cutoff.Add(-3*time.Minute), "f", "F")), nil
			}
			return cacheFeed(cacheItem(cutoff.Add(-time.Minute), "g", "G") +
				cacheItem(cutoff.Add(time.Minute), "later", "Later")), nil
		default:
			return &http.Response{StatusCode: http.StatusTooManyRequests, Body: http.NoBody}, nil
		}
	})}
	c := Collector{Direct: client, sources: []newsSource{
		{"A", "https://a.example"}, {"B", "https://b.example"}, {"C", "https://c.example"},
	}}
	for _, pass := range []struct {
		before int
		retry  bool
		a, b   int
	}{{30, false, 1, 1}, {10, true, 1, 2}, {2, false, 2, 3}} {
		if err := c.Warm(t.Context(), state, cutoff.Add(-time.Duration(pass.before)*time.Minute), pass.retry); err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(calls, map[string]int{"a.example": pass.a, "b.example": pass.b, "c.example": 1}) {
			t.Fatalf("requests %d minutes before cutoff: %v", pass.before, calls)
		}
	}
	first, err := c.Candidates(t.Context(), state, cutoff)
	if err != nil {
		t.Fatal(err)
	}
	later, err := c.Candidates(t.Context(), state, cutoff.Add(15*time.Hour))
	if err != nil || !slices.Equal(first, later) || !maps.Equal(calls, map[string]int{"a.example": 3, "b.example": 4, "c.example": 1}) {
		t.Fatalf("unexpected replay: calls=%v err=%v", calls, err)
	}
	var titles []string
	for _, item := range first {
		titles = append(titles, item.Title)
	}
	slices.Sort(titles)
	if strings.Join(titles, ",") != "A,B,C,D,E,F,G" {
		t.Fatalf("merged titles: %v", titles)
	}
	dir := filepath.Join(state, ".candidates")
	path := filepath.Join(dir, "collection.json")
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("private cache: %v %v", info, err)
	}
	rows, err := readSourceStats(filepath.Join(dir, "2026-07-21.sources.json"))
	if err != nil || rows["A"].Candidates != 3 || rows["B"].Candidates != 4 || rows["C"].Failures["rate_limited"] != 1 {
		t.Fatalf("unexpected daily counts: %v, %v", rows, err)
	}
}

func TestCollectorRecoversInsufficientCache(t *testing.T) {
	state := t.TempDir()
	cutoff := time.Date(2026, 7, 21, 7, 0, 0, 0, shanghai)
	var a, b int
	c := Collector{sources: []newsSource{{"A", "https://a.example"}, {"B", "https://b.example"}}}
	c.Direct = &http.Client{Transport: newsTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Hostname() == "a.example" {
			a++
			return cacheFeed(cacheItem(cutoff, "a", "A") + cacheItem(cutoff, "b", "B") + cacheItem(cutoff, "c", "C")), nil
		}
		b++
		if b == 1 {
			return nil, errors.New("temporary failure")
		}
		return cacheFeed(cacheItem(cutoff, "d", "D") + cacheItem(cutoff, "e", "E")), nil
	})}
	if _, err := c.Candidates(t.Context(), state, cutoff); err == nil {
		t.Fatal("accepted only three items")
	}
	got, err := c.Candidates(t.Context(), state, cutoff.Add(time.Minute))
	if err != nil || len(got) != 5 || a != 1 || b != 2 {
		t.Fatalf("retry should request only failed feeds, A=%d B=%d err=%v", a, b, err)
	}
}

func TestCollectorYesterdayRequiresHistory(t *testing.T) {
	cutoff := time.Date(2026, 7, 21, 7, 0, 0, 0, shanghai)
	for _, mode := range []string{"available", "partial", "empty", "unavailable"} {
		t.Run(mode, func(t *testing.T) {
			state := t.TempDir()
			c := Collector{sources: []newsSource{{"A", "https://a.example"}, {"B", "https://b.example"}}}
			c.Direct = &http.Client{Transport: newsTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Hostname() == "a.example" {
					return cacheFeed(cacheItem(cutoff.Add(-25*time.Hour), "old", "昨天发布新模型")), nil
				}
				return cacheFeed(cacheItem(cutoff.Add(-25*time.Hour), "guide", "入门指南")), nil
			})}
			if err := c.Warm(t.Context(), state, cutoff.Add(-24*time.Hour), false); err != nil {
				t.Fatal(err)
			}
			c.History = func(context.Context, time.Time) (History, error) {
				h := NewHistory()
				if mode == "available" || mode == "partial" {
					h.Add("曾经发布", "https://news.example/published")
				}
				if mode == "partial" || mode == "unavailable" {
					return h, errors.New("missing page")
				}
				return h, nil
			}
			c.Direct = &http.Client{Transport: newsTransport(func(r *http.Request) (*http.Response, error) {
				var items string
				for i := range 3 {
					id := fmt.Sprintf("%s-%d", r.URL.Hostname(), i)
					items += cacheItem(cutoff.Add(-time.Hour), id, id)
				}
				return cacheFeed(items + cacheItem(cutoff.Add(-time.Hour), "published", "同一链接换标题") +
					cacheItem(cutoff.Add(time.Second), "future", "七点之后")), nil
			})}
			// Missing today's warm-up must trigger collection, pinned to 07:00.
			got, err := c.Candidates(t.Context(), state, cutoff.Add(12*time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			has := func(title string) bool {
				return slices.ContainsFunc(got, func(c Candidate) bool { return c.Title == title })
			}
			if has("昨天发布新模型") != (mode == "available") || has("入门指南") || has("七点之后") ||
				has("同一链接换标题") != (mode == "unavailable" || mode == "empty") {
				t.Fatalf("unexpected cached selection: %+v", got)
			}
		})
	}
}

func TestRecordLocalPrivateSevenDayHistory(t *testing.T) {
	state := t.TempDir()
	day := time.Date(2025, 1, 1, 7, 0, 0, 0, shanghai)
	issue := brief.Edition{
		Date: today(day),
		Articles: []brief.Article{
			{Title: "模型正式发布", Category: "要闻", Summary: "新版支持本地批量处理中文文档。", Publisher: "来源0", URL: "https://original.example/2"},
			{Title: "研究取得进展", Category: "要闻", Summary: "团队用公开数据集测试了新方法。", Publisher: "来源1", URL: "https://original.example/5"},
			{Title: "开发工具上线", Category: "开发生态", Summary: "开发者可在编辑器里直接运行测试。", Publisher: "来源1", URL: "https://original.example/3"},
			{Title: "新产品开放使用", Category: "产品应用", Summary: "用户可以上传录音导出会议记录。", Publisher: "来源1", URL: "https://original.example/1"},
			{Title: "行业标准新增评测要求", Category: "行业动态", Summary: "新条款要求公开测试集版本和环境。", Publisher: "来源0", URL: "https://original.example/4"},
		},
	}
	for range 2 {
		if err := RecordLocal(state, issue); err != nil {
			t.Fatal(err)
		}
	}
	for _, days := range []int{0, 1, 7, 8} {
		h, err := localHistory(state)(t.Context(), day.AddDate(0, 0, days))
		if err != nil || h.Contains(Candidate{URL: issue.Articles[0].URL + "?utm_source=rss"}) != (days > 0 && days <= 7) {
			t.Fatalf("history after %d days: %v", days, err)
		}
	}
	dir := filepath.Join(state, ".candidates")
	for _, suffix := range []string{"published", "sources"} {
		path := filepath.Join(dir, issue.Date+"."+suffix+".json")
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("private %s: %v %v", suffix, info, err)
		}
		data, err := os.ReadFile(path)
		if err != nil || strings.Contains(string(data), issue.Articles[0].Summary) {
			t.Fatal("stored article body")
		}
	}
	rows, err := readSourceStats(filepath.Join(dir, issue.Date+".sources.json"))
	if err != nil || rows["来源0"].Selected+rows["来源1"].Selected != 5 {
		t.Fatal("same-day replay double-counted selections")
	}
}
