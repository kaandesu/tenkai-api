package projects

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsJunkPath(t *testing.T) {
	junk := []string{
		"node_modules/react/index.js",
		"app/node_modules/x.js",
		".git/config",
		".DS_Store",
		"src/.DS_Store",
		"__pycache__/mod.pyc",
		"",
	}
	for _, p := range junk {
		if !IsJunkPath(p) {
			t.Errorf("expected %q to be junk", p)
		}
	}
	keep := []string{
		"index.html",
		"dist/index.html", // build output is the payload — keep it
		"build/static/js/main.js",
		"out/index.html",
		"src/app.tsx",
		"package.json",
	}
	for _, p := range keep {
		if IsJunkPath(p) {
			t.Errorf("expected %q to be kept", p)
		}
	}
}

func TestFilterUploadFiles(t *testing.T) {
	files := []UploadFile{
		{Path: "index.html", Content: []byte("<html></html>")},
		{Path: "node_modules/x.js", Content: []byte("junk")},
		{Path: ".DS_Store", Content: []byte("junk")},
	}
	out, err := FilterUploadFiles(files)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out) != 1 || out[0].Path != "index.html" {
		t.Fatalf("expected only index.html, got %+v", out)
	}

	if _, err := FilterUploadFiles([]UploadFile{{Path: "node_modules/x", Content: []byte("a")}}); err == nil {
		t.Error("expected error for empty post-filter payload")
	}
}

func TestDetectProjectKind(t *testing.T) {
	staticDir := t.TempDir()
	mustWrite(t, filepath.Join(staticDir, "index.html"), "<html></html>")
	mustWrite(t, filepath.Join(staticDir, "assets/app.js"), "console.log(1)")
	if got := detectProjectKind(staticDir); got != "static" {
		t.Errorf("static dir: got %q want static", got)
	}

	srcDir := t.TempDir()
	mustWrite(t, filepath.Join(srcDir, "package.json"), `{"name":"x"}`)
	mustWrite(t, filepath.Join(srcDir, "index.html"), "<html></html>")
	if got := detectProjectKind(srcDir); got != "source" {
		t.Errorf("source dir: got %q want source", got)
	}

	goDir := t.TempDir()
	mustWrite(t, filepath.Join(goDir, "go.mod"), "module x")
	if got := detectProjectKind(goDir); got != "source" {
		t.Errorf("go dir: got %q want source", got)
	}
}

func TestWriteUploadFilesRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	err := writeUploadFiles(dir, []UploadFile{{Path: "../escape.txt", Content: []byte("x")}})
	if err != nil {
		// Cleaned to /escape.txt -> stripped to escape.txt under root, which is fine.
		t.Fatalf("unexpected error: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "escape.txt")); statErr != nil {
		t.Errorf("expected traversal path to be contained under root: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(filepath.Dir(dir), "escape.txt")); statErr == nil {
		t.Error("file escaped the staging dir")
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
