package render

import (
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	builtinThemes "github.com/toszyrt/dawnprint/themes"
)

// ThemeInfo holds contributor-facing metadata loaded from themes/<id>/theme.json.
type ThemeInfo struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Aliases     []string `json:"aliases,omitempty"`
	Description string   `json:"description,omitempty"`
	Author      string   `json:"author,omitempty"`
	Background  string   `json:"background,omitempty"`
	Mode        string   `json:"mode,omitempty"` // "" (standard template) or "newspaper"
	HasCard     bool     `json:"has_card"`
	External    bool     `json:"external,omitempty"`
}

type loadedTheme struct {
	Info     ThemeInfo
	PageTmpl *template.Template
	CardTmpl *template.Template
}

var themeFuncs = template.FuncMap{
	"add1": func(i int) int { return i + 1 },
	"pad2": func(n int) string { return fmt.Sprintf("%02d", n) },
	"paragraphs": func(s string) []string {
		var out []string
		for _, p := range strings.Split(s, "\n") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return out
	},
}

var (
	registryOnce sync.Once
	registryList []ThemeInfo
	registryMap  map[string]loadedTheme
	aliasMap     map[string]string
)

func initRegistry() {
	registryOnce.Do(func() {
		registryMap = make(map[string]loadedTheme)
		aliasMap = make(map[string]string)

		entries, err := fs.ReadDir(builtinThemes.FS, ".")
		if err != nil {
			panic("dawnprint: cannot read embedded themes: " + err.Error())
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			sub, err := fs.Sub(builtinThemes.FS, entry.Name())
			if err != nil {
				continue
			}
			lt, err := loadThemeFromFS(sub, false)
			if err != nil {
				panic(fmt.Sprintf("dawnprint: invalid built-in theme %q: %v", entry.Name(), err))
			}
			registryMap[lt.Info.ID] = lt
			aliasMap[strings.ToLower(lt.Info.ID)] = lt.Info.ID
			for _, a := range lt.Info.Aliases {
				aliasMap[strings.ToLower(strings.TrimSpace(a))] = lt.Info.ID
			}
			registryList = append(registryList, lt.Info)
		}

		// Stable curated order for flagship themes; community additions follow alphabetically.
		priority := map[string]int{"tea": 0, "newspaper": 1, "swiss": 2, "obsidian": 3}
		slices.SortFunc(registryList, func(a, b ThemeInfo) int {
			pa, oka := priority[a.ID]
			pb, okb := priority[b.ID]
			switch {
			case oka && okb:
				return pa - pb
			case oka:
				return -1
			case okb:
				return 1
			default:
				return strings.Compare(a.ID, b.ID)
			}
		})
	})
}

func loadThemeFromFS(fsys fs.FS, external bool) (loadedTheme, error) {
	metaBytes, err := readBoundedFS(fsys, "theme.json", 64<<10)
	if err != nil {
		return loadedTheme{}, fmt.Errorf("missing theme.json: %w", err)
	}
	var info ThemeInfo
	if err := json.Unmarshal(metaBytes, &info); err != nil {
		return loadedTheme{}, fmt.Errorf("invalid theme.json: %w", err)
	}
	info.ID = strings.ToLower(strings.TrimSpace(info.ID))
	info.Name = strings.TrimSpace(info.Name)
	if info.ID == "" || info.Name == "" || strings.ContainsAny(info.ID, "/\\ \t\r\n") {
		return loadedTheme{}, errors.New("theme.json requires valid id and name")
	}
	info.External = external

	lt := loadedTheme{Info: info}
	if info.Mode != "newspaper" {
		pageBytes, err := readBoundedFS(fsys, "page.html", 512<<10)
		if err != nil {
			return loadedTheme{}, fmt.Errorf("missing page.html: %w", err)
		}
		tmpl, err := template.New(info.ID + ":page").Funcs(themeFuncs).Parse(string(pageBytes))
		if err != nil {
			return loadedTheme{}, fmt.Errorf("invalid page.html: %w", err)
		}
		lt.PageTmpl = tmpl
	}
	if cardBytes, err := readBoundedFS(fsys, "card.html", 512<<10); err == nil {
		ct, err := template.New(info.ID + ":card").Funcs(themeFuncs).Parse(string(cardBytes))
		if err != nil {
			return loadedTheme{}, fmt.Errorf("invalid card.html: %w", err)
		}
		lt.CardTmpl = ct
		lt.Info.HasCard = true
	}
	return lt, nil
}

func readBoundedFS(fsys fs.FS, name string, maxBytes int64) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() || info.Size() > maxBytes {
		return nil, errors.New("file invalid or too large")
	}
	return fs.ReadFile(fsys, name)
}

// ListThemes returns metadata for all built-in themes discovered under themes/.
func ListThemes() []ThemeInfo {
	initRegistry()
	return slices.Clone(registryList)
}

func resolveTheme(spec string) (loadedTheme, error) {
	initRegistry()
	raw := strings.TrimSpace(spec)
	if raw == "" {
		raw = "newspaper"
	}
	if id, ok := aliasMap[strings.ToLower(raw)]; ok {
		return registryMap[id], nil
	}
	// Allow loading any external theme directory on disk for zero-compile authoring.
	if info, err := os.Stat(raw); err == nil && info.IsDir() {
		clean := filepath.Clean(raw)
		return loadThemeFromFS(os.DirFS(clean), true)
	}
	return loadedTheme{}, fmt.Errorf("unknown theme %q (run `dawnprint themes` or pass a local theme directory)", spec)
}
