package source

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/toszyrt/dawnprint/internal/brief"
)

type Candidate = brief.Candidate
type candidate = brief.Candidate
type Article = brief.Article
type Edition = brief.Edition

const maxCandidates = brief.MaxCandidates

var shanghai = brief.Shanghai

func today(t time.Time) string { return brief.Today(t) }

func todayIn(t time.Time, loc *time.Location) string { return brief.TodayIn(t, loc) }

func credentialParam(name string) bool { return brief.CredentialParam(name) }

func wechatLink(raw string) bool { return brief.IsWeChatURL(raw) }

func isXPostURL(raw string) bool { return brief.IsXPostURL(raw) }

func snapshotDir(state string, create bool) (string, error) {
	if state == "" {
		return "", errors.New("missing feed state directory")
	}
	dir := filepath.Join(state, ".candidates")
	if create {
		if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return "", errors.New("candidate snapshot directory must be private")
	}
	return dir, nil
}
