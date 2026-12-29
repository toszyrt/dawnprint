package source

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestMiniMaxCards(t *testing.T) {
	source := newsSource{"MiniMax", "https://www.minimax.cn/blog"}
	// 07:00 Shanghai, still the previous day in UTC.
	now := time.Date(2026, 7, 20, 23, 0, 0, 0, time.UTC)
	const item = `<a href="/blog/model-a"><article><div><h2>Model <b>A</b></h2>
<p>Speed &amp; quality</p><footer><time dateTime="2026-07-19T23:00:00.000Z">July 20</time>
<span>Read more</span></footer></div></article></a>`
	body := item + item + `<a href="/blog/model-b"><article><h2>Model B</h2>
<time datetime="2026-07-20"></time><span>Read more</span></article></a>`
	for i, stamp := range []string{"2026-07-19", "2026-07-21", "2026-07-21T07:00:01+08:00", "2026-07-20T06:59:59+08:00", "invalid"} {
		body += fmt.Sprintf(`<a href="/blog/post-%d"><article><h2>Skip</h2><time datetime="%s"></time></article></a>`, i, stamp)
	}
	got, err := source.minimaxArticles([]byte(body), now)
	want := []candidate{
		{Title: "Model A", Summary: "Speed & quality", URL: "https://www.minimax.cn/blog/model-a", Source: "MiniMax"},
		{Title: "Model B", Summary: "", URL: "https://www.minimax.cn/blog/model-b", Source: "MiniMax"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("cards = %+v, err = %v", got, err)
	}
	got, err = source.minimaxArticles([]byte(item), now.Add(time.Second))
	if err != nil || len(got) != 0 {
		t.Fatalf("stale page = %+v, err = %v", got, err)
	}
}

func TestMiniMaxRejectsNonCardsAndUnsafeLinks(t *testing.T) {
	source := newsSource{"MiniMax", "https://www.minimax.cn/blog"}
	var body strings.Builder
	body.WriteString(`<a href="/blog/nav"><h2>Navigation</h2><time datetime="2026-07-20"></time></a>`)
	for _, path := range []string{"https://other.example/blog/link", "//other.example/blog/link", "/blog/x/../a", "/blog/%2f", "/blog/x?next=y", "/blog/x#hash", "/blog/"} {
		fmt.Fprintf(&body, `<a href="%s"><article><h2>Invalid</h2><time datetime="2026-07-20"></time></article></a>`, path)
	}
	if got, err := source.minimaxArticles([]byte(body.String()), newsNow); err == nil || len(got) != 0 {
		t.Fatalf("invalid page = %+v, err = %v", got, err)
	}
}
