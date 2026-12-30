package pipeline_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/roshankumar0036singh/gographctx/internal/config"
	"github.com/roshankumar0036singh/gographctx/internal/pipeline"
)

func TestDiscoverFilesMixedLanguagesIgnoresAndDeterminism(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		".ggctxignore":               "*.gen.go\nignored_dir/\n!sub/keep.py\n",
		".gitignore":                 "*.tmp.js\n",
		"README.md":                  "# docs\n",
		"cmd/app/main.go":            "package main\nfunc main() {}\n",
		"internal/types.gen.go":      "package internal\n",
		"ignored_dir/skip.py":        "x = 1\n",
		"pkg/service.py":             "def run(): pass\n",
		"sub/.ggctxignore":           "secret.ts\n",
		"sub/keep.py":                "x = 2\n",
		"sub/secret.ts":              "export const k = 1;\n",
		"web/app.tsx":                "export function App() { return null; }\n",
		"web/temp.tmp.js":            "var a = 1;\n",
		"node_modules/dep/index.js":  "module.exports = {};\n",
		"crates/core/src/lib.rs":     "pub fn ping() {}\n",
		"jvm/src/com/acme/Main.java": "package com.acme; class Main {}\n",
		"scripts/run.sh":             "echo hi\n",
	}
	for rel, body := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("MkdirAll(%q) failed: %v", full, err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatalf("WriteFile(%q) failed: %v", full, err)
		}
	}

	cfg := config.DefaultConfig()
	res, err := pipeline.DiscoverFiles(context.Background(), root, cfg, nil)
	if err != nil {
		t.Fatalf("DiscoverFiles failed: %v", err)
	}

	var rels []string
	for _, f := range res.Files {
		rels = append(rels, f.RelPath)
	}

	wantRels := []string{
		"cmd/app/main.go",
		"crates/core/src/lib.rs",
		"jvm/src/com/acme/Main.java",
		"pkg/service.py",
		"sub/keep.py",
		"web/app.tsx",
	}
	if !slices.Equal(rels, wantRels) {
		t.Fatalf("discovered files = %v, want %v (stats=%+v)", rels, wantRels, res.Stats)
	}
	if res.Stats.MatchedFiles != len(wantRels) {
		t.Fatalf("MatchedFiles = %d, want %d", res.Stats.MatchedFiles, len(wantRels))
	}
	if res.Stats.IgnoredFiles < 3 || res.Stats.IgnoredDirs < 2 {
		t.Fatalf("expected ignored counts recorded, got %+v", res.Stats)
	}
	if res.Stats.UnsupportedFiles < 2 { // README.md, scripts/run.sh
		t.Fatalf("expected unsupported counts >= 2, got %+v", res.Stats)
	}
	if res.Stats.CountByLang["python"] != 2 || res.Stats.CountByLang["tsx"] != 1 {
		t.Fatalf("unexpected CountByLang: %+v", res.Stats.CountByLang)
	}

	// Verify language filtering respects cfg.Languages allow-list.
	goOnly := config.DefaultConfig()
	goOnly.Languages = []string{"go"}
	goRes, err := pipeline.DiscoverFiles(context.Background(), root, goOnly, nil)
	if err != nil {
		t.Fatalf("DiscoverFiles(goOnly) failed: %v", err)
	}
	if len(goRes.Files) != 1 || goRes.Files[0].RelPath != "cmd/app/main.go" {
		t.Fatalf("expected only cmd/app/main.go for goOnly, got %+v", goRes.Files)
	}
}

func TestDiscoverFilesSymlinkHandling(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "mod.go"), []byte("package real\n"), 0o600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	linkFile := filepath.Join(root, "alias.go")
	if err := os.Symlink(filepath.Join(realDir, "mod.go"), linkFile); err != nil {
		t.Skipf("symlinks not permitted in test environment: %v", err)
	}
	// Add a circular symlink directory to ensure cycle protection holds.
	loopDir := filepath.Join(realDir, "loop")
	if err := os.Symlink(realDir, loopDir); err != nil {
		t.Skipf("directory symlinks not permitted in test environment: %v", err)
	}

	cfg := config.DefaultConfig()
	cfg.FollowSymlinks = false
	skipRes, err := pipeline.DiscoverFiles(context.Background(), root, cfg, nil)
	if err != nil {
		t.Fatalf("DiscoverFiles(FollowSymlinks=false) failed: %v", err)
	}
	if skipRes.Stats.SymlinksSkipped != 2 {
		t.Fatalf("expected 2 symlinks skipped, got %+v", skipRes.Stats)
	}

	cfg.FollowSymlinks = true
	followRes, err := pipeline.DiscoverFiles(context.Background(), root, cfg, nil)
	if err != nil {
		t.Fatalf("DiscoverFiles(FollowSymlinks=true) failed: %v", err)
	}
	if followRes.Stats.MatchedFiles != 2 || followRes.Stats.SymlinksSkipped != 1 {
		t.Fatalf("expected 2 matched files and 1 circular loop skipped, got files=%+v stats=%+v", followRes.Files, followRes.Stats)
	}
}

func TestDiscoverFilesBrokenSymlinkSkippedGracefully(t *testing.T) {
	root := t.TempDir()
	realFile := filepath.Join(root, "real.go")
	if err := os.WriteFile(realFile, []byte("package real\n"), 0o600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	// Dangling symlink pointing to a nonexistent target.
	dangling := filepath.Join(root, "dangling.go")
	if err := os.Symlink(filepath.Join(root, "missing.go"), dangling); err != nil {
		t.Skipf("symlinks not permitted in test environment: %v", err)
	}

	cfg := config.DefaultConfig()
	cfg.FollowSymlinks = true
	res, err := pipeline.DiscoverFiles(context.Background(), root, cfg, nil)
	if err != nil {
		// A dangling symlink must not abort discovery; current impl skips it, so error = fail.
		t.Fatalf("DiscoverFiles(FollowSymlinks=true) failed on broken symlink: %v", err)
	}
	if res.Stats.SymlinksSkipped < 1 {
		t.Fatalf("expected at least 1 symlink skipped (dangling), got %+v", res.Stats)
	}
	// The dangling link must not be listed as a discovered file.
	for _, f := range res.Files {
		if f.RelPath == "dangling.go" {
			t.Fatalf("dangling symlink discovered as file: %s", f.RelPath)
		}
	}
	if len(res.Files) != 1 || res.Files[0].RelPath != "real.go" {
		t.Fatalf("expected only real.go discovered, got %+v", relPaths(res.Files))
	}
}

func TestDiscoverFilesSymlinkCycleDoesNotHang(t *testing.T) {
	root := t.TempDir()
	dirA := filepath.Join(root, "a")
	dirB := filepath.Join(root, "b")
	for _, d := range []string{dirA, dirB} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("MkdirAll failed: %v", err)
		}
	}
	if err := os.WriteFile(filepath.Join(dirA, "mod.go"), []byte("package a\n"), 0o600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	// Create a cycle: b/loop -> a, and a/loop -> b (mutual), plus self-loop a/self -> a.
	mk := func(oldname, newname string) {
		if err := os.Symlink(oldname, newname); err != nil {
			t.Skipf("symlinks not permitted in test environment: %v", err)
		}
	}
	mk(dirA, filepath.Join(dirB, "loop"))
	mk(dirB, filepath.Join(dirA, "loop"))
	mk(dirA, filepath.Join(dirA, "self"))

	cfg := config.DefaultConfig()
	cfg.FollowSymlinks = true

	done := make(chan struct{})
	var res *pipeline.DiscoveryResult
	var err error
	go func() {
		res, err = pipeline.DiscoverFiles(context.Background(), root, cfg, nil)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("DiscoverFiles hung on symlink cycle")
	}
	if err != nil {
		t.Fatalf("DiscoverFiles failed on symlink cycle: %v", err)
	}
	// Must terminate and skip the cycle directories; only real .go files counted.
	for _, f := range res.Files {
		if !strings.HasSuffix(f.RelPath, ".go") {
			t.Fatalf("unexpected non-go file discovered: %s", f.RelPath)
		}
	}
	// The cycle symlinks should be skipped, not traversed infinitely.
	if res.Stats.SymlinksSkipped < 3 {
		t.Fatalf("expected >=3 cycle/self symlinks skipped, got %+v", res.Stats)
	}
}

func TestDiscoverFilesUnreadableFileDoesNotCrash(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission semantics differ when running as root")
	}
	root := t.TempDir()
	unreadable := filepath.Join(root, "secret.go")
	if err := os.WriteFile(unreadable, []byte("package secret\n"), 0o600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	if err := os.Chmod(unreadable, 0o000); err != nil {
		t.Fatalf("chmod failed: %v", err)
	}
	defer func() { _ = os.Chmod(unreadable, 0o600) }()

	cfg := config.DefaultConfig()
	// Discovery stats files via stat (not content read), so an unreadable file
	// should still be discovered but must not abort the scan.
	res, err := pipeline.DiscoverFiles(context.Background(), root, cfg, nil)
	if err != nil {
		t.Fatalf("DiscoverFiles failed on unreadable file: %v", err)
	}
	if len(res.Files) != 1 || res.Files[0].RelPath != "secret.go" {
		t.Fatalf("expected unreadable file still listed, got %+v", relPaths(res.Files))
	}
}

func relPaths(files []pipeline.DiscoveredFile) []string {
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.RelPath)
	}
	return out
}
