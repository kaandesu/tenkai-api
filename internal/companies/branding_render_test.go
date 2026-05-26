package companies

import (
	"strings"
	"testing"
)

func minimalistInkInput() BrandingInput {
	return BrandingInput{
		ThemeID:     "minimalist",
		ThemeName:   "Minimalist",
		PaletteName: "Ink",
		PaletteSlug: "ink",
		Vars: map[string]string{
			"--tp-bg":          "#FAFAFA",
			"--tp-fg":          "#111111",
			"--tp-primary":     "#111111",
			"--tp-card":        "#FFFFFF",
			"--tp-border":      "#E8E8E8",
			"--tp-muted":       "#999999",
			"--tp-accent":      "#555555",
			"--tp-radius":      "2px",
			"--tp-font-body":   "'Inter', sans-serif",
			"--tp-font-heading": "'Inter', sans-serif",
		},
	}
}

func TestRenderBrandingMarkdown_Deterministic(t *testing.T) {
	in := minimalistInkInput()
	if RenderBrandingMarkdown(in) != RenderBrandingMarkdown(in) {
		t.Fatal("output is not deterministic for identical input")
	}
}

func TestRenderBrandingMarkdown_MapsTemplateVars(t *testing.T) {
	md := RenderBrandingMarkdown(minimalistInkInput())

	wantContains := []string{
		"<!-- kampai-branding design=minimalist color=ink -->",
		":root {",
		"--primary: #111111;",
		"--bg: #FAFAFA;",
		"--surface: #FFFFFF;",
		"--text-primary: #111111;",
		"--border: #E8E8E8;",
		"--primary-glow: rgba(17, 17, 17, 0.25);",
		"--radius: 2px;",
		// no raw --tp-* leakage inside the css block
	}
	for _, w := range wantContains {
		if !strings.Contains(md, w) {
			t.Errorf("expected output to contain %q", w)
		}
	}

	start := strings.Index(md, ":root {")
	end := strings.Index(md[start:], "```")
	cssBlock := md[start : start+end]
	if strings.Contains(cssBlock, "--tp-") {
		t.Error("css :root block leaked --tp-* tokens")
	}
}
