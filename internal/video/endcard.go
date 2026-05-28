package video

import (
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// browserCandidates is tried when BROWSER_BIN is unset.
var browserCandidates = []string{
	"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "chrome",
	"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	"/Applications/Chromium.app/Contents/MacOS/Chromium",
}

// resolveBrowser finds a headless-capable Chromium binary, or returns "" if none.
func resolveBrowser() string {
	if b := os.Getenv("BROWSER_BIN"); b != "" {
		if _, err := os.Stat(b); err == nil {
			return b
		}
		if p, err := exec.LookPath(b); err == nil {
			return p
		}
	}
	for _, c := range browserCandidates {
		if strings.Contains(c, "/") {
			if _, err := os.Stat(c); err == nil {
				return c
			}
			continue
		}
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return ""
}

// renderEndCardPNG writes an HTML end card to disk, screenshots it with
// headless Chromium to outPNG. Returns an error if the browser isn't found
// or the screenshot fails — caller should fall back to drawtext.
func renderEndCardPNG(outro Outro, width, height int, workDir, outPNG string) error {
	browser := resolveBrowser()
	if browser == "" {
		return fmt.Errorf("no chromium-class browser found (set BROWSER_BIN)")
	}

	brand := outro.BrandColor
	if brand == "" {
		brand = "#FF7828"
	}

	htmlPath := filepath.Join(workDir, "endcard.html")
	page := buildEndCardHTML(outro, brand, width, height)
	if err := os.WriteFile(htmlPath, []byte(page), 0o644); err != nil {
		return fmt.Errorf("write html: %w", err)
	}

	args := []string{
		"--headless=new",
		"--disable-gpu",
		"--no-sandbox",
		"--hide-scrollbars",
		"--default-background-color=00000000", // transparent
		fmt.Sprintf("--window-size=%d,%d", width, height),
		fmt.Sprintf("--screenshot=%s", outPNG),
		"file://" + htmlPath,
	}
	cmd := exec.Command(browser, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("headless screenshot failed: %w\n%s", err, truncate(string(out), 500))
	}
	if info, err := os.Stat(outPNG); err != nil || info.Size() == 0 {
		return fmt.Errorf("screenshot did not produce %s", outPNG)
	}
	return nil
}

func buildEndCardHTML(o Outro, brand string, w, h int) string {
	escName := html.EscapeString(o.CompanyName)
	escPhrase := html.EscapeString(o.Catchphrase)
	escLink := html.EscapeString(o.Link)

	linkBlock := ""
	if o.Link != "" {
		linkBlock = fmt.Sprintf(`<a class="cta" href="#">%s</a>`, escLink)
	}

	return fmt.Sprintf(`<!doctype html>
<html><head><meta charset="utf-8"><style>
  html,body { margin:0; padding:0; width:%dpx; height:%dpx; background: transparent; }
  body {
    color: #fff;
    font-family: -apple-system, "Helvetica Neue", Arial, sans-serif;
    display: flex; flex-direction: column;
    align-items: center; justify-content: center;
    text-align: center;
    padding: 80px 64px;
    box-sizing: border-box;
    position: relative;
    background:
      radial-gradient(circle at 50%% 30%%, rgba(255,255,255,0.10) 0, transparent 60%%),
      linear-gradient(180deg, rgba(0,0,0,0.35) 0%%, rgba(0,0,0,0.75) 100%%);
  }
  .brand-bar {
    position: absolute; top: 0; left: 0; right: 0; height: 14px;
    background: linear-gradient(90deg, %s 0%%, #fff 100%%);
  }
  .logo {
    width: 96px; height: 96px; border-radius: 28px;
    background: %s;
    display: flex; align-items: center; justify-content: center;
    color: #fff; font-weight: 800; font-size: 56px;
    box-shadow: 0 18px 50px rgba(0,0,0,0.45);
    margin-bottom: 48px;
  }
  h1 {
    font-size: 110px; font-weight: 900; letter-spacing: -2px;
    margin: 0 0 24px 0; line-height: 1.0;
    text-shadow: 0 4px 24px rgba(0,0,0,0.6);
  }
  p.phrase {
    font-size: 54px; font-weight: 500; opacity: 0.95;
    margin: 0 0 64px 0; line-height: 1.2;
    max-width: 880px;
  }
  a.cta {
    display: inline-block; padding: 22px 40px;
    border-radius: 999px;
    background: %s; color: #fff;
    font-size: 38px; font-weight: 700;
    text-decoration: none;
    box-shadow: 0 18px 48px rgba(0,0,0,0.45);
  }
  .powered {
    position: absolute; right: 28px; bottom: 28px;
    font-size: 22px; font-weight: 500; opacity: 0.7;
    letter-spacing: 0.4px;
  }
</style></head>
<body>
  <div class="brand-bar"></div>
  <div class="logo">%s</div>
  <h1>%s</h1>
  <p class="phrase">%s</p>
  %s
  <div class="powered">Powered by kampai.dev</div>
</body></html>`,
		w, h,
		brand,
		brand,
		brand,
		firstRune(escName),
		escName,
		escPhrase,
		linkBlock,
	)
}

func firstRune(s string) string {
	for _, r := range s {
		return strings.ToUpper(string(r))
	}
	return "•"
}
