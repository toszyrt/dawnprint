package render

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	imageWidth     = 1080
	maxImageHeight = 32767
)

func findBrowser() (string, error) {
	if name := os.Getenv("AI_BRIEF_BROWSER"); name != "" {
		if path, err := exec.LookPath(name); err == nil {
			return filepath.Abs(path)
		}
		return "", errors.New("AI_BRIEF_BROWSER 未指向可执行的浏览器")
	}
	for _, name := range []string{
		"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "microsoft-edge", "microsoft-edge-stable",
	} {
		if path, err := exec.LookPath(name); err == nil {
			return filepath.Abs(path)
		}
	}
	return "", errors.New("未找到 Chromium、Chrome 或 Edge，请设置 AI_BRIEF_BROWSER")
}

var measuredHeight = regexp.MustCompile(`data-brief-height="([0-9]+)"`)

// Only accept the internal, already escaped template. The offline policy allows
// one fixed measurement script by hash. Neither pass loads external resources.
func offlinePage(html []byte) ([]byte, error) {
	const measure = `document.documentElement.setAttribute("data-brief-height",Math.ceil(Math.max(document.body.scrollHeight,document.body.getBoundingClientRect().bottom)))`
	sum := sha256.Sum256([]byte(measure))
	policy := `<meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; base-uri 'none'; form-action 'none'; style-src 'unsafe-inline'; script-src 'sha256-` + base64.StdEncoding.EncodeToString(sum[:]) + `'">`
	page := string(html)
	start := strings.Index(page, "<head>")
	if start >= 0 {
		start += len("<head>")
	} else {
		start = strings.Index(page, "<body")
	}
	end := strings.LastIndex(page, "</body>")
	if start < 0 || end < start {
		return nil, errors.New("长图模板缺少正文")
	}
	return []byte(page[:start] + policy + page[start:end] + "<script>" + measure + "</script>" + page[end:]), nil
}

func rasterize(ctx context.Context, w io.Writer, html []byte) error {
	page, err := offlinePage(html)
	if err != nil {
		return err
	}
	browser, err := findBrowser()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "dawnprint-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	input := filepath.Join(dir, "page.html")
	if err := os.WriteFile(input, page, 0600); err != nil {
		return err
	}
	target := (&url.URL{Scheme: "file", Path: input}).String()
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	run := func(height int, name string) ([]byte, error) {
		output := filepath.Join(dir, name)
		action := "--screenshot=" + output
		suffix := []byte("IEND\xaeB\x60\x82")
		if name == "dom.html" {
			action = "--dump-dom"
			suffix = []byte("</html>\n")
		}
		cmd := exec.CommandContext(ctx, browser, "--headless", "--no-first-run", "--no-default-browser-check",
			"--disable-background-networking", "--disable-component-update", "--disable-extensions", "--disable-sync",
			"--disable-crash-reporter", "--host-resolver-rules=MAP * ~NOTFOUND", "--proxy-server=http://127.0.0.1:0", "--proxy-bypass-list=<-loopback>",
			"--disable-gpu", "--hide-scrollbars", "--force-device-scale-factor=1", "--user-data-dir="+filepath.Join(dir, name+".profile"),
			fmt.Sprintf("--window-size=%d,%d", imageWidth, height), action, target)
		cmd.Dir = dir
		cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=" + dir, "TMPDIR=" + dir}
		if action == "--dump-dom" {
			f, err := os.OpenFile(output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return nil, err
			}
			defer f.Close()
			cmd.Stdout = f
		}
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		// Edge can stall during shutdown on macOS. Once the file is complete,
		// stop only our dedicated child and verify the result below.
		poll := time.NewTicker(250 * time.Millisecond)
		defer poll.Stop()
		for {
			select {
			case err := <-done:
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				if err != nil {
					return nil, fmt.Errorf("无头浏览器运行失败，请检查浏览器和沙箱配置: %w", err)
				}
				return os.ReadFile(output)
			case <-poll.C:
				data, err := os.ReadFile(output)
				if err == nil && bytes.HasSuffix(data, suffix) {
					_ = cmd.Process.Kill()
					<-done
					return data, nil
				}
			}
		}
	}

	dom, err := run(800, "dom.html")
	if err != nil {
		return err
	}
	match := measuredHeight.FindSubmatch(dom)
	if match == nil {
		return errors.New("无法测量早报高度")
	}
	height, err := strconv.Atoi(string(match[1]))
	if err != nil || height < 1 || height > maxImageHeight {
		return fmt.Errorf("长图高度 %s 像素超出支持范围 1–%d", match[1], maxImageHeight)
	}
	raw, err := run(height, "brief.png")
	if err != nil {
		return err
	}
	// A successful browser exit does not guarantee the entire bitmap was saved.
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width != imageWidth || cfg.Height != height {
		return fmt.Errorf("浏览器未输出完整的 %d × %d 长图", imageWidth, height)
	}
	if _, err := png.Decode(bytes.NewReader(raw)); err != nil {
		return errors.New("浏览器输出的长图不完整")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err = io.Copy(w, bytes.NewReader(raw))
	return err
}
