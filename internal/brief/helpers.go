package brief

import (
	"regexp"
	"strings"
	"time"
)

// Candidate is one public item. The original URL never goes to the model.
type Candidate struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
	URL     string `json:"url"`
	Source  string `json:"source"`
}

type candidate = Candidate

const MaxCandidates = 160

const maxCandidates = MaxCandidates

var (
	Shanghai         = time.FixedZone("Asia/Shanghai", 8*3600)
	wechatArticleURL = regexp.MustCompile(`^https://mp\.weixin\.qq\.com/s/[A-Za-z0-9_-]{22}$`)
	xPostURL         = regexp.MustCompile(`^https://x\.com/([A-Za-z0-9_]{1,15})/status/([1-9][0-9]{15,19})$`)
)

func Today(t time.Time) string { return TodayIn(t, Shanghai) }

func TodayIn(t time.Time, loc *time.Location) string {
	if loc == nil {
		loc = Shanghai
	}
	return t.In(loc).Format(time.DateOnly)
}

func IsWeChatURL(raw string) bool { return wechatArticleURL.MatchString(raw) }

func IsXPostURL(raw string) bool { return xPostURL.MatchString(raw) }

func wechatLink(raw string) bool { return IsWeChatURL(raw) }

func CredentialParam(name string) bool {
	switch strings.ToLower(name) {
	case "api_key", "apikey", "access_token", "token", "password", "secret", "x-amz-signature":
		return true
	}
	return false
}

func credentialParam(name string) bool { return CredentialParam(name) }

func SafeIssueLink(link string) bool { return safeIssueLink(link) }

func DefaultCategories() []string {
	out := make([]string, len(categories))
	copy(out, categories)
	return out
}
