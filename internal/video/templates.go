package video

import (
	"bytes"
	"embed"
	"encoding/base64"
	"fmt"
	"html/template"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed templates/*.html
var templatesFS embed.FS

// Renderer turns embedded HTML templates into PNG screenshots via headless
// Chromium. It also exposes a helper to screenshot an arbitrary live URL so
// the worker can grab the deployed MVP for phone/browser mockup scenes.
type Renderer struct {
	tmpls   map[string]*template.Template
	workDir string
	browser string // resolved chromium path, "" if unavailable
}

func NewRenderer(workDir string) (*Renderer, error) {
	entries, err := templatesFS.ReadDir("templates")
	if err != nil {
		return nil, fmt.Errorf("read templates: %w", err)
	}
	m := map[string]*template.Template{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".html") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".html")
		data, err := templatesFS.ReadFile("templates/" + e.Name())
		if err != nil {
			return nil, fmt.Errorf("read template %s: %w", e.Name(), err)
		}
		t, err := template.New(name).Parse(string(data))
		if err != nil {
			return nil, fmt.Errorf("parse template %s: %w", e.Name(), err)
		}
		m[name] = t
	}
	return &Renderer{tmpls: m, workDir: workDir, browser: resolveBrowser()}, nil
}

// Available reports whether chromium was found at construction time.
func (r *Renderer) Available() bool { return r.browser != "" }

// RenderToPNG executes the named template with data, screenshots it to outPNG.
// Returns an error if chromium is missing or the screenshot fails.
func (r *Renderer) RenderToPNG(kind string, data any, w, h int, outPNG string) error {
	if r.browser == "" {
		return fmt.Errorf("chromium not available (set BROWSER_BIN)")
	}
	tmpl, ok := r.tmpls[kind]
	if !ok {
		return fmt.Errorf("no template %q", kind)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return fmt.Errorf("execute template %s: %w", kind, err)
	}
	htmlPath := filepath.Join(r.workDir, kind+"-"+randTag()+".html")
	if err := os.WriteFile(htmlPath, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write html: %w", err)
	}
	return runChromium(r.browser, []string{
		"--headless=new", "--disable-gpu", "--no-sandbox", "--hide-scrollbars",
		"--default-background-color=00000000",
		"--virtual-time-budget=300",
		fmt.Sprintf("--window-size=%d,%d", w, h),
		fmt.Sprintf("--screenshot=%s", outPNG),
		"file://" + htmlPath,
	})
}

// ScreenshotURL navigates chromium to a live URL and screenshots it. SPAs
// hydrate at real time, so we use a generous virtual-time-budget AND
// --run-all-compositor-stages-before-draw so the screenshot doesn't fire
// while the page is still painting. Finally we sanity-check the output —
// a < ~6 KB PNG almost always means a blank/error page, in which case
// the caller should skip this scene rather than embed an empty mockup.
func (r *Renderer) ScreenshotURL(url string, w, h, waitMs int, outPNG string) error {
	if r.browser == "" {
		return fmt.Errorf("chromium not available")
	}
	if waitMs <= 0 {
		waitMs = 10000
	}
	if err := runChromium(r.browser, []string{
		"--headless=new",
		"--disable-gpu",
		"--no-sandbox",
		"--hide-scrollbars",
		"--ignore-certificate-errors",
		"--disable-features=VizDisplayCompositor",
		"--run-all-compositor-stages-before-draw",
		fmt.Sprintf("--virtual-time-budget=%d", waitMs),
		fmt.Sprintf("--timeout=%d", waitMs+5000),
		fmt.Sprintf("--window-size=%d,%d", w, h),
		fmt.Sprintf("--screenshot=%s", outPNG),
		url,
	}); err != nil {
		return err
	}
	info, err := os.Stat(outPNG)
	if err != nil {
		return fmt.Errorf("screenshot missing: %w", err)
	}
	if info.Size() < 6*1024 {
		return fmt.Errorf("screenshot of %s looks blank (%d bytes) — skipping mockup", url, info.Size())
	}
	return nil
}

// PNGAsDataURI reads a PNG and returns a base64 data: URI suitable for CSS
// background-image (needed by phone/browser mockup templates).
func PNGAsDataURI(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b), nil
}

func runChromium(browser string, args []string) error {
	cmd := exec.Command(browser, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("chromium failed: %w\n%s", err, truncate(string(out), 500))
	}
	return nil
}

func randTag() string {
	return fmt.Sprintf("%d", os.Getpid()+int(nowNano()))
}
