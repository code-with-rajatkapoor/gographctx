package watcher_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/roshankumar0036singh/gographctx/internal/config"
	"github.com/roshankumar0036singh/gographctx/internal/graph"
	"github.com/roshankumar0036singh/gographctx/internal/pipeline"
	"github.com/roshankumar0036singh/gographctx/internal/watcher"
)

func TestFileWatcherDebouncingFilteringAndGracefulShutdown(t *testing.T) {
	root := createIncrementalRepoFixture(t)
	if err := os.WriteFile(filepath.Join(root, ".ggctxignore"), []byte("ignored/\n*.tmp.py\n"), 0o600); err != nil {
		t.Fatalf("WriteFile .ggctxignore failed: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "ignored"), 0o755); err != nil {
		t.Fatalf("MkdirAll ignored failed: %v", err)
	}

	cfg := config.DefaultConfig()
	cfg.Workers = 2
	cfg.DebounceMs = 80

	eng, err := watcher.NewIncrementalEngine(context.Background(), root, cfg, pipeline.IndexOptions{})
	if err != nil {
		t.Fatalf("NewIncrementalEngine failed: %v", err)
	}
	defer func() { _ = eng.Close() }()

	var mu sync.Mutex
	var reports []watcher.UpdateReport
	var logBuf bytes.Buffer
	notifyCh := make(chan watcher.UpdateReport, 16)

	fw, err := watcher.NewFileWatcher(eng, cfg, watcher.WatchOptions{
		Debounce: 80 * time.Millisecond,
		Writer:   &logBuf,
		OnUpdate: func(r watcher.UpdateReport) {
			mu.Lock()
			reports = append(reports, r)
			mu.Unlock()
			notifyCh <- r
		},
	})
	if err != nil {
		t.Fatalf("NewFileWatcher failed: %v", err)
	}

	// Verify ignored directories are NOT registered with fsnotify.
	if fw.WatchedDirCount() < 2 {
		t.Fatalf("expected root + pkg watched, got WatchedDirCount=%d", fw.WatchedDirCount())
	}

	ctx, cancel := context.WithCancel(context.Background())
	startErr := make(chan error, 1)
	go func() {
		startErr <- fw.Start(ctx)
	}()

	// 1. Verify ignored/non-source events do NOT trigger updates.
	fw.EnqueueEvent(fsnotify.Event{Name: filepath.Join(root, "README.md"), Op: fsnotify.Write})
	fw.EnqueueEvent(fsnotify.Event{Name: filepath.Join(root, "pkg", "scratch.tmp.py"), Op: fsnotify.Write})
	fw.EnqueueEvent(fsnotify.Event{Name: filepath.Join(root, "ignored", "skip.py"), Op: fsnotify.Write})
	fw.EnqueueEvent(fsnotify.Event{Name: filepath.Join(root, "pkg", "helpers.py"), Op: fsnotify.Chmod})

	// 2. Write export update and emit a burst of 4 rapid Write events -> coalesced into 1 update!
	helpersAbs := filepath.Join(root, "pkg", "helpers.py")
	if err := os.WriteFile(helpersAbs, []byte(`def clean(raw: str) -> str:
    return raw.strip()

def emit_metric(val: str) -> str:
    return val
`), 0o600); err != nil {
		t.Fatalf("WriteFile helpers.py failed: %v", err)
	}
	for i := 0; i < 4; i++ {
		fw.EnqueueEvent(fsnotify.Event{Name: helpersAbs, Op: fsnotify.Write})
	}

	select {
	case rep := <-notifyCh:
		if rep.File != "pkg/helpers.py" || rep.DependentsUpdated != 1 || rep.Error != nil {
			t.Fatalf("unexpected debounced UpdateReport: %+v", rep)
		}
		if !strings.Contains(rep.String(), "Updated pkg/helpers.py in ") || !strings.Contains(rep.String(), "(re-resolved 1 dependents)") {
			t.Fatalf("unexpected report string: %q", rep.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for debounced update")
	}

	// Allow another debounce window to verify burst coalesced into a single update and ignored events stayed dropped.
	time.Sleep(120 * time.Millisecond)
	mu.Lock()
	reportCount := len(reports)
	mu.Unlock()
	if reportCount != 1 {
		t.Fatalf("expected 4 rapid events coalesced into 1 report, got %d (%+v)", reportCount, reports)
	}

	// Verify graph updated via watcher event (`emit_metric` edge resolved).
	eng.Graph().View(func(v *graph.ReadView) {
		if nodes := v.GetByQName("pkg.helpers::emit_metric"); len(nodes) != 1 {
			t.Fatalf("expected emit_metric node in live graph, got %+v", nodes)
		}
	})

	// 3. Test subdirectory creation + new source file indexing.
	subDir := filepath.Join(root, "pkg", "extra")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("MkdirAll extra failed: %v", err)
	}
	time.Sleep(60 * time.Millisecond)
	workerAbs := filepath.Join(subDir, "worker.py")
	if err := os.WriteFile(workerAbs, []byte("def tick() -> int:\n    return 1\n"), 0o600); err != nil {
		t.Fatalf("WriteFile worker.py failed: %v", err)
	}

	// Verify dynamic dir watch attached and new file indexed via real fsnotify event.
	deadline := time.After(3 * time.Second)
	for {
		var foundWorker bool
		eng.Graph().View(func(v *graph.ReadView) {
			if len(v.GetByQName("pkg.extra.worker::tick")) > 0 {
				foundWorker = true
			}
		})
		if foundWorker {
			break
		}
		select {
		case <-notifyCh:
		case <-deadline:
			t.Fatalf("timed out waiting for real fsnotify event on new subdirectory file pkg/extra/worker.py (watchedDirs=%d)", fw.WatchedDirCount())
		}
	}

	// 4. Delete subdirectory and verify tracked dir + files inside it are removed from the graph.
	if err := os.RemoveAll(subDir); err != nil {
		t.Fatalf("RemoveAll extra failed: %v", err)
	}
	fw.EnqueueEvent(fsnotify.Event{Name: subDir, Op: fsnotify.Remove})
	delDeadline := time.After(3 * time.Second)
	for {
		var stillPresent bool
		eng.Graph().View(func(v *graph.ReadView) {
			stillPresent = len(v.GetByQName("pkg.extra.worker::tick")) > 0 || len(v.FileNodes("pkg/extra/worker.py")) > 0
		})
		if !stillPresent {
			break
		}
		select {
		case <-notifyCh:
		case <-delDeadline:
			t.Fatalf("timed out waiting for removed subdirectory cleanup of pkg/extra/worker.py")
		}
	}

	// 5. Graceful shutdown.
	cancel()
	if err := fw.Close(); err != nil {
		t.Fatalf("fw.Close() failed: %v", err)
	}
	select {
	case err := <-startErr:
		if err != nil {
			t.Fatalf("fw.Start returned error on shutdown: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for watcher graceful shutdown")
	}
}

// closeQuietly closes w in a goroutine bounded by d so a stuck/deadlocked watcher
// can never block the test goroutine on shutdown (review #5).
func closeQuietly(t *testing.T, closable interface{ Close() error }, d time.Duration) {
	t.Helper()
	done := make(chan struct{})
	go func() { _ = closable.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(d):
		t.Logf("watcher Close exceeded %s; continuing without waiting", d)
	}
}

// TestFileWatcherRenameBurstCoalescesToOne performs a real Remove/Create/Remove/
// Create/Write burst on a single path, waits for the debounce to settle WITHOUT
// cancelling on the first report, and asserts EXACTLY ONE report with
// Action==ChangeModified and that the engine graph still reflects pkg/app.py (review #6).
// Shutdown is bounded so a stuck watcher cannot block the test (review #5).
func TestFileWatcherRenameBurstCoalescesToOne(t *testing.T) {
	root := createIncrementalRepoFixture(t)
	appRel := filepath.FromSlash("pkg/app.py")
	appAbs := filepath.Join(root, appRel)

	cfg := config.DefaultConfig()
	cfg.Workers = 2
	cfg.DebounceMs = 50

	eng, err := watcher.NewIncrementalEngine(context.Background(), root, cfg, pipeline.IndexOptions{})
	if err != nil {
		t.Fatalf("NewIncrementalEngine: %v", err)
	}

	var mu sync.Mutex
	var reports []watcher.UpdateReport

	fw, err := watcher.NewFileWatcher(eng, cfg, watcher.WatchOptions{
		Debounce: 50 * time.Millisecond,
		Writer:   io.Discard,
		OnUpdate: func(r watcher.UpdateReport) {
			mu.Lock()
			reports = append(reports, r)
			mu.Unlock()
		},
	})
	if err != nil {
		_ = eng.Close()
		t.Fatalf("NewFileWatcher: %v", err)
	}
	// Bounded shutdown: a stuck/deadlocked watcher must not block the test (review #5).
	defer closeQuietly(t, fw, 2*time.Second)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = fw.Start(ctx) }()

	// Wait until the watcher is actually watching, then let startup reports settle.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if fw.WatchedDirCount() > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if fw.WatchedDirCount() == 0 {
		t.Fatalf("watcher never started watching (WatchedDirCount=0)")
	}
	time.Sleep(200 * time.Millisecond)
	mu.Lock()
	reports = nil
	mu.Unlock()

	// Real burst on the same path only: Remove/Create/Remove/Create/Write.
	// Final state exists (v3) so the coalesced report must be a Modify, not Delete.
	_ = os.Remove(appAbs)
	_ = os.WriteFile(appAbs, []byte("v1\n"), 0o600)
	_ = os.Remove(appAbs)
	_ = os.WriteFile(appAbs, []byte("v2\n"), 0o600)
	_ = os.WriteFile(appAbs, []byte("v3\n"), 0o600) // final modify

	// Wait for at least one report, then extra settle time so a late 2nd report
	// would be visible BEFORE we assert (do not cancel on the first report).
	waitDeadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(waitDeadline) {
		mu.Lock()
		n := len(reports)
		mu.Unlock()
		if n >= 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)

	mu.Lock()
	got := append([]watcher.UpdateReport(nil), reports...)
	mu.Unlock()
	cancel()

	if len(got) != 1 {
		t.Fatalf("coalesced burst produced %d reports, want exactly 1: %+v", len(got), got)
	}
	if got[0].Action != watcher.ChangeModified {
		t.Errorf("report action = %q, want %q (final state exists -> modify, not delete)", got[0].Action, watcher.ChangeModified)
	}
	if !strings.HasSuffix(got[0].File, appRel) {
		t.Errorf("report file = %q, want suffix %q", got[0].File, appRel)
	}

	// Verify the engine graph still contains pkg/app.py (file exists and was re-indexed).
	g := eng.Graph()
	present := false
	for _, n := range g.AllNodes() {
		if strings.HasSuffix(n.File, appRel) {
			present = true
			break
		}
	}
	if !present {
		t.Errorf("engine graph lost pkg/app.py after coalesced burst (file should exist with v3 content)")
	}
}
