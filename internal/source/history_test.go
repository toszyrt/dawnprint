package source

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPublishedHistoryKeys(t *testing.T) {
	h := NewHistory()
	if !h.Empty() {
		t.Fatal("new history is not empty")
	}
	h.Add("  Ｍodel  1．10 Pro ", "https://NEWS.example:443/Post?z=8&UTM_medium=rss&id=5#section")
	h.Add("另一条新闻", "https://news.example/other?TOKEN=private")
	for _, bad := range []string{"", "javascript:test", "https://user:private@example.org/", "https://site.example/?%61pi_key=private", "https://site.example/?id=%"} {
		h.Add(" ", bad)
	}
	data, err := json.Marshal(h)
	if err != nil || strings.Contains(string(data), "private") || len(h.Links) != 1 || len(h.Titles) != 2 {
		t.Fatalf("unexpected history contents, err = %v", err)
	}
	var cached History
	if err := json.Unmarshal(data, &cached); err != nil || cached.Empty() {
		t.Fatalf("restore history: %v", err)
	}
	for _, c := range []candidate{
		{Title: "model 1.10 PRO"}, {Title: "另一条新闻"},
		{URL: "https://news.example/Post?fbclid=a&id=5&z=8#g"},
	} {
		if !cached.Contains(c) {
			t.Errorf("missed duplicate %+v", c)
		}
	}
	for _, c := range []candidate{
		{}, {Title: "Model 11.0 Pro"}, {Title: "Model 1.10 Flash"},
		{URL: "https://news.example/Post?z=8&id=6"}, {URL: "https://news.example/post?id=5&z=8"},
	} {
		if cached.Contains(c) {
			t.Errorf("overmatched %+v", c)
		}
	}
}
