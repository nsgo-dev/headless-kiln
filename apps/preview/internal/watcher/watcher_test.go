package watcher

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/preview/internal/loader"
)

func TestWatcherDebouncesRapidWrites(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "box.obj")
	if err := os.WriteFile(target, []byte("v 0 0 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var calls atomic.Int32
	notify := make(chan struct{}, 8)
	w := New(target, "", Options{
		PollInterval: 10 * time.Millisecond,
		Debounce:     80 * time.Millisecond,
	}, func() {
		calls.Add(1)
		select {
		case notify <- struct{}{}:
		default:
		}
	})
	defer w.Close()

	// Wait briefly so the watcher establishes its initial snapshot.
	time.Sleep(25 * time.Millisecond)

	// Burst of rapid writes within the debounce window should coalesce into 1 callback.
	for i := 0; i < 5; i++ {
		data := []byte("v 0 0 " + string(rune('1'+i)) + "\n")
		if err := os.WriteFile(target, data, 0o644); err != nil {
			t.Fatal(err)
		}
		time.Sleep(15 * time.Millisecond)
	}

	select {
	case <-notify:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for debounced watcher callback")
	}

	// Ensure no duplicate trailing callback fires after settling.
	time.Sleep(150 * time.Millisecond)
	if got := calls.Load(); got != 1 {
		t.Fatalf("debounced callback count = %d, want 1", got)
	}
}

func TestWatcherAtomicRenameTrigger(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "part.cad.yaml")
	initial := []byte("version: 1\nname: a\n")
	if err := os.WriteFile(target, initial, 0o644); err != nil {
		t.Fatal(err)
	}

	notify := make(chan struct{}, 4)
	w := New(target, "", Options{
		PollInterval: 10 * time.Millisecond,
		Debounce:     30 * time.Millisecond,
	}, func() {
		select {
		case notify <- struct{}{}:
		default:
		}
	})
	defer w.Close()

	time.Sleep(25 * time.Millisecond)

	// Write a temp file (ignored suffix) with the EXACT same byte length, then atomically rename.
	tmp := filepath.Join(dir, ".part.cad.yaml.tmp")
	replacement := []byte("version: 1\nname: b\n")
	if err := os.WriteFile(tmp, replacement, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, target); err != nil {
		t.Fatal(err)
	}

	select {
	case <-notify:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for atomic-rename reload trigger")
	}
}

func TestWatcherSiblingAndAnimFileTriggers(t *testing.T) {
	dir := t.TempDir()
	animDir := t.TempDir()

	target := filepath.Join(dir, "unit.assembly.yaml")
	sibling := filepath.Join(dir, "parts", "body.cad.yaml")
	anim := filepath.Join(animDir, "clip.cutscene.yaml")

	if err := os.MkdirAll(filepath.Dir(sibling), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("version: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sibling, []byte("version: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(anim, []byte("version: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	notify := make(chan struct{}, 8)
	w := New(target, anim, Options{
		PollInterval: 10 * time.Millisecond,
		Debounce:     30 * time.Millisecond,
	}, func() {
		select {
		case notify <- struct{}{}:
		default:
		}
	})
	defer w.Close()

	time.Sleep(25 * time.Millisecond)

	// Editing a referenced sibling file in a subdirectory should trigger a reload.
	if err := os.WriteFile(sibling, []byte("version: 1\nname: updated\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-notify:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for sibling file reload trigger")
	}

	// Editing the separate -anim cutscene file should also trigger a reload.
	if err := os.WriteFile(anim, []byte("version: 1\n# updated\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-notify:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for -anim cutscene reload trigger")
	}
}

func TestReloaderBackgroundReloadAndErrorRecovery(t *testing.T) {
	dir := t.TempDir()
	cadPath := filepath.Join(dir, "block.cad.yaml")

	validYAML := func(w float64) string {
		return "version: 1\nname: block\nunits: m\nparts:\n  - name: body\n    primitive: box\n    size: [" +
			formatDim(w) + ", 0.5, 0.8]\n"
	}
	if err := os.WriteFile(cadPath, []byte(validYAML(1.0)), 0o644); err != nil {
		t.Fatal(err)
	}

	results := make(chan ReloadResult, 8)
	r := NewReloader(cadPath, "", ReloaderOptions{
		Watcher: Options{
			PollInterval: 10 * time.Millisecond,
			Debounce:     30 * time.Millisecond,
		},
	}, func(res ReloadResult) {
		results <- res
	})
	defer r.Close()

	time.Sleep(25 * time.Millisecond)

	// 1. Write invalid YAML -> background reload should report an error.
	if err := os.WriteFile(cadPath, []byte("version: 1\nparts:\n  - bad: [unclosed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case res := <-results:
		if res.Err == nil {
			t.Fatal("expected error result for invalid YAML")
		}
		if res.Asset != nil {
			t.Fatal("expected nil Asset on failed reload")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for failed reload result")
	}

	// 2. Atomically rename valid updated CAD file -> background reload should recover.
	tmp := filepath.Join(dir, "block.cad.yaml.tmp")
	if err := os.WriteFile(tmp, []byte(validYAML(2.0)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, cadPath); err != nil {
		t.Fatal(err)
	}
	select {
	case res := <-results:
		if res.Err != nil {
			t.Fatalf("expected recovery reload to succeed, got err = %v", res.Err)
		}
		if res.Asset == nil || res.Asset.Scene == nil {
			t.Fatal("expected valid Asset on recovery reload")
		}
		width := res.Asset.Bounds.Max.X - res.Asset.Bounds.Min.X
		if width < 1.9 {
			t.Fatalf("reloaded CAD bounds width = %v, want ~2.0", width)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for recovery reload result")
	}
}

func TestReloaderCoalescesInFlightTriggers(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "box.obj")
	if err := os.WriteFile(target, []byte("v 0 0 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var active atomic.Int32
	var maxConcurrent atomic.Int32
	var total atomic.Int32
	startedFirst := make(chan struct{})
	releaseFirst := make(chan struct{})
	done := make(chan struct{}, 8)

	r := NewReloader(target, "", ReloaderOptions{
		Watcher: Options{
			PollInterval: time.Hour,
			Debounce:     time.Hour,
		},
		Load: func(assetPath, animPath string) (*loader.Asset, error) {
			cur := active.Add(1)
			for {
				prev := maxConcurrent.Load()
				if cur <= prev || maxConcurrent.CompareAndSwap(prev, cur) {
					break
				}
			}
			defer active.Add(-1)

			n := total.Add(1)
			if n == 1 {
				close(startedFirst)
				<-releaseFirst
			}
			return &loader.Asset{Path: assetPath}, nil
		},
	}, func(ReloadResult) {
		done <- struct{}{}
	})
	defer r.Close()

	// Trigger first reload and wait until Load is in-flight.
	r.Trigger()
	<-startedFirst

	// Fire several triggers while the first reload is still running.
	for i := 0; i < 5; i++ {
		r.Trigger()
	}
	close(releaseFirst)

	// Expect exactly 2 runs total: the in-flight one plus 1 coalesced follow-up.
	for i := 0; i < 2; i++ {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for reload %d", i+1)
		}
	}
	time.Sleep(50 * time.Millisecond)
	if got := total.Load(); got != 2 {
		t.Fatalf("total loads = %d, want 2 (coalesced)", got)
	}
	if got := maxConcurrent.Load(); got != 1 {
		t.Fatalf("max concurrent loads = %d, want 1", got)
	}
}

func formatDim(v float64) string {
	if v == 2.0 {
		return "2.0"
	}
	return "1.0"
}
