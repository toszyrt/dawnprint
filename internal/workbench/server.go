package workbench

import (
	"bytes"
	"context"
	_ "embed"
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
	"sync"
	"time"

	"github.com/toszyrt/dawnprint/internal/brief"
	"github.com/toszyrt/dawnprint/internal/render"
)

//go:embed workbench.html
var workbenchHTML []byte

// Server hosts a loopback-only interactive editorial studio for reviewing,
// tweaking, previewing, and exporting an Edition.
type Server struct {
	mu         sync.RWMutex
	edition    brief.Edition
	candidates []brief.Candidate
	path       string
}

// New creates a workbench server backed by an edition and optional save path.
func New(edition brief.Edition, filePath string) (*Server, error) {
	return NewWithCandidates(edition, filePath, nil)
}

// NewWithCandidates creates a workbench server with an optional candidate pool
// so editors can browse collected stories and pull missed items into the edition.
func NewWithCandidates(edition brief.Edition, filePath string, candidates []brief.Candidate) (*Server, error) {
	if err := edition.Validate(); err != nil {
		return nil, err
	}
	return &Server{
		edition:    edition,
		candidates: append([]brief.Candidate(nil), candidates...),
		path:       filePath,
	}, nil
}

// ValidateLoopbackAddr ensures the workbench only binds to a local loopback interface.
func ValidateLoopbackAddr(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return errors.New("listen address must be host:port")
	}
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return errors.New("workbench must listen on localhost or a loopback IP")
	}
	return nil
}

func isLocalOrigin(origin string) bool {
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	h := u.Hostname()
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// Handler returns the HTTP handler for the workbench.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(workbenchHTML)
	})

	mux.HandleFunc("GET /api/edition", func(w http.ResponseWriter, r *http.Request) {
		s.mu.RLock()
		ed := s.edition
		s.mu.RUnlock()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(ed)
	})

	mux.HandleFunc("GET /api/candidates", func(w http.ResponseWriter, r *http.Request) {
		s.mu.RLock()
		items := s.candidates
		s.mu.RUnlock()
		if items == nil {
			items = []brief.Candidate{}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(items)
	})

	mux.HandleFunc("GET /api/themes", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(render.ListThemes())
	})

	mux.HandleFunc("POST /api/preview", func(w http.ResponseWriter, r *http.Request) {
		if !isLocalOrigin(r.Header.Get("Origin")) {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		ed, err := decodeEdition(r.Body)
		if err != nil {
			http.Error(w, "早报校验未通过："+err.Error(), http.StatusBadRequest)
			return
		}
		format := r.URL.Query().Get("format")
		theme, err := render.ParseTheme(r.URL.Query().Get("theme"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var out []byte
		var ct string
		switch format {
		case "", "html":
			out, err = render.RenderHTML(ed, theme)
			ct = "text/html; charset=utf-8"
		case "wechat":
			out, err = render.RenderWeChat(ed)
			ct = "text/html; charset=utf-8"
		case "markdown":
			out, err = render.RenderMarkdown(ed)
			ct = "text/plain; charset=utf-8"
		default:
			http.Error(w, "unsupported preview format", http.StatusBadRequest)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", ct)
		_, _ = w.Write(out)
	})

	mux.HandleFunc("POST /api/save", func(w http.ResponseWriter, r *http.Request) {
		if !isLocalOrigin(r.Header.Get("Origin")) {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		ed, err := decodeEdition(r.Body)
		if err != nil {
			http.Error(w, "早报校验未通过："+err.Error(), http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		s.edition = ed
		path := s.path
		s.mu.Unlock()
		if path == "" {
			http.Error(w, "当前为只读示例模式，请用 -file 指定可写 JSON 路径", http.StatusBadRequest)
			return
		}
		if err := atomicWriteJSON(path, ed); err != nil {
			http.Error(w, "保存失败", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "ok")
	})

	mux.HandleFunc("POST /api/png", func(w http.ResponseWriter, r *http.Request) {
		if !isLocalOrigin(r.Header.Get("Origin")) {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		ed, err := decodeEdition(r.Body)
		if err != nil {
			http.Error(w, "早报校验未通过："+err.Error(), http.StatusBadRequest)
			return
		}
		theme, err := render.ParseTheme(r.URL.Query().Get("theme"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var buf bytes.Buffer
		if err := render.RenderPNGWithTheme(r.Context(), &buf, ed, theme); err != nil {
			http.Error(w, "PNG 渲染失败："+err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(buf.Bytes())
	})

	return mux
}

// Serve runs the loopback HTTP server until ctx is canceled.
func (s *Server) Serve(ctx context.Context, addr string, ready func(string)) error {
	if err := ValidateLoopbackAddr(addr); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if ready != nil {
		ready("http://" + ln.Addr().String())
	}
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ln)
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func decodeEdition(r io.Reader) (brief.Edition, error) {
	const maxBytes = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil || len(raw) > maxBytes {
		return brief.Edition{}, errors.New("request body too large")
	}
	var ed brief.Edition
	if err := json.Unmarshal(raw, &ed); err != nil {
		return brief.Edition{}, errors.New("invalid JSON")
	}
	if err := ed.Validate(); err != nil {
		return brief.Edition{}, err
	}
	return ed, nil
}

func atomicWriteJSON(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".dawnprint-save-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("rename failed: %w", err)
	}
	return nil
}
