package video

import (
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func nowNano() int64 { return time.Now().UnixNano() }

// candidate font paths tried when VIDEO_FONT_FILE is unset.
var fontCandidates = []string{
	"/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf", // debian/ubuntu
	"/usr/share/fonts/dejavu/DejaVuSans-Bold.ttf",          // alpine font-dejavu
	"/Library/Fonts/Arial.ttf",                             // macOS
	"/System/Library/Fonts/Supplemental/Arial.ttf",         // macOS
}

func resolveFont() (string, error) {
	if f := os.Getenv("VIDEO_FONT_FILE"); f != "" {
		if _, err := os.Stat(f); err == nil {
			return f, nil
		}
	}
	for _, f := range fontCandidates {
		if _, err := os.Stat(f); err == nil {
			return f, nil
		}
	}
	return "", fmt.Errorf("no usable font found; set VIDEO_FONT_FILE")
}

// musicDir is where bundled royalty-free tracks live.
func musicDir() string {
	if d := os.Getenv("VIDEO_MUSIC_DIR"); d != "" {
		return d
	}
	return "assets/music"
}

// pickLocalMusic returns a track path from assets/music (legacy local fallback
// when no bucket-based track was selected).
func pickLocalMusic(name string) string {
	dir := musicDir()
	if name != "" {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var tracks []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".mp3", ".m4a", ".aac", ".wav", ".ogg":
			tracks = append(tracks, filepath.Join(dir, e.Name()))
		}
	}
	if len(tracks) == 0 {
		return ""
	}
	return tracks[rand.Intn(len(tracks))]
}

// ensureDrawtext verifies the local ffmpeg was built with the drawtext filter
// (requires libfreetype). Without it text overlays are impossible.
func ensureDrawtext() error {
	out, err := exec.Command("ffmpeg", "-hide_banner", "-filters").CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg not runnable: %w", err)
	}
	if !strings.Contains(string(out), "drawtext") {
		return fmt.Errorf("ffmpeg is missing the 'drawtext' filter (built without libfreetype) — reinstall ffmpeg with freetype support, e.g. `brew reinstall ffmpeg`")
	}
	return nil
}

// Render produces an mp4 at outputPath from the spec. If musicPath is empty
// the worker mixes nothing; otherwise the file is mixed in at low volume.
// Use RenderWithMusic from cmd/video-editor when you want bucket-based music.
func Render(spec RenderSpec, outputPath string) error {
	return RenderWithMusic(spec, outputPath, "")
}

// RenderWithMusic is the real entrypoint — you pass the local music file path
// (already downloaded), or "" for silent.
func RenderWithMusic(spec RenderSpec, outputPath, musicPath string) error {
	if err := ensureDrawtext(); err != nil {
		return err
	}

	font, err := resolveFont()
	if err != nil {
		return err
	}

	if spec.Width == 0 {
		spec.Width = 1080
	}
	if spec.Height == 0 {
		spec.Height = 1920
	}
	if spec.SceneSeconds <= 0 {
		spec.SceneSeconds = 2.5
	}
	if spec.OutroSeconds <= 0 {
		spec.OutroSeconds = 3.0
	}

	workDir, err := os.MkdirTemp("", "render-*")
	if err != nil {
		return fmt.Errorf("create work dir: %w", err)
	}
	defer os.RemoveAll(workDir)

	renderer, rerr := NewRenderer(workDir)
	if rerr != nil {
		return fmt.Errorf("init renderer: %w", rerr)
	}

	var segments []string
	var durations []float64
	var lastRaw string

	// Intro card (optional, AI-toggled) goes first.
	if spec.Intro != nil && spec.Intro.Enabled && renderer.Available() && strings.TrimSpace(spec.Intro.Hook) != "" {
		introSec := spec.Intro.Seconds
		if introSec <= 0 {
			introSec = 2.2
		}
		introPath := filepath.Join(workDir, "intro.mp4")
		if err := renderIntroScene(renderer, *spec.Intro, spec, workDir, introPath, introSec); err == nil {
			segments = append(segments, introPath)
			durations = append(durations, introSec)
		}
	}

	for i, scene := range spec.Scenes {
		segPath := filepath.Join(workDir, fmt.Sprintf("seg%d.mp4", i))
		kind := strings.ToLower(strings.TrimSpace(scene.Kind))
		if kind == "" {
			kind = "stock"
		}

		switch kind {
		case "stock":
			link, err := SearchPortraitVideo(scene.SearchQuery)
			if err != nil {
				continue
			}
			rawPath := filepath.Join(workDir, fmt.Sprintf("raw%d.mp4", i))
			if err := download(link, rawPath); err != nil {
				continue
			}
			lastRaw = rawPath
			if err := renderStockScene(renderer, spec, scene, font, rawPath, segPath, workDir, i); err != nil {
				log.Printf("[render] stock scene %d failed, skipping: %v", i, err)
				continue
			}
		case "big_number", "chapter", "comparison", "roadmap":
			if !renderer.Available() {
				continue
			}
			if err := renderHTMLScene(renderer, spec, scene, kind, segPath); err != nil {
				log.Printf("[render] %s scene %d failed, skipping: %v", kind, i, err)
				continue
			}
		case "split_screen":
			if err := renderSplitScreen(renderer, spec, scene, segPath, workDir, i); err != nil {
				log.Printf("[render] split_screen scene %d failed, skipping: %v", i, err)
				continue
			}
		case "mvp_mockup":
			if !renderer.Available() || spec.MVPURL == "" {
				continue
			}
			if err := renderMockupScene(renderer, spec, scene, segPath, workDir, i); err != nil {
				log.Printf("[render] mvp_mockup scene %d failed, skipping: %v", i, err)
				continue
			}
		default:
			continue
		}
		segments = append(segments, segPath)
		durations = append(durations, spec.SceneSeconds)
	}

	if len(segments) == 0 {
		return fmt.Errorf("no scene footage could be fetched")
	}

	// Outro: HTML-rendered branded end card if possible, with fallbacks.
	outroPath := filepath.Join(workDir, "outro.mp4")
	cardPNG := filepath.Join(workDir, "endcard.png")
	cardErr := renderEndCardPNG(spec.Outro, spec.Width, spec.Height, workDir, cardPNG)

	switch {
	case cardErr == nil && lastRaw != "":
		if err := encodeOutroWithCard(lastRaw, cardPNG, outroPath, spec); err != nil {
			return fmt.Errorf("encode outro (card+clip): %w", err)
		}
	case cardErr == nil:
		// No stock footage was used — render the PNG over a solid color.
		if err := encodeStaticImageSegment(cardPNG, outroPath, spec.OutroSeconds, spec); err != nil {
			return fmt.Errorf("encode outro (card only): %w", err)
		}
	case lastRaw != "":
		// Chromium missing or template failed — old drawtext outro.
		outroVF := outroFilter(spec, font, workDir)
		if err := encodeSegment(lastRaw, outroPath, outroVF, spec.OutroSeconds); err != nil {
			return fmt.Errorf("encode outro (drawtext): %w", err)
		}
	default:
		// Truly nothing — skip the outro rather than failing the whole render.
		outroPath = ""
	}
	if outroPath != "" {
		segments = append(segments, outroPath)
		durations = append(durations, spec.OutroSeconds)
	}
	// Assemble: either hard cuts (concat) or xfade crossfades (AI-chosen).
	concatPath := filepath.Join(workDir, "concat.mp4")
	if err := assembleScenes(segments, durations, concatPath, workDir, spec.Effects); err != nil {
		return fmt.Errorf("assemble: %w", err)
	}

	// Composition: optional full-video brand frame overlay (AI-toggled).
	if spec.Composition != nil && spec.Composition.BrandFrame && renderer.Available() {
		framedPath := filepath.Join(workDir, "framed.mp4")
		framePNG := filepath.Join(workDir, "brand_frame.png")
		frameData := map[string]any{"W": spec.Width, "H": spec.Height, "Brand": brandOrDefault(spec.Outro.BrandColor), "Badge": spec.Composition.Badge}
		if err := renderer.RenderToPNG("brand_frame", frameData, spec.Width, spec.Height, framePNG); err == nil {
			if err := overlayFullVideo(concatPath, framePNG, framedPath); err == nil {
				concatPath = framedPath
			}
		}
	}

	// Music: prefer the provided path, fall back to a local bundled track.
	music := musicPath
	if music == "" {
		music = pickLocalMusic(spec.Music)
	}
	if music == "" {
		return moveFile(concatPath, outputPath)
	}
	return muxMusic(concatPath, music, outputPath)
}

func download(url, dest string) error {
	client := &http.Client{Timeout: 3 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: status %d", url, resp.StatusCode)
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, resp.Body)
	return err
}

// sceneFilter builds the -vf chain for a scene: fill-crop to target, then
// centered, word-wrapped text drawn via per-line textfiles (no escaping pain).
func sceneFilter(spec RenderSpec, font, text, workDir string, idx int) string {
	base := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,setsar=1,fps=30",
		spec.Width, spec.Height, spec.Width, spec.Height)

	lines := wrapText(text, 18)
	fontSize := 64
	lineHeight := int(float64(fontSize) * 1.4)
	startY := spec.Height/2 - (len(lines)*lineHeight)/2

	draws := buildLineDraws(lines, font, fontSize, startY, lineHeight, workDir, fmt.Sprintf("s%d", idx))
	if draws == "" {
		return base
	}
	return base + "," + draws
}

// outroFilter blurs the clip and stacks company name, catchphrase and link.
func outroFilter(spec RenderSpec, font, workDir string) string {
	base := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,setsar=1,fps=30,boxblur=20:1",
		spec.Width, spec.Height, spec.Width, spec.Height)

	var draws []string
	if spec.Outro.CompanyName != "" {
		draws = append(draws, lineDraw(wrapText(spec.Outro.CompanyName, 16), font, 96, int(float64(spec.Height)*0.33), 125, workDir, "oname"))
	}
	if spec.Outro.Catchphrase != "" {
		draws = append(draws, lineDraw(wrapText(spec.Outro.Catchphrase, 22), font, 52, int(float64(spec.Height)*0.50), 68, workDir, "ophrase"))
	}
	if spec.Outro.Link != "" {
		draws = append(draws, lineDraw([]string{spec.Outro.Link}, font, 38, int(float64(spec.Height)*0.62), 50, workDir, "olink"))
	}

	// Small "Powered by kampai.dev" mark in the bottom-right corner.
	powered := cornerDraw("Powered by kampai.dev", font, 24, workDir, "powered")
	if powered != "" {
		draws = append(draws, powered)
	}

	joined := strings.Join(filterEmpty(draws), ",")
	if joined == "" {
		return base
	}
	return base + "," + joined
}

// cornerDraw places a single short string in the bottom-right with subtle padding.
func cornerDraw(text, font string, fontSize int, workDir, tag string) string {
	tf := filepath.Join(workDir, fmt.Sprintf("txt_%s.txt", tag))
	if err := os.WriteFile(tf, []byte(text), 0o644); err != nil {
		return ""
	}
	return fmt.Sprintf(
		"drawtext=fontfile=%s:textfile=%s:fontsize=%d:fontcolor=white@0.7:borderw=2:bordercolor=black@0.6:x=w-text_w-24:y=h-text_h-24",
		font, tf, fontSize)
}

func filterEmpty(in []string) []string {
	var out []string
	for _, s := range in {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// buildLineDraws writes each line to its own textfile and returns a comma-joined
// set of centered drawtext filters.
func buildLineDraws(lines []string, font string, fontSize, startY, lineHeight int, workDir, tag string) string {
	return lineDrawAt(lines, font, fontSize, startY, lineHeight, workDir, tag)
}

// lineDraw centers a block of lines around startY.
func lineDraw(lines []string, font string, fontSize, startY, lineHeight int, workDir, tag string) string {
	// Re-center the block so startY is its middle.
	top := startY - (len(lines)*lineHeight)/2
	return lineDrawAt(lines, font, fontSize, top, lineHeight, workDir, tag)
}

func lineDrawAt(lines []string, font string, fontSize, topY, lineHeight int, workDir, tag string) string {
	var parts []string
	for i, ln := range lines {
		if strings.TrimSpace(ln) == "" {
			continue
		}
		tf := filepath.Join(workDir, fmt.Sprintf("txt_%s_%d.txt", tag, i))
		if err := os.WriteFile(tf, []byte(ln), 0o644); err != nil {
			continue
		}
		y := topY + i*lineHeight
		parts = append(parts, fmt.Sprintf(
			"drawtext=fontfile=%s:textfile=%s:fontsize=%d:fontcolor=white:borderw=4:bordercolor=black@0.85:x=(w-text_w)/2:y=%d",
			font, tf, fontSize, y))
	}
	return strings.Join(parts, ",")
}

func brandOrDefault(b string) string {
	if b == "" {
		return "#FF7828"
	}
	return b
}

// renderStockScene encodes a stock (Pexels) scene. If the AI attached an
// HTML overlay (caption pill or stat card) we composite it on top; otherwise
// we fall back to drawtext so behaviour is consistent with older specs.
func renderStockScene(r *Renderer, spec RenderSpec, scene Scene, font, rawPath, outPath, workDir string, idx int) error {
	overlayPNG := ""

	// Caption pill comes either from an explicit overlay or implicitly from scene.Text
	// when chromium is available — strictly an upgrade over drawtext.
	if r.Available() {
		if scene.Overlay != nil {
			overlayPNG = renderSceneOverlay(r, spec, scene.Overlay, workDir, idx)
		}
		if overlayPNG == "" && scene.Text != "" {
			overlayPNG = renderCaptionPill(r, spec, scene.Text, workDir, idx)
		}
	}

	if overlayPNG != "" {
		return encodeStockSceneWithOverlay(rawPath, overlayPNG, outPath, spec)
	}
	// Fallback: drawtext path (used when chromium isn't around).
	vf := sceneFilter(spec, font, scene.Text, workDir, idx)
	return encodeSegment(rawPath, outPath, vf, spec.SceneSeconds)
}

// renderSceneOverlay dispatches an overlay struct to the right template.
// Returns the path to the rendered PNG, or "" if it couldn't be produced.
func renderSceneOverlay(r *Renderer, spec RenderSpec, ov *SceneOverlay, workDir string, idx int) string {
	brand := brandOrDefault(spec.Outro.BrandColor)
	png := filepath.Join(workDir, fmt.Sprintf("ov%d_%s.png", idx, ov.Kind))
	data := map[string]any{"W": spec.Width, "H": spec.Height, "Brand": brand}

	switch strings.ToLower(ov.Kind) {
	case "stat_card":
		data["Value"] = ov.Value
		data["Label"] = ov.Label
	case "caption_pill":
		if ov.Text == "" {
			return ""
		}
		data["Text"] = ov.Text
	case "stamp":
		if ov.Text == "" {
			return ""
		}
		data["Text"] = ov.Text
	case "lower_third":
		if ov.Name == "" {
			return ""
		}
		data["Name"] = ov.Name
		data["Handle"] = ov.Handle
	case "tag_pill":
		if ov.Text == "" {
			return ""
		}
		data["Text"] = ov.Text
	default:
		return ""
	}

	if err := r.RenderToPNG(strings.ToLower(ov.Kind), data, spec.Width, spec.Height, png); err != nil {
		log.Printf("[render] overlay %s failed: %v", ov.Kind, err)
		return ""
	}
	return png
}

func renderCaptionPill(r *Renderer, spec RenderSpec, text, workDir string, idx int) string {
	png := filepath.Join(workDir, fmt.Sprintf("pill%d.png", idx))
	data := map[string]any{"W": spec.Width, "H": spec.Height, "Text": text}
	if err := r.RenderToPNG("caption_pill", data, spec.Width, spec.Height, png); err != nil {
		return ""
	}
	return png
}

// encodeStockSceneWithOverlay scales/crops the Pexels clip to the target
// frame and composites the overlay PNG on top.
func encodeStockSceneWithOverlay(clipPath, overlayPath, outPath string, spec RenderSpec) error {
	filter := fmt.Sprintf(
		"[0:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,setsar=1,fps=30[bg];[bg][1:v]overlay=0:0:format=auto[v]",
		spec.Width, spec.Height, spec.Width, spec.Height)
	args := []string{
		"-y",
		"-i", clipPath,
		"-loop", "1", "-t", fmt.Sprintf("%.2f", spec.SceneSeconds), "-i", overlayPath,
		"-filter_complex", filter,
		"-map", "[v]",
		"-t", fmt.Sprintf("%.2f", spec.SceneSeconds),
		"-an",
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-r", "30",
		outPath,
	}
	return runFFmpeg(args)
}

// renderHTMLScene renders a full-frame HTML scene (big_number / chapter /
// comparison / roadmap) to a PNG and turns it into a video segment.
func renderHTMLScene(r *Renderer, spec RenderSpec, scene Scene, kind, outPath string) error {
	png := filepath.Join(filepath.Dir(outPath), kind+"-"+randTag()+".png")
	data := map[string]any{
		"W": spec.Width, "H": spec.Height,
		"Brand":       brandOrDefault(spec.Outro.BrandColor),
		"Value":       scene.Value,
		"Caption":     scene.Caption,
		"Num":         scene.Num,
		"Title":       scene.Title,
		"Sub":         scene.Sub,
		"BeforeLabel": scene.BeforeLabel,
		"BeforeValue": scene.BeforeValue,
		"AfterLabel":  scene.AfterLabel,
		"AfterValue":  scene.AfterValue,
		"Items":       scene.Items,
	}
	if err := r.RenderToPNG(kind, data, spec.Width, spec.Height, png); err != nil {
		return err
	}
	return encodeStaticImageSegment(png, outPath, spec.SceneSeconds, spec)
}

// renderSplitScreen downloads two Pexels clips and vstacks them at half-height
// each, optionally adding a text pill on top and bottom.
func renderSplitScreen(r *Renderer, spec RenderSpec, scene Scene, outPath, workDir string, idx int) error {
	if scene.TopQuery == "" || scene.BottomQuery == "" {
		return fmt.Errorf("split_screen requires both top_query and bottom_query")
	}
	topLink, err := SearchPortraitVideo(scene.TopQuery)
	if err != nil {
		return fmt.Errorf("pexels top: %w", err)
	}
	botLink, err := SearchPortraitVideo(scene.BottomQuery)
	if err != nil {
		return fmt.Errorf("pexels bottom: %w", err)
	}
	topRaw := filepath.Join(workDir, fmt.Sprintf("ss%d_top.mp4", idx))
	botRaw := filepath.Join(workDir, fmt.Sprintf("ss%d_bot.mp4", idx))
	if err := download(topLink, topRaw); err != nil {
		return err
	}
	if err := download(botLink, botRaw); err != nil {
		return err
	}

	halfH := spec.Height / 2
	stacked := filepath.Join(workDir, fmt.Sprintf("ss%d_stack.mp4", idx))
	filter := fmt.Sprintf(
		"[0:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,setsar=1,fps=30[t];[1:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,setsar=1,fps=30[b];[t][b]vstack=inputs=2[v]",
		spec.Width, halfH, spec.Width, halfH,
		spec.Width, halfH, spec.Width, halfH,
	)
	args := []string{
		"-y",
		"-i", topRaw, "-i", botRaw,
		"-filter_complex", filter,
		"-map", "[v]",
		"-t", fmt.Sprintf("%.2f", spec.SceneSeconds),
		"-an",
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-r", "30",
		stacked,
	}
	if err := runFFmpeg(args); err != nil {
		return err
	}

	// Optional text pills via HTML.
	if r.Available() && (scene.TopText != "" || scene.BottomText != "") {
		labelPNG := filepath.Join(workDir, fmt.Sprintf("ss%d_labels.png", idx))
		data := map[string]any{"W": spec.Width, "H": spec.Height, "Top": scene.TopText, "Bottom": scene.BottomText}
		if err := r.RenderToPNG("split_labels", data, spec.Width, spec.Height, labelPNG); err == nil {
			return encodeStockSceneWithOverlay(stacked, labelPNG, outPath, spec)
		}
	}
	// No labels — just move the stacked clip in.
	return moveFile(stacked, outPath)
}

// renderMockupScene screenshots the live MVP URL, embeds it into the phone
// or browser mockup template, and turns the result into a video segment.
func renderMockupScene(r *Renderer, spec RenderSpec, scene Scene, outPath, workDir string, idx int) error {
	shotPath := filepath.Join(workDir, fmt.Sprintf("mvp%d.png", idx))
	// Phone screen aspect: render the source at portrait to get good cropping.
	if err := r.ScreenshotURL(spec.MVPURL, 720, 1280, 800, shotPath); err != nil {
		return err
	}
	dataURI, err := PNGAsDataURI(shotPath)
	if err != nil {
		return err
	}
	frame := strings.ToLower(scene.Frame)
	tmpl := "phone_mockup"
	if frame == "browser" {
		tmpl = "browser_mockup"
	}
	scenePNG := filepath.Join(workDir, fmt.Sprintf("mockup%d.png", idx))
	data := map[string]any{
		"W": spec.Width, "H": spec.Height,
		"Caption":           scene.Caption,
		"Url":               spec.MVPURL,
		"ScreenshotDataURI": dataURI,
	}
	if err := r.RenderToPNG(tmpl, data, spec.Width, spec.Height, scenePNG); err != nil {
		return err
	}
	return encodeStaticImageSegment(scenePNG, outPath, spec.SceneSeconds, spec)
}

// renderIntroScene produces the optional opening card.
func renderIntroScene(r *Renderer, intro IntroScene, spec RenderSpec, workDir, outPath string, seconds float64) error {
	png := filepath.Join(workDir, "intro.png")
	data := map[string]any{
		"W": spec.Width, "H": spec.Height,
		"Brand":       brandOrDefault(spec.Outro.BrandColor),
		"CompanyName": spec.Outro.CompanyName,
		"Hook":        intro.Hook,
		"Day":         intro.Day,
	}
	if err := r.RenderToPNG("intro", data, spec.Width, spec.Height, png); err != nil {
		return err
	}
	return encodeStaticImageSegment(png, outPath, seconds, spec)
}

// encodeStaticImageSegment turns a single PNG into a video segment of the
// given duration with the same codec settings as Pexels scenes so xfade
// can crossfade between any two segment types without timing artefacts.
// -framerate 30 on the looped image input is critical — without it the
// resulting segment can collapse to ~1 frame under xfade.
func encodeStaticImageSegment(pngPath, outPath string, seconds float64, spec RenderSpec) error {
	args := []string{
		"-y",
		"-framerate", "30",
		"-loop", "1",
		"-t", fmt.Sprintf("%.2f", seconds),
		"-i", pngPath,
		"-an",
		"-vf", fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:color=black,setsar=1,fps=30",
			spec.Width, spec.Height, spec.Width, spec.Height),
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-r", "30",
		"-t", fmt.Sprintf("%.2f", seconds),
		outPath,
	}
	return runFFmpeg(args)
}

// overlayFullVideo composites a full-frame PNG over an entire video stream.
func overlayFullVideo(videoPath, overlayPNG, outPath string) error {
	args := []string{
		"-y",
		"-i", videoPath,
		"-i", overlayPNG,
		"-filter_complex", "[0:v][1:v]overlay=0:0:format=auto[v]",
		"-map", "[v]", "-map", "0:a?",
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-r", "30",
		"-c:a", "copy",
		outPath,
	}
	return runFFmpeg(args)
}

// encodeOutroWithCard composites the HTML-rendered end card PNG onto the
// blurred last clip and bounds the segment to spec.OutroSeconds.
func encodeOutroWithCard(clipPath, cardPath, output string, spec RenderSpec) error {
	filter := fmt.Sprintf(
		"[0:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,setsar=1,fps=30,boxblur=22:1[bg];[bg][1:v]overlay=0:0:format=auto[v]",
		spec.Width, spec.Height, spec.Width, spec.Height)

	args := []string{
		"-y",
		"-i", clipPath,
		"-loop", "1", "-t", fmt.Sprintf("%.2f", spec.OutroSeconds), "-i", cardPath,
		"-filter_complex", filter,
		"-map", "[v]",
		"-t", fmt.Sprintf("%.2f", spec.OutroSeconds),
		"-an",
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-r", "30",
		output,
	}
	return runFFmpeg(args)
}

func encodeSegment(input, output, vf string, seconds float64) error {
	args := []string{
		"-y", "-i", input,
		"-t", fmt.Sprintf("%.2f", seconds),
		"-vf", vf,
		"-an",
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p",
		"-r", "30",
		output,
	}
	return runFFmpeg(args)
}

// assembleScenes joins segments either by hard cut (concat demuxer) or by
// xfade crossfade when the AI chose effects.transitions == "xfade".
func assembleScenes(segments []string, durations []float64, output, workDir string, effects *Effects) error {
	if effects == nil || strings.ToLower(effects.Transitions) != "xfade" || len(segments) < 2 {
		return concat(segments, output, workDir)
	}

	dur := 0.5
	if effects.TransitionMs > 0 {
		dur = float64(effects.TransitionMs) / 1000.0
	}
	kind := effects.TransitionKind
	if kind == "" {
		kind = "fade"
	}

	var fc strings.Builder
	cumulative := durations[0]
	prevLabel := "[0:v]"
	for i := 1; i < len(segments); i++ {
		offset := cumulative - dur
		outLabel := fmt.Sprintf("[v%d]", i)
		if i == len(segments)-1 {
			outLabel = "[v]"
		}
		fc.WriteString(fmt.Sprintf("%s[%d:v]xfade=transition=%s:duration=%.2f:offset=%.2f%s;",
			prevLabel, i, kind, dur, offset, outLabel))
		prevLabel = outLabel
		cumulative += durations[i] - dur
	}
	filter := strings.TrimSuffix(fc.String(), ";")

	args := []string{"-y"}
	for _, s := range segments {
		args = append(args, "-i", s)
	}
	args = append(args,
		"-filter_complex", filter,
		"-map", "[v]",
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-r", "30",
		output,
	)
	return runFFmpeg(args)
}

func concat(segments []string, output, workDir string) error {
	listPath := filepath.Join(workDir, "list.txt")
	var b strings.Builder
	for _, s := range segments {
		b.WriteString("file '" + s + "'\n")
	}
	if err := os.WriteFile(listPath, []byte(b.String()), 0o644); err != nil {
		return err
	}
	return runFFmpeg([]string{"-y", "-f", "concat", "-safe", "0", "-i", listPath, "-c", "copy", output})
}

func muxMusic(videoPath, musicPath, output string) error {
	args := []string{
		"-y",
		"-i", videoPath,
		"-stream_loop", "-1", "-i", musicPath,
		"-filter_complex", "[1:a]volume=0.25[a]",
		"-map", "0:v", "-map", "[a]",
		"-shortest",
		"-c:v", "copy", "-c:a", "aac", "-b:a", "128k",
		output,
	}
	return runFFmpeg(args)
}

func runFFmpeg(args []string) error {
	cmd := exec.Command("ffmpeg", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg failed: %w\n%s", err, truncate(string(out), 1000))
	}
	return nil
}

func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	// Cross-device fallback.
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// wrapText word-wraps into lines of at most maxChars characters.
func wrapText(text string, maxChars int) []string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil
	}
	var lines []string
	cur := ""
	for _, w := range words {
		if cur == "" {
			cur = w
		} else if len(cur)+1+len(w) <= maxChars {
			cur += " " + w
		} else {
			lines = append(lines, cur)
			cur = w
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}
