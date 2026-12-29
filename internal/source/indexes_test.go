package source

import (
	"net/http"
	"strings"
	"testing"
)

func TestDatedIndexesConstrainFetch(t *testing.T) {
	const meta = `<head><meta name="description" content="Detailed description &amp; facts"><meta property="og:title" content="New version"></head>`
	for _, tc := range []struct {
		source        newsSource
		body, article string
	}{
		{officialIndexes[0], `{"href":"/en/blog/past","date":"2026-07-19"}
        {\"href\":\"/en/blog/model-f\",\"date\":\"2026-07-20\"}
        {"href":"/en/blog/model-f","date":"2026-07-20"}
        {"href":"/en/blog/../../redirect","date":"2026-07-20"}
        {"href":"https://example.org/en/blog/wrong","date":"2026-07-20"}`, "https://www.kimi.com/en/blog/model-f"},
		{officialIndexes[1], `{"href":"/research/privacy","title":"Study","span":3,"date":"Jul 20, 2026"}
        {"href":"/research/x?to=other","title":"Wrong","span":3,"date":"Jul 20, 2026"}`, "https://www.anthropic.com/research/privacy"},
	} {
		requests := 0
		client := &http.Client{Transport: newsTransport(func(req *http.Request) (*http.Response, error) {
			requests++
			if req.URL.String() != tc.article {
				t.Fatalf("unexpected fetch %s", req.URL)
			}
			return newsResponse(meta), nil
		})}
		got, err := tc.source.indexArticles(t.Context(), newsNow, []byte(tc.body), client)
		if err != nil || len(got) != 1 || requests != 1 || got[0].Summary != "Detailed description & facts" || got[0].URL != tc.article {
			t.Fatalf("unexpected results %+v, %v", got, err)
		}
	}
}
func TestMETRIndex(t *testing.T) {
	body := `<a href="/blog/2026-07-20-evaluation/"><div class="card-title">An <b>evaluation</b></div><p>Results</p></a>
      <a href="/blog/2026-07-19-old/"><div class="card-title">Old</div><p>Old</p></a>`
	got, err := officialIndexes[2].metrArticles("2026-07-20", []byte(body))
	if err != nil || len(got) != 1 || got[0].Title != "An evaluation" || got[0].Summary != "Results" {
		t.Fatal(got, err)
	}
}
func TestReleaseContentAndLinks(t *testing.T) {
	const feed = `<feed><entry><title>New build</title><published>2026-07-21T01:00:00Z</published>
<link href="https://platform.claude.com/docs/en/release-notes#july"/>
<content type="html">&lt;p&gt;A new capability&lt;/p&gt;</content></entry></feed>`
	got, err := newsSources[0].parse([]byte(feed), newsNow)
	if err != nil || len(got) != 1 || got[0].Summary != "A new capability" || !strings.HasSuffix(got[0].URL, "#july") {
		t.Fatal(got, err)
	}
	got, err = newsSources[0].parse([]byte(strings.Replace(feed, "#july", "?token=test", 1)), newsNow)
	if err != nil || len(got) != 0 {
		t.Fatal("did not discard URL with credentials")
	}
}
