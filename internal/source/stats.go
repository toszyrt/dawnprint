package source

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const sourceStatsDays = 14

var (
	sourceStatsMu   sync.Mutex
	sourceStatsName = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})\.sources\.json(\.tmp-\d+)?$`)
)

type sourceCounts struct {
	Attempts   int            `json:"attempts"`
	Successes  int            `json:"successes"`
	Failures   map[string]int `json:"failures,omitempty"`
	Candidates int            `json:"candidates"`
	Selected   int            `json:"selected"`
}

type sourceStats map[string]*sourceCounts

// Names come from the source catalog, never from an article or request URL.
func validStatsSource(name string) bool {
	return name != "" && len(name) <= 128 && !strings.ContainsAny(name, "\r\n\t:/\\?=#")
}

func (s sourceStats) row(source string) *sourceCounts {
	if s[source] == nil {
		s[source] = &sourceCounts{Failures: make(map[string]int)}
	}
	return s[source]
}

func failureCode(status string) string {
	switch status {
	case "timeout", "http_5xx", "http_4xx", "rate_limited", "parse", "network", "window":
		return status
	default:
		return "other"
	}
}

// Write only in a caller-supplied private directory. Keep the previous file
// intact if serialization or flushing fails.
func writePrivateJSON(path string, v any) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(v); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func readSourceStats(path string) (sourceStats, error) {
	rows := sourceStats{}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return rows, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("source statistics must be a private regular file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(data, &rows) != nil || rows == nil {
		return nil, errors.New("invalid source statistics")
	}
	for name, row := range rows {
		if row == nil || !validStatsSource(name) {
			return nil, errors.New("invalid source counts")
		}
		for code := range row.Failures {
			if failureCode(code) != code {
				return nil, errors.New("invalid failure category")
			}
		}
		if row.Failures == nil {
			row.Failures = make(map[string]int)
		}
	}
	return rows, nil
}

// Count actual fetches, but replace the day's final candidate/selection
// counts on retries. A nil slice leaves that stage unchanged.
func recordSourceStats(state string, now time.Time, results []sourceResult, candidates []candidate, selected []Article) error {
	sourceStatsMu.Lock()
	defer sourceStatsMu.Unlock()
	dir, err := snapshotDir(state, true)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, today(now)+".sources.json")
	rows, err := readSourceStats(path)
	if err != nil {
		return err
	}
	for _, result := range results {
		row := rows.row(result.Source)
		row.Attempts++
		if result.Status == "ok" {
			row.Successes++
		} else {
			row.Failures[failureCode(result.Status)]++
		}
	}
	for _, row := range rows {
		if candidates != nil {
			row.Candidates = 0
		}
		if selected != nil {
			row.Selected = 0
		}
	}
	for _, c := range candidates {
		rows.row(c.Source).Candidates++
	}
	for _, article := range selected {
		rows.row(article.Publisher).Selected++
	}
	for name := range rows {
		if !validStatsSource(name) {
			return errors.New("invalid statistics source name")
		}
	}
	if err = writePrivateJSON(path, rows); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	cutoff := today(now.In(shanghai).AddDate(0, 0, 1-sourceStatsDays))
	for _, entry := range entries {
		match := sourceStatsName.FindStringSubmatch(entry.Name())
		if match == nil || !entry.Type().IsRegular() || match[1] >= cutoff {
			continue
		}
		if _, err := time.Parse(time.DateOnly, match[1]); err != nil {
			continue
		}
		if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func ReportSourceStats(state string, now time.Time, days int, out io.Writer) error {
	if days < 1 || days > sourceStatsDays {
		return errors.New("统计天数应为 1 到 14 天")
	}
	dir, err := snapshotDir(state, false)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	now = now.In(shanghai)
	totals := sourceStats{}
	for i := 0; dir != "" && i < days; i++ {
		date := today(now.AddDate(0, 0, -i))
		rows, err := readSourceStats(filepath.Join(dir, date+".sources.json"))
		if err != nil {
			return err
		}
		for name, row := range rows {
			sum := totals.row(name)
			sum.Attempts += row.Attempts
			sum.Successes += row.Successes
			sum.Candidates += row.Candidates
			sum.Selected += row.Selected
			for code, count := range row.Failures {
				sum.Failures[code] += count
			}
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "近 %d 天来源统计（%s 至 %s，北京时间）\n", days, today(now.AddDate(0, 0, 1-days)), today(now))
	if len(totals) == 0 {
		b.WriteString("暂无采集记录\n")
	} else {
		b.WriteString("来源\t成功/请求\t成功率\t候选\t入选\t失败原因\n")
	}
	for _, name := range slices.Sorted(maps.Keys(totals)) {
		row := totals[name]
		rate := "—"
		if row.Attempts > 0 {
			rate = fmt.Sprintf("%.1f%%", 100*float64(row.Successes)/float64(row.Attempts))
		}
		var failures []string
		for _, code := range slices.Sorted(maps.Keys(row.Failures)) {
			failures = append(failures, fmt.Sprintf("%s×%d", code, row.Failures[code]))
		}
		fmt.Fprintf(&b, "%s\t%d/%d\t%s\t%d\t%d\t%s\n", name, row.Successes, row.Attempts, rate, row.Candidates, row.Selected, strings.Join(failures, "、"))
	}
	_, err = io.WriteString(out, b.String())
	return err
}
