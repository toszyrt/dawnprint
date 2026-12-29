package render

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"
)

func TestRasterizeConfiguration(t *testing.T) {
	t.Setenv("AI_BRIEF_BROWSER", t.TempDir()+"/missing")
	var b bytes.Buffer
	if err := rasterize(t.Context(), &b, []byte("<body></body>")); err == nil || !strings.Contains(err.Error(), "AI_BRIEF_BROWSER") || b.Len() != 0 {
		t.Fatalf("expected browser configuration error without output, got %v", err)
	}
	t.Setenv("AI_BRIEF_BROWSER", os.Args[0])
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := rasterize(ctx, &b, []byte("<body></body>")); !errors.Is(err, context.Canceled) || b.Len() != 0 {
		t.Fatalf("canceled task returned %v", err)
	}
}

// Opt in to launching a real browser. No server, credentials or downloads.
func TestRasterizeLocalBrowser(t *testing.T) {
	if os.Getenv("AI_BRIEF_BROWSER") == "" {
		t.Skip("set AI_BRIEF_BROWSER to run the offline browser test")
	}
	const page = `<!doctype html><html><head><style>
	body{margin:0;padding:0}main{height:5012px;background:#fbfbfb}
	footer{height:1px;background:#278434}</style></head><body>
	<main>离线长图</main><footer></footer>
	<script>document.querySelector('main').style.height="123px"</script>
	</body></html>`
	var b bytes.Buffer
	if err := rasterize(t.Context(), &b, []byte(page)); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(&b)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 1080 || img.Bounds().Dy() != 5013 || color.RGBAModel.Convert(img.At(1079, 5012)) != (color.RGBA{0x27, 0x84, 0x34, 255}) {
		t.Fatalf("incorrect page size or cropped bottom: %v", img.Bounds())
	}
	b.Reset()
	if err := rasterize(t.Context(), &b, []byte(strings.Replace(page, "5012px", "40000px", 1))); err == nil || !strings.Contains(err.Error(), "40001") || b.Len() != 0 {
		t.Fatalf("expected height limit error without output, got %v", err)
	}
}
