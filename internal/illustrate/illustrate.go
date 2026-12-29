package illustrate

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/toszyrt/dawnprint/internal/brief"
)

// Style defines a curated editorial visual preset for cover/article illustrations.
type Style string

const (
	StyleJuya      Style = "juya"
	StyleNewspaper Style = "newspaper"
	StyleMinimal   Style = "minimal"
)

// ParseStyle normalizes a style name.
func ParseStyle(raw string) (Style, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "juya", "tea":
		return StyleJuya, nil
	case "newspaper", "retro":
		return StyleNewspaper, nil
	case "minimal", "ink":
		return StyleMinimal, nil
	default:
		return "", errors.New("unsupported illustration style; expected juya, newspaper, or minimal")
	}
}

// Config configures an OpenAI-compatible image generation endpoint.
type Config struct {
	Endpoint      string
	Model         string
	APIKey        string
	Style         Style
	Size          string // e.g. "1536x1024" or "1024x1024"
	Count         int    // 1..5 top articles to illustrate
	OutDir        string // local directory where generated image files are saved
	PublicBaseURL string // optional HTTPS base URL mapped to OutDir (sets Article.ImageURL)
	Force         bool   // regenerate even when Article.ImageURL is already populated
}

// PlanItem describes one planned illustration before invoking the image provider.
type PlanItem struct {
	Index    int    `json:"index"`
	Title    string `json:"title"`
	Filename string `json:"filename"`
	Prompt   string `json:"prompt"`
	ImageURL string `json:"image_url,omitempty"`
}

func validEndpoint(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil || u.Hostname() == "" || u.Fragment != "" {
		return false
	}
	return u.Scheme == "https" || (u.Scheme == "http" && (strings.EqualFold(u.Hostname(), "localhost") || net.ParseIP(u.Hostname()).IsLoopback()))
}

func styleDirective(style Style) string {
	switch style {
	case StyleNewspaper:
		return "Vintage editorial woodcut and stipple halftone newspaper illustration, warm cream paper (#f3e8cf), charcoal ink lines (#28231d), single vermilion red accent (#9e3420), refined mid-century printmaking craft, clean composition, strictly no text, no letters, no watermarks."
	case StyleMinimal:
		return "Minimalist Swiss geometric editorial illustration on deep slate charcoal (#161a22), warm amber gold (#f59e0b) and soft ivory highlights, crisp architectural shapes representing AI technology, strictly no text, no letters, no watermarks."
	default:
		return "Warm modern editorial gouache and risograph illustration in cozy morning-tea magazine style, warm cream background (#faf6ee), burnt orange (#c85a17) and sage green (#2d6a4f) accents, clean conceptual metaphor for modern AI engineering, strictly no text, no letters, no watermarks."
	}
}

// BuildPlan deterministically prepares illustration prompts and filenames without calling any API.
func BuildPlan(cfg Config, e brief.Edition) ([]PlanItem, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}
	style, err := ParseStyle(string(cfg.Style))
	if err != nil {
		return nil, err
	}
	count := cfg.Count
	if count <= 0 {
		count = 1
	}
	if count > 5 {
		count = 5
	}
	if count > len(e.Articles) {
		count = len(e.Articles)
	}
	base := strings.TrimRight(strings.TrimSpace(cfg.PublicBaseURL), "/")
	if base != "" && !brief.SafeIssueLink(base+"/sample.png") {
		return nil, errors.New("public_base_url must be a safe HTTPS URL")
	}

	directive := styleDirective(style)
	var plan []PlanItem
	for i := 0; i < count; i++ {
		a := e.Articles[i]
		if a.ImageURL != "" && !cfg.Force {
			continue
		}
		filename := fmt.Sprintf("%s-%02d.png", e.Date, i+1)
		prompt := fmt.Sprintf(
			"Editorial magazine header illustration for a technology news story.\nCategory: %s.\nHeadline concept: %s.\nContext: %s.\nArt direction: %s",
			a.Category, a.Title, a.Summary, directive,
		)
		var pubURL string
		if base != "" {
			pubURL = base + "/" + filename
		}
		plan = append(plan, PlanItem{
			Index:    i,
			Title:    a.Title,
			Filename: filename,
			Prompt:   prompt,
			ImageURL: pubURL,
		})
	}
	return plan, nil
}

// Generate creates illustrations for the planned articles, saves files into cfg.OutDir,
// and returns an updated Edition (setting ImageURL when PublicBaseURL is configured).
func Generate(ctx context.Context, cfg Config, e brief.Edition, transport http.RoundTripper) (brief.Edition, []PlanItem, error) {
	if !validEndpoint(cfg.Endpoint) || strings.TrimSpace(cfg.Model) == "" {
		return brief.Edition{}, nil, errors.New("invalid image model endpoint or name")
	}
	if strings.TrimSpace(cfg.OutDir) == "" {
		return brief.Edition{}, nil, errors.New("missing output directory for illustrations")
	}
	plan, err := BuildPlan(cfg, e)
	if err != nil {
		return brief.Edition{}, nil, err
	}
	if len(plan) == 0 {
		return e, nil, nil
	}
	if err := os.MkdirAll(cfg.OutDir, 0755); err != nil {
		return brief.Edition{}, nil, err
	}
	size := strings.TrimSpace(cfg.Size)
	if size == "" {
		size = "1536x1024"
	}
	if transport == nil {
		transport = &http.Transport{DisableKeepAlives: true}
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   120 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	updated := e
	updated.Articles = append([]brief.Article(nil), e.Articles...)

	for _, item := range plan {
		imgBytes, err := requestImage(ctx, client, cfg, size, item.Prompt)
		if err != nil {
			return brief.Edition{}, nil, err
		}
		if err := os.WriteFile(filepath.Join(cfg.OutDir, item.Filename), imgBytes, 0644); err != nil {
			return brief.Edition{}, nil, err
		}
		if item.ImageURL != "" {
			updated.Articles[item.Index].ImageURL = item.ImageURL
		}
	}
	if err := updated.Validate(); err != nil {
		return brief.Edition{}, nil, err
	}
	return updated, plan, nil
}

func requestImage(ctx context.Context, client *http.Client, cfg Config, size, prompt string) ([]byte, error) {
	payload, err := json.Marshal(map[string]any{
		"model":           cfg.Model,
		"prompt":          prompt,
		"n":               1,
		"size":            size,
		"response_format": "b64_json",
	})
	if err != nil {
		return nil, errors.New("cannot encode image request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSpace(cfg.Endpoint), bytes.NewReader(payload))
	if err != nil {
		return nil, errors.New("cannot build image request")
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("image model request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("image model HTTP %d", resp.StatusCode)
	}
	const maxResp = 20 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResp+1))
	if err != nil || len(body) > maxResp {
		return nil, errors.New("image response too large or unreadable")
	}
	var parsed struct {
		Data []struct {
			B64JSON string `json:"b64_json"`
			URL     string `json:"url"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &parsed) != nil || len(parsed.Data) == 0 {
		return nil, errors.New("invalid image response JSON")
	}
	if b64 := strings.TrimSpace(parsed.Data[0].B64JSON); b64 != "" {
		img, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || !validImageMagic(img) {
			return nil, errors.New("invalid base64 image payload")
		}
		return img, nil
	}
	if imgURL := strings.TrimSpace(parsed.Data[0].URL); brief.SafeIssueLink(imgURL) {
		dlReq, err := http.NewRequestWithContext(ctx, http.MethodGet, imgURL, nil)
		if err != nil {
			return nil, errors.New("cannot build image download request")
		}
		dlResp, err := client.Do(dlReq)
		if err != nil {
			return nil, errors.New("image download failed")
		}
		defer dlResp.Body.Close()
		if dlResp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("image download HTTP %d", dlResp.StatusCode)
		}
		const maxImg = 12 << 20
		img, err := io.ReadAll(io.LimitReader(dlResp.Body, maxImg+1))
		if err != nil || len(img) > maxImg || !validImageMagic(img) {
			return nil, errors.New("downloaded file is not a valid bounded image")
		}
		return img, nil
	}
	return nil, errors.New("image response missing b64_json or safe HTTPS url")
}

func validImageMagic(b []byte) bool {
	if len(b) < 12 {
		return false
	}
	// PNG, JPEG, or WebP
	return bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) ||
		bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}) ||
		(bytes.HasPrefix(b, []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")))
}
