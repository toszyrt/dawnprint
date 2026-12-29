package brief

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	detailNumber = regexp.MustCompile(`[0-9]+(?:\.[0-9]+)*[万亿月]?`)
	releaseName  = regexp.MustCompile(`(?i)[a-z][a-z-]*[ -]+[a-z]*[0-9]+(?:\.[0-9]+)+(?:[ -]+[a-z]+)*`)
)

// A headline from a social index has no body to substantiate extra figures.
// Elsewhere check decimal prices, versions and dates, allowing localized
// quantities (e.g. 277,000 becomes 27.7万). This is not a fact checker.
func supportedFigures(c candidate, text string) bool {
	return supportedFiguresMulti([]candidate{c}, nil, text)
}

// supportedFiguresMulti verifies figures against one or more linked candidates
// and their optional fetched full-article excerpts.
func supportedFiguresMulti(cs []candidate, excerpts []string, text string) bool {
	allSocial := len(cs) > 0
	var evidence strings.Builder
	for i, c := range cs {
		social := wechatLink(c.URL) || xPostURL.MatchString(c.URL)
		if !social {
			allSocial = false
		}
		evidence.WriteString(c.Title)
		evidence.WriteByte(' ')
		if !social {
			evidence.WriteString(c.Summary)
			evidence.WriteByte(' ')
			if i < len(excerpts) && excerpts[i] != "" {
				evidence.WriteString(excerpts[i])
				evidence.WriteByte(' ')
			}
		}
	}
	ev := evidence.String()
	seen := make(map[string]bool)
	for _, n := range detailNumber.FindAllString(ev, -1) {
		seen[n] = true
	}
	for _, n := range detailNumber.FindAllString(text, -1) {
		if seen[n] {
			continue
		}
		if allSocial {
			return false
		}
		if strings.HasSuffix(n, "月") {
			month, _ := strconv.Atoi(strings.TrimSuffix(n, "月"))
			if month < 1 || month > 12 || !strings.Contains(ev, time.Month(month).String()[:3]) {
				return false
			}
		} else if strings.Contains(n, ".") && !strings.HasSuffix(n, "万") && !strings.HasSuffix(n, "亿") {
			return false
		}
	}
	return true
}

// Only collapse announcements of the same explicitly versioned product.
// Benchmarks, SDK support and follow-up stories remain separate.
func releaseKey(category, title string) string {
	if category != "要闻" && category != "模型发布" {
		return ""
	}
	for _, verb := range []string{"发布", "推出"} {
		if _, rest, ok := strings.Cut(title, verb); ok {
			if i := strings.IndexAny(rest, "，：。；,"); i >= 0 {
				rest = rest[:i]
			}
			return strings.ToLower(strings.Join(strings.Fields(releaseName.FindString(rest)), " "))
		}
	}
	return ""
}
