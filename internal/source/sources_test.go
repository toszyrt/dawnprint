package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

var newsNow = time.Date(2026, 7, 21, 2, 0, 0, 0, time.UTC)

func TestParseNewsRSS(t *testing.T) {
	body := `<rss><channel>
<item><title>首日</title><link>https://news.example/day</link><pubDate>Mon, 20 Jul 2026 02:00:00 GMT</pubDate></item>
<item><title><![CDATA[<strong>模型</strong> &amp; 生态]]></title>
<link>https://NEWS.example/new?utm_source=rss&amp;id=5#part</link>
<pubDate>Tue, 21 Jul 2026 09:00:00 +0800</pubDate>
<description><![CDATA[<p>一段&nbsp; 摘要</p><script>bad()</script><style>body{}</style><img src="https://example.com/image">更多]]></description></item>
<item><title>过期</title><link>https://example.com/a</link><pubDate>Mon, 20 Jul 2026 01:59:59 GMT</pubDate></item>
<item><title>未来</title><link>https://example.com/b</link><pubDate>Tue, 21 Jul 2026 02:00:01 GMT</pubDate></item>
<item><title>无时间</title><link>https://example.com/c</link></item>
<item><title>明文</title><link>http://example.com/d</link><pubDate>Tue, 21 Jul 2026 01:30:00 GMT</pubDate></item>
<item><title>含凭据</title><link>https://user@example.com/e</link><pubDate>Tue, 21 Jul 2026 01:30:00 GMT</pubDate></item>
<item><title>分隔符</title><link>https://example.com/f)@all</link><pubDate>Tue, 21 Jul 2026 01:30:00 GMT</pubDate></item>
<item><title>旧文修订</title><link>https://arxiv.org/abs/1234</link>
<arxiv:announce_type xmlns:arxiv="http://arxiv.org/schemas/atom">replace-cross</arxiv:announce_type>
<pubDate>Tue, 21 Jul 2026 01:30:00 GMT</pubDate></item>
</channel></rss>`
	items, err := newsSources[0].parse([]byte(body), newsNow)
	if err != nil {
		t.Fatal(err)
	}
	want := candidate{Title: "模型 & 生态", Summary: "一段 摘要 更多", URL: "https://news.example/new?id=5", Source: newsSources[0].name}
	if len(items) != 2 || items[0] != want || items[1].Title != "首日" {
		t.Fatalf("unexpected RSS candidates: %#v", items)
	}
}

func TestParseNewsAtom(t *testing.T) {
	body := `<feed xmlns="http://www.w3.org/2005/Atom">
<entry><title>旧文</title><published>2026-07-15T12:00:00Z</published><updated>2026-07-21T01:00:00Z</updated>
<link href="https://news.example/old"/></entry>
<entry><title>` + strings.Repeat("中文", 100) + `</title><updated>2026-07-21T09:25:00+08:00</updated>
<link rel="self" href="https://news.example/atom"/><link rel="alternate" href="https://news.example/article"/>
<summary>` + strings.Repeat("📰", 400) + `</summary></entry></feed>`
	items, err := newsSources[0].parse([]byte(body), newsNow)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].URL != "https://news.example/article" ||
		utf8.RuneCountInString(items[0].Title) != 160 || utf8.RuneCountInString(items[0].Summary) != 360 ||
		!utf8.ValidString(items[0].Summary) {
		t.Fatalf("unexpected Atom candidates: %#v", items)
	}
}

type newsTransport func(*http.Request) (*http.Response, error)

func (fn newsTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func newsResponse(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}
}

func TestCollectCandidatesRetry(t *testing.T) {
	feed := func(id string) *http.Response {
		return newsResponse(fmt.Sprintf(`<rss><channel><item><title>%s</title><link>https://example.org/%s</link>
<pubDate>Tue, 21 Jul 2026 01:00:00 GMT</pubDate></item></channel></rss>`, id, id))
	}
	var attempted sync.Map
	direct := &http.Client{Transport: newsTransport(func(req *http.Request) (*http.Response, error) {
		address := req.URL.String()
		attempted.Store(address, true)
		switch address {
		case wechatRSS:
			return &http.Response{StatusCode: http.StatusTooManyRequests, Body: http.NoBody}, nil
		case radarIndex, miniMaxBlog, wechatIndex:
			return nil, errors.New("index unavailable")
		case kimiIndex:
			return newsResponse(`{"href":"/en/blog/past","date":"2025-10-10"}`), nil
		case anthropicIndex:
			return newsResponse(`{"href":"/research/past","title":"Test","span":3,"date":"Oct 10, 2025"}`), nil
		case metrIndex:
			return newsResponse(`<a href="/blog/2025-10-10-test/">test</a>`), nil
		case newsSources[0].feed:
			return feed("a"), nil
		case newsSources[1].feed:
			return nil, errors.New("unreachable")
		case newsSources[2].feed:
			return newsResponse("<html>not a feed</html>"), nil
		case newsSources[3].feed:
			resp := newsResponse("")
			resp.StatusCode = http.StatusFound
			resp.Header = http.Header{"Location": []string{"https://untrusted.example/"}}
			return resp, nil
		case newsSources[4].feed:
			return newsResponse(strings.Repeat(" ", maxFeedBytes+1)), nil
		default:
			if strings.Contains(address, "untrusted") || strings.Contains(address, "example.org") {
				t.Errorf("followed an untrusted URL %s", address)
			}
			return newsResponse("<rss><channel/></rss>"), nil
		}
	})}
	proxy := &http.Client{Transport: newsTransport(func(req *http.Request) (*http.Response, error) {
		address := req.URL.String()
		if _, ok := attempted.Load(address); !ok {
			t.Errorf("proxy called before direct attempt: %s", address)
		}
		if address == radarIndex || address == miniMaxBlog || address == wechatIndex {
			return nil, errors.New("index unavailable")
		}
		for i := 1; i <= 4; i++ {
			if address == newsSources[i].feed {
				return feed(fmt.Sprint(i)), nil
			}
		}
		t.Errorf("unexpected proxy retry: %s", address)
		return nil, errors.New("unexpected proxy request")
	})}
	got, err := CollectCandidates(t.Context(), newsNow, direct, proxy)
	if err != nil || len(got) != 5 || got[0].Title != "a" || got[4].Title != "4" {
		t.Fatalf("CollectCandidates() = %#v, %v", got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := CollectCandidates(ctx, newsNow, direct, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled collection: %v", err)
	}
}

func TestBalanceCandidates(t *testing.T) {
	batches := make([][]candidate, 21)
	for i := range batches {
		for j := range 20 {
			id := fmt.Sprintf("%d-%d", i, j)
			batches[i] = append(batches[i], candidate{Title: "Item " + id, URL: "https://example.org/" + id, Source: fmt.Sprint(i)})
		}
	}
	got, err := balanceCandidates(batches)
	if err != nil || len(got) != 160 {
		t.Fatalf("balanced count = %d, %v", len(got), err)
	}
	for i, item := range got {
		if item.Source != fmt.Sprint(i%len(batches)) {
			t.Fatalf("unbalanced source at %d: %s", i, item.Source)
		}
	}
	for _, small := range [][][]candidate{
		{got[:2], got[2:4]},
		{batches[0]},
		{got[:4], {{Source: "other", Title: "ITEM 0-0", URL: "https://example.org/other"}, {Source: "other", Title: "other", URL: got[1].URL}}},
	} {
		if got, err := balanceCandidates(small); err == nil || got != nil {
			t.Fatalf("accepted too few unique articles or sources: %#v", got)
		}
	}
}

func TestBalancedFeedsRetainRicherSourceWithinQuota(t *testing.T) {
	batches := [][]candidate{
		{{Title: "RELEASE", Summary: "short", URL: "https://first.example/1", Source: "First"}, {Title: "Independent", Summary: "text", URL: "https://first.example/2", Source: "First"}},
		{{Title: "release", Summary: "longer description", URL: "https://other.example/1", Source: "Second"}},
	}
	for i := range 9 {
		batches[1] = append(batches[1], candidate{Title: fmt.Sprint(i), Source: "Second", URL: fmt.Sprintf("https://other.example/article/%d", i)})
	}
	got, err := balanceCandidates(batches)
	if err != nil || len(got) != perFeedCandidates+1 || got[0].Source != "Second" || got[0].URL != "https://other.example/1" {
		t.Fatal(got, err)
	}
}

func TestParseSingleDigitDatesAndRDF(t *testing.T) {
	now := time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC)
	rss := `<rss><channel>
<item><title>Single Digit RFC822</title><link>https://news.example/one</link><pubDate>Mon, 5 Jan 2026 08:30:00 +0000</pubDate></item>
<item><title>Fractional RFC3339</title><link>https://news.example/two</link><pubDate>2026-01-05T07:15:00.456Z</pubDate></item>
<item><title>GMT Single Digit</title><link>https://news.example/three</link><pubDate>Mon, 5 Jan 2026 06:00:00 GMT</pubDate></item>
</channel></rss>`
	got, err := newsSources[0].parse([]byte(rss), now)
	if err != nil || len(got) != 3 {
		t.Fatalf("expected 3 items with varied date formats, got %d (%v)", len(got), err)
	}

	rdf := `<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns:dc="http://purl.org/dc/elements/1.1/">
<item><title>RDF 1.0 Entry</title><link>https://news.example/rdf</link><description>Structured summary</description><dc:date>2026-01-05T08:00:00Z</dc:date></item>
</rdf:RDF>`
	gotRDF, err := newsSources[0].parse([]byte(rdf), now)
	if err != nil || len(gotRDF) != 1 || gotRDF[0].Title != "RDF 1.0 Entry" {
		t.Fatalf("expected 1 RDF item, got %+v (%v)", gotRDF, err)
	}
}
