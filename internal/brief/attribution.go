package brief

import (
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
)

// Check short forms ("据 The Verge，…" or "量子位称") only for recognizable
// outlets. A catch-all after 据 would also match 数据、凭据 and 据悉.
var (
	outlet = regexp.MustCompile(`(?i)量子位|机器之心|人人都是产品经理|新智元|智东西|极客公园|晚点|澎湃新闻|金融时报|路透社|彭博社|华尔街日报|纽约时报|IT之家|36氪|` +
		`\b(?:The\s*Verge|The\s*Decoder|Testing\s*Catalog|9to5Mac|TechCrunch|Ars\s*Technica|Financial\s*Times|Reuters|Bloomberg|MIT\s*Technology\s*Review)\b`)
	citeBefore = regexp.MustCompile(`(?:据|援引|引述|引自|消息来自|来源为)\s*(?:外媒|媒体)?\s*$`)
	citeAfter  = regexp.MustCompile(`^\s*(?:报道|报导|称|透露|消息|披露|指出|援引|获悉|独家|线索)`)
	// Explicit bylines also cover publications outside the short-name list.
	namedReport   = regexp.MustCompile(`(?:^|[，,。！？；：\n])\s*(?:另据|据|根据|援引|引述)\s*(?:外媒|媒体)?\s*([\p{Han}A-Za-z0-9 .·_-]{2,32}?)\s*(?:报道|报导|线索)`)
	genericReport = regexp.MustCompile(`^(?:.*媒体|相关|公开|此前|官方|最新|外媒|业内|知情人士)$`)
	outletQuotes  = strings.NewReplacer("《", "", "》", "", "“", "", "”", "")
)

func outletKey(s string) string {
	name := strings.ToLower(strings.Join(strings.Fields(s), ""))
	switch name {
	case "financialtimes":
		return "金融时报"
	case "reuters":
		return "路透社"
	case "bloomberg":
		return "彭博社"
	}
	return name
}

func (c candidate) supportsOutletWithExcerpt(name string, lead bool, excerpt string) bool {
	key := outletKey(name)
	var literal *regexp.Regexp
	if !outlet.MatchString(name) {
		// Keep word boundaries for unfamiliar Latin names (AI vs OpenAI).
		pattern := regexp.QuoteMeta(strings.Join(strings.Fields(name), " "))
		if len(pattern) > 0 && syntax.IsWordChar(rune(pattern[0])) && syntax.IsWordChar(rune(pattern[len(pattern)-1])) {
			pattern = `\b` + pattern + `\b`
		}
		literal = regexp.MustCompile("(?i)" + pattern)
	}
	mentions := func(field string) bool {
		if field == "" {
			return false
		}
		if literal != nil {
			return literal.MatchString(field)
		}
		return slices.ContainsFunc(outlet.FindAllString(field, -1), func(label string) bool {
			return outletKey(label) == key
		})
	}
	social := wechatLink(c.URL) || xPostURL.MatchString(c.URL)
	return mentions(c.Source) || mentions(c.Title) || ((lead || !social) && mentions(c.Summary)) || (!social && mentions(excerpt))
}

func supportedAttribution(c candidate, text string) bool {
	return supportedAttributionMulti([]candidate{c}, nil, text)
}

func supportedAttributionMulti(cs []candidate, excerpts []string, text string) bool {
	supports := func(name string, lead bool) bool {
		for i, c := range cs {
			var ex string
			if i < len(excerpts) {
				ex = excerpts[i]
			}
			if c.supportsOutletWithExcerpt(name, lead, ex) {
				return true
			}
		}
		return false
	}
	text = outletQuotes.Replace(text)
	for _, loc := range outlet.FindAllStringIndex(text, -1) {
		after := strings.TrimSpace(text[loc[1]:])
		if citeBefore.MatchString(text[:loc[0]]) || citeAfter.MatchString(after) {
			if !supports(text[loc[0]:loc[1]], strings.HasPrefix(after, "线索")) {
				return false
			}
		}
	}
	for _, m := range namedReport.FindAllStringSubmatch(text, -1) {
		// Named outlets, including nested citations, were checked separately.
		name := strings.TrimSpace(m[1])
		if name == "" || outlet.MatchString(name) || genericReport.MatchString(name) {
			continue
		}
		if !supports(name, strings.HasSuffix(m[0], "线索")) {
			return false
		}
	}
	return true
}
