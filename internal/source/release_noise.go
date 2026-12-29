package source

import (
	"regexp"
	"strings"
)

var prereleaseTag = regexp.MustCompile(`(?i)^(?:[a-z0-9._-]+-)?v?([0-9]+\.[0-9]+\.[0-9]+-(?:alpha|beta|rc|nightly|preview|canary|dev)(?:[.-]?[0-9]+(?:[.-][a-z0-9]+)*)?)$`)

// A GitHub build tag may include a package prefix omitted by its release
// notes. Drop it only when neither title nor body adds anything to the tag.
func (s newsSource) releaseNoise(link, title, summary string) bool {
	repo, ok := strings.CutSuffix(s.feed, "/releases.atom")
	if !ok || !strings.HasPrefix(repo, "https://github.com/") {
		return false
	}
	tag, ok := strings.CutPrefix(link, repo+"/releases/tag/")
	if !ok {
		return false
	}
	match := prereleaseTag.FindStringSubmatch(tag)
	if match == nil {
		return false
	}
	versionOnly := func(text string) bool {
		text = strings.TrimPrefix(strings.ToLower(text), "release ")
		return strings.EqualFold(text, tag) || strings.EqualFold(strings.TrimPrefix(text, "v"), match[1])
	}
	return versionOnly(title) && (summary == "" || versionOnly(summary))
}
