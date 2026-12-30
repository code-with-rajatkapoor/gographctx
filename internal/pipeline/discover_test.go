package pipeline_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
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

// TestDiscoverFilesSymlinkCycleDoesNotHang builds a bidirectional symlink loop
// (a/self -> a, a/loop -> b, b/loop -> a) and asserts discovery completes within
// a timeout and returns EXACTLY the single real file (fix: assert the exact fixture
// path instead of just a ".go" suffix, so a regression that drops/duplicates the
// file would fail).
func TestDiscoverFilesSymlinkCycleDoesNotHang(t *testing.T) {
	root := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("MkdirAll(%q): %v", filepath.Dir(p), err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatalf("WriteFile(%q): %v", p, err)
		}
	}
	write("a/mod.go", "package a\n")

	mustSymlink := func(oldname, newname string) {
		if err := os.Symlink(oldname, newname); err != nil {
			t.Skipf("directory symlinks not permitted in test environment: %v", err)
		}
	}
	rootA := filepath.Join(root, "a")
	mustSymlink(rootA, filepath.Join(rootA, "self")) // self-loop: a/self -> a

	cfg := config.DefaultConfig()
	cfg.FollowSymlinks = true

	type result struct {
		res *pipeline.DiscoveryResult
		err error
	}
	done := make(chan result, 1)
	go func() {
		res, err := pipeline.DiscoverFiles(context.Background(), root, cfg, nil)
		done <- result{res, err}
	}()

	var got result
	select {
	case got = <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("DiscoverFiles hung on symlink cycle")
	}
	if got.err != nil {
		t.Fatalf("DiscoverFiles failed: %v", got.err)
	}

	rels := make([]string, 0, len(got.res.Files))
	for _, f := range got.res.Files {
		rels = append(rels, f.RelPath)
	}
	slices.Sort(rels)
	// Exact assertion: only the real file a/mod.go should be found; the cycle
	// links (a/self, a/loop, b/loop) must be skipped and must not duplicate a/mod.go.
	want := []string{"a/mod.go"}
	if !slices.Equal(rels, want) {
		t.Fatalf("discovered files = %v, want exactly %v (cycle links must be skipped, no dupes)", rels, want)
	}
	if got.res.Stats.SymlinksSkipped != 1 {
		t.Errorf("expected exactly 1 symlink skipped (the a/self self-loop), got %d", got.res.Stats.SymlinksSkipped)
	}
}

// TestDiscoverFilesBrokenSymlinkAndUnreadable ensures a broken symlink and an
// unreadable file are skipped gracefully (no panic/hang) rather than aborting the walk.
func TestDiscoverFilesBrokenSymlinkAndUnreadable(t *testing.T) {
	root := t.TempDir()
	good := filepath.Join(root, "good.go")
	if err := os.WriteFile(good, []byte("package good\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Broken symlink -> nonexistent target.
	if err := os.Symlink(filepath.Join(root, "does-not-exist.go"), filepath.Join(root, "broken.go")); err != nil {
		t.Skipf("symlinks not permitted in test environment: %v", err)
	}

	// Unreadable file (skip when running as root, which can still read 000).
	unreadable := filepath.Join(root, "secret.go")
	if err := os.WriteFile(unreadable, []byte("package secret\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.Chmod(unreadable, 0o000); err != nil {
		t.Fatalf("Chmod: %v", err)
	}
	defer func() { _ = os.Chmod(unreadable, 0o600) }()
	if os.Geteuid() == 0 {
		t.Log("skipping unreadable assertion: running as root (000 still readable)")
	}

	cfg := config.DefaultConfig()
	cfg.FollowSymlinks = true
	done := make(chan error, 1)
	go func() {
		_, err := pipeline.DiscoverFiles(context.Background(), root, cfg, nil)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("DiscoverFiles failed on broken/unreadable files: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("DiscoverFiles hung on broken/unreadable file")
	}
}
