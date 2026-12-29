package source

import (
	"fmt"
	"strings"
	"testing"
)

const testReleaseRepo = "https://github.com/example/ai-library"

func TestReleaseNoise(t *testing.T) {
	s := newsSource{"AI Library", testReleaseRepo + "/releases.atom"}
	for _, tc := range []struct {
		tag, title, summary string
		drop                bool
	}{
		{"tool-v1.2.3-alpha.4", "tool-v1.2.3-alpha.4", "Release 1.2.3-alpha.4", true},
		{"tool-v1.2.3-alpha.4", "1.2.3-alpha.4", "Release 1.2.3-alpha.4", true},
		{"v1.2.3-rc1", "Release v1.2.3-rc1", "", true},
		{"1.2.3-beta.1", "1.2.3-beta.1", "v1.2.3-beta.1", true},
		{"v1.2.3", "v1.2.3", "Release 1.2.3", false},
		{"v1.2.3-alpha.4", "1.2.3-alpha.4", "Release 1.2.3-alpha.3", false},
		{"v1.2.3-beta", "New streaming support in v1.2.3-beta", "", false},
		{"v1.2.3-nightly.20260720.abc", "Release v1.2.3-nightly.20260720.abc", "Fix streaming", false},
	} {
		link := testReleaseRepo + "/releases/tag/" + tc.tag
		if got := s.releaseNoise(link, tc.title, tc.summary); got != tc.drop {
			t.Errorf("releaseNoise(%q, %q, %q) = %v", tc.tag, tc.title, tc.summary, got)
		}
	}
}

func TestReleaseNoiseBeforeSampling(t *testing.T) {
	var body strings.Builder
	body.WriteString("<feed>")
	for n := range perFeedCandidates + 1 {
		tag := fmt.Sprintf("1.2.3-rc.%d", n)
		fmt.Fprintf(&body, `<entry><published>2026-07-21T01:00:00Z</published><title>%s</title>
<link href="%s/releases/tag/v%s"/><content type="html">&lt;p&gt;Release %s&lt;/p&gt;</content></entry>`,
			tag, testReleaseRepo, tag, tag)
	}
	body.WriteString(`<entry><published>2026-07-21T00:00:00Z</published><title>1.2.3-rc.10</title>
<link href="` + testReleaseRepo + `/releases/tag/v1.2.3-rc.10"/><summary>Release 1.2.3-rc.10</summary>
<content>Added offline mode</content></entry></feed>`)
	for feed, want := range map[string]int{
		testReleaseRepo + "/releases.atom":                 1,
		"https://github.com/example/another/releases.atom": perFeedCandidates + 2,
		"https://example.org/releases.atom":                perFeedCandidates + 2,
	} {
		got, err := (newsSource{"Library", feed}).parse([]byte(body.String()), newsNow)
		if err != nil || len(got) != want || (want == 1 && got[0].Summary != "Added offline mode") {
			t.Errorf("feed %s returned %d candidates, err %v", feed, len(got), err)
		}
	}
}
