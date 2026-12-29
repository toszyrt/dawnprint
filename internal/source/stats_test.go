package source

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSourceStatsRetriesAndReport(t *testing.T) {
	state := t.TempDir()
	now := time.Date(2026, 12, 22, 16, 5, 0, 0, time.UTC)
	secret := "https://example.invalid/NOT-LOGGED"
	item := candidate{Source: "A", Title: secret, URL: secret}
	record := func(day time.Time, r []sourceResult, c []candidate, selected []Article) {
		t.Helper()
		if err := recordSourceStats(state, day, r, c, selected); err != nil {
			t.Fatal(err)
		}
	}
	record(now.AddDate(0, 0, -7), []sourceResult{{Source: "outside", Status: "ok"}}, nil, nil)
	record(now.AddDate(0, 0, -6), []sourceResult{{Source: "A", Status: "timeout"}}, nil, nil)
	record(now, []sourceResult{{Source: "A", Status: "ok", Items: []candidate{item}}, {Source: "B", Status: "timeout"}}, []candidate{item, item}, nil)
	record(now, []sourceResult{{Source: "B", Status: secret}}, []candidate{item, {Source: "B"}}, nil)
	record(now, nil, nil, []Article{{Publisher: "A", URL: secret, Title: secret}})
	record(now, nil, nil, []Article{{Publisher: "A", URL: secret, Title: secret}})
	path := filepath.Join(state, ".candidates", "2026-12-23.sources.json")
	if err := recordSourceStats(state, now, []sourceResult{{Source: secret, Status: "network"}}, nil, nil); err == nil {
		t.Fatal("URL accepted as a source label")
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("private stats: %v, %v", info, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || bytes.Contains(data, []byte("NOT-LOGGED")) {
		t.Fatal("missing statistics or leaked content")
	}
	var b bytes.Buffer
	if err := ReportSourceStats(state, now, 7, &b); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"2026-12-17 至 2026-12-23", "A\t1/2\t50.0%\t1\t1\ttimeout×1", "B\t0/2\t0.0%\t1\t0\tother×1、timeout×1"} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("missing %q in %s", want, b.String())
		}
	}
	if strings.Contains(b.String(), "outside") {
		t.Fatal("included previous week")
	}
	record(now, nil, []candidate{}, []Article{})
	rows, err := readSourceStats(path)
	if err != nil || rows["A"].Selected != 0 || rows["A"].Candidates != 0 || rows["A"].Attempts != 1 {
		t.Fatal("empty slices should reset only the final counts")
	}
}

func TestSourceStatsRetentionAndPrivateWrites(t *testing.T) {
	state := t.TempDir()
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, shanghai)
	var out bytes.Buffer
	for _, days := range []int{0, 15} {
		if ReportSourceStats(state, now, days, &out) == nil {
			t.Fatal("invalid range accepted")
		}
	}
	if err := ReportSourceStats(state, now, 14, &out); err != nil || !strings.Contains(out.String(), "暂无") {
		t.Fatalf("empty: %v, %s", err, out.String())
	}
	dir, err := snapshotDir(state, true)
	if err != nil {
		t.Fatal(err)
	}
	keep := []string{"2025-12-20.sources.json", "2025-12-19.attempt-1.json", "2025-12-19.sources.json.bak", "cache.json"}
	remove := []string{"2025-12-19.sources.json", "2025-12-19.sources.json.tmp-123"}
	for _, name := range append(keep, remove...) {
		if err := writePrivateJSON(filepath.Join(dir, name), sourceStats{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := recordSourceStats(state, now, []sourceResult{{Source: "A", Status: "ok"}}, nil, nil); err != nil {
		t.Fatal(err)
	}
	for _, name := range keep {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range remove {
		if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("not pruned: %s", name)
		}
	}
	path := filepath.Join(dir, "cache.json")
	if writePrivateJSON(path, make(chan int)) == nil {
		t.Fatal("bad write succeeded")
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "{}\n" {
		t.Fatal("failed write replaced old cache")
	}
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if recordSourceStats(state, now, nil, nil, nil) == nil || ReportSourceStats(state, now, 7, &out) == nil {
		t.Fatal("nonprivate directory accepted")
	}
}
