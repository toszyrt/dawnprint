package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultAndExampleValid(t *testing.T) {
	for _, cfg := range []Config{Default(), Example()} {
		if err := cfg.Validate(); err != nil {
			t.Fatalf("expected valid config: %v", err)
		}
		raw, err := cfg.MarshalPretty()
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := Parse(raw)
		if err != nil {
			t.Fatalf("roundtrip failed: %v", err)
		}
		if parsed.Title != cfg.Title || parsed.Model.Mode != cfg.Model.Mode || parsed.Cutoff() != cfg.Cutoff() {
			t.Fatalf("roundtrip mismatch: %+v vs %+v", parsed, cfg)
		}
	}
}

func TestParseValidation(t *testing.T) {
	if _, err := Parse([]byte(`{"unknown_field": 1}`)); err == nil {
		t.Fatal("accepted unknown field")
	}
	if _, err := Parse([]byte(`{"cutoff_hour": 25}`)); err == nil {
		t.Fatal("accepted invalid cutoff hour")
	}
	if _, err := Parse([]byte(`{"model":{"mode":"invalid"}}`)); err == nil {
		t.Fatal("accepted invalid mode")
	}
	if _, err := Parse([]byte(`{"sources":{"extra_rss":[{"name":"Bad","url":"http://insecure.example/rss"}]}}`)); err == nil {
		t.Fatal("accepted insecure RSS link")
	}
	if _, err := Parse([]byte(`{"sources":{"extra_rss":[{"name":"Cred","url":"https://a.example/rss?api_key=secret"}]}}`)); err == nil {
		t.Fatal("accepted credential RSS link")
	}

	cfg, err := Parse([]byte(`{"model":{"mode":"deep"},"sources":{"include_third_party_indexes":false}}`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Model.Limit != 15 || cfg.UseThirdPartyIndexes() || !cfg.UseBuiltinOfficial() || !cfg.UseFullText() {
		t.Fatalf("unexpected defaults for deep config: %+v", cfg)
	}
}

func TestLoadFromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dawnprint.json")
	raw, err := Example().MarshalPretty()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Model.Mode != "deep" || !strings.Contains(cfg.Site.BaseURL, "github.io") {
		t.Fatalf("unexpected loaded config: %+v", cfg)
	}
	if _, err := Load(""); err != nil {
		t.Fatalf("empty path should return defaults: %v", err)
	}
	if _, err := Load("../../configs/dawnprint.example.json"); err != nil {
		t.Fatalf("checked-in example config must stay valid: %v", err)
	}
}
