package source

import (
	"maps"
	"net/url"
	"strings"
	"unicode"
)

type History struct {
	Titles map[string]bool `json:"titles"`
	Links  map[string]bool `json:"links"`
}

func NewHistory() History {
	return History{Titles: make(map[string]bool), Links: make(map[string]bool)}
}

func (h History) Empty() bool { return len(h.Titles) == 0 && len(h.Links) == 0 }

func (h History) Add(title, link string) {
	if key := historyTitle(title); key != "" {
		h.Titles[key] = true
	}
	if key := historyLink(link); key != "" {
		h.Links[key] = true
	}
}

func (h History) Contains(c candidate) bool {
	return h.Titles[historyTitle(c.Title)] || h.Links[historyLink(c.URL)]
}

// Fold whitespace, case and full-width ASCII, keeping version separators,
// digits and variant names (e.g. 1.10, 11.0 and 1.10 Pro) distinct.
func historyTitle(title string) string {
	return strings.Map(func(r rune) rune {
		if r >= '！' && r <= '～' {
			r -= 0xfee0
		}
		return unicode.ToLower(r)
	}, strings.Join(strings.Fields(title), " "))
}

func historyLink(link string) string {
	link = strings.TrimSpace(link)
	u, err := url.Parse(link)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") ||
		strings.ContainsFunc(link, unicode.IsSpace) {
		return ""
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return ""
	}
	for key := range q {
		if credentialParam(key) {
			return ""
		}
		k := strings.ToLower(key)
		if strings.HasPrefix(k, "utm_") || k == "gclid" || k == "fbclid" || k == "msclkid" || k == "mc_cid" || k == "mc_eid" {
			q.Del(key)
		}
	}
	u.Host = strings.ToLower(u.Host)
	if u.Scheme == "https" && u.Port() == "443" || u.Scheme == "http" && u.Port() == "80" {
		u.Host = strings.TrimSuffix(u.Host, ":"+u.Port())
	}
	if u.Path == "" {
		u.Path = "/"
	}
	u.RawQuery, u.ForceQuery = q.Encode(), false
	// Each section of this release log is a distinct entry.
	if u.Host != "platform.claude.com" {
		u.Fragment, u.RawFragment = "", ""
	}
	return u.String()
}

func (h History) merge(other History) {
	maps.Copy(h.Titles, other.Titles)
	maps.Copy(h.Links, other.Links)
}
