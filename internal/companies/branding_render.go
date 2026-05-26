package companies

import (
	"fmt"
	"strings"
)

// BrandingInput is the payload sent from the UI when a user applies a theme +
// palette. Vars holds the fully-resolved --tp-* token map (theme vars merged
// with palette overrides), so the backend never needs a copy of themes.json.
type BrandingInput struct {
	ThemeID     string            `json:"themeId" binding:"required"`
	ThemeName   string            `json:"themeName" binding:"required"`
	PaletteName string            `json:"paletteName" binding:"required"`
	PaletteSlug string            `json:"paletteSlug"`
	Vars        map[string]string `json:"vars" binding:"required"`
}

// --- deterministic color helpers ---

type rgb struct{ r, g, b int }

// parseHex parses #RGB / #RRGGBB. Returns ok=false for anything else (e.g. an
// already-rgba() value), so callers can fall back gracefully.
func parseHex(s string) (rgb, bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") {
		return rgb{}, false
	}
	h := s[1:]
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return rgb{}, false
	}
	var c rgb
	if _, err := fmt.Sscanf(h, "%02x%02x%02x", &c.r, &c.g, &c.b); err != nil {
		return rgb{}, false
	}
	return c, true
}

func (c rgb) hex() string {
	return fmt.Sprintf("#%02X%02X%02X", c.r, c.g, c.b)
}

func clamp(v int) int {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

// mix blends a toward b by t (0..1).
func mix(a, b rgb, t float64) rgb {
	return rgb{
		r: clamp(int(float64(a.r)*(1-t) + float64(b.r)*t + 0.5)),
		g: clamp(int(float64(a.g)*(1-t) + float64(b.g)*t + 0.5)),
		b: clamp(int(float64(a.b)*(1-t) + float64(b.b)*t + 0.5)),
	}
}

var (
	white = rgb{255, 255, 255}
	black = rgb{0, 0, 0}
)

func rgba(c rgb, a float64) string {
	return fmt.Sprintf("rgba(%d, %d, %d, %.2f)", c.r, c.g, c.b, a)
}

// derived maps the resolved --tp-* tokens to the fullstack-template's CSS
// variable vocabulary, deriving shades deterministically. tpHexOr returns the
// raw token when present, falling back to def.
func mapToTemplateVars(vars map[string]string) [][2]string {
	get := func(k, def string) string {
		if v, ok := vars[k]; ok && strings.TrimSpace(v) != "" {
			return v
		}
		return def
	}

	primaryRaw := get("--tp-primary", "#0EA5E9")
	bgRaw := get("--tp-bg", "#07030f")
	cardRaw := get("--tp-card", bgRaw)
	fgRaw := get("--tp-fg", "#FFFFFF")
	borderRaw := get("--tp-border", "#FFFFFF")
	mutedRaw := get("--tp-muted", fgRaw)

	primary, pOK := parseHex(primaryRaw)
	bg, bgOK := parseHex(bgRaw)
	card, cOK := parseHex(cardRaw)
	fg, fOK := parseHex(fgRaw)
	border, borderOK := parseHex(borderRaw)

	out := [][2]string{
		{"--primary", primaryRaw},
	}
	if pOK {
		out = append(out,
			[2]string{"--primary-light", mix(primary, white, 0.18).hex()},
			[2]string{"--primary-dark", mix(primary, black, 0.18).hex()},
			[2]string{"--primary-glow", rgba(primary, 0.25)},
		)
	}

	out = append(out, [2]string{"--bg", bgRaw})

	surface := cardRaw
	out = append(out, [2]string{"--surface", surface})
	if cOK && fOK {
		out = append(out, [2]string{"--surface-hover", mix(card, fg, 0.06).hex()})
	}
	if cOK {
		out = append(out, [2]string{"--surface-dark", mix(card, black, 0.10).hex()})
	}

	out = append(out, [2]string{"--border", borderRaw})
	if borderOK && fOK {
		out = append(out, [2]string{"--border-strong", mix(border, fg, 0.30).hex()})
	}

	out = append(out,
		[2]string{"--text-primary", fgRaw},
		[2]string{"--text-secondary", mutedRaw},
	)
	if fOK {
		out = append(out, [2]string{"--text-muted", rgba(fg, 0.45)})
	}

	if bgOK {
		out = append(out,
			[2]string{"--nav-bg", rgba(bg, 0.65)},
			[2]string{"--sidebar-bg", rgba(bg, 0.88)},
			[2]string{"--header-bg", rgba(bg, 0.50)},
		)
	}

	if accent := get("--tp-accent", ""); accent != "" {
		out = append(out, [2]string{"--accent", accent})
	}
	if radius := get("--tp-radius", ""); radius != "" {
		out = append(out, [2]string{"--radius", radius})
	}
	if font := get("--tp-font-body", ""); font != "" {
		out = append(out, [2]string{"--font-body", font})
	}
	if font := get("--tp-font-heading", ""); font != "" {
		out = append(out, [2]string{"--font-display", font})
	}

	return out
}

// RenderBrandingMarkdown produces the branding.md content. It is pure and
// deterministic: identical input yields byte-identical output.
func RenderBrandingMarkdown(in BrandingInput) string {
	var b strings.Builder

	// Machine-readable marker so the UI can restore the active selection.
	fmt.Fprintf(&b, "<!-- kampai-branding design=%s color=%s -->\n\n", in.ThemeID, in.PaletteSlug)
	fmt.Fprintf(&b, "# Brand Guidelines\n\n")
	fmt.Fprintf(&b, "**Style:** %s  \n", in.ThemeName)
	fmt.Fprintf(&b, "**Palette:** %s\n\n", in.PaletteName)

	b.WriteString("## CSS Variables\n\n")
	b.WriteString("Drop this `:root` block into your stylesheet (e.g. `frontend/css/app.css`).\n\n")
	b.WriteString("```css\n:root {\n")
	for _, kv := range mapToTemplateVars(in.Vars) {
		fmt.Fprintf(&b, "  %s: %s;\n", kv[0], kv[1])
	}
	b.WriteString("}\n```\n\n")

	return b.String()
}
