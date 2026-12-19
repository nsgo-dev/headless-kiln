package clitests3

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

func TestClipMotionMatchDatabaseAndSearch(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	clitest3.ClipRun(t, dir, "run")
	clitest3.ClipRun(t, dir, "idle", "-duration", "1")

	rig := filepath.Join(dir, "rig.glb")
	dbPath := filepath.Join(dir, "motion.db.json")

	// 1. Build Motion Matching feature database JSON.
	code, stdout, stderr := clitest1.RunCapture(t, "clip", "database", rig, "-clips", "walk,run,idle", "-fps", "30", "-o", dbPath, "-json")
	var dbRes clispatial.ClipResult
	clitest1.DecodeOne(t, stdout, &dbRes)
	if code != clicore.ExitOK {
		t.Fatalf("clip database failed: exit %d %s\n%s", code, dbRes.Error, stderr)
	}
	if dbRes.MotionDB == nil {
		t.Fatal("expected motionDatabase report in clipResult")
	}
	if dbRes.Output != dbPath || dbRes.MotionDB.FPS != 30 || dbRes.MotionDB.FeatureDim != 25 || len(dbRes.MotionDB.Clips) != 3 || dbRes.MotionDB.TotalFrames < 30 {
		t.Fatalf("unexpected motionDatabase report: %+v", dbRes.MotionDB)
	}

	rawDB, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatalf("read db.json: %v", err)
	}
	var db animclipedit.MotionDatabase
	if err := json.Unmarshal(rawDB, &db); err != nil {
		t.Fatalf("unmarshal db.json: %v", err)
	}
	if len(db.Frames) != dbRes.MotionDB.TotalFrames || len(db.Normalization.Mean) != 25 || len(db.Normalization.Std) != 25 {
		t.Fatalf("db.json mismatch: frames=%d mean=%d std=%d", len(db.Frames), len(db.Normalization.Mean), len(db.Normalization.Std))
	}

	// 2. Self-query walk@0.3s -> walk must return exact zero-cost match at frame 9.
	code, stdout, stderr = clitest1.RunCapture(t, "clip", "search", rig, "-from", "walk", "-at", "0.3", "-to", "walk", "-top", "5", "-json")
	var selfRes clispatial.ClipResult
	clitest1.DecodeOne(t, stdout, &selfRes)
	if code != clicore.ExitOK {
		t.Fatalf("clip search self failed: exit %d %s\n%s", code, selfRes.Error, stderr)
	}
	if selfRes.MotionSearch == nil || len(selfRes.MotionSearch.Matches) != 5 {
		t.Fatalf("unexpected self search report: %+v", selfRes.MotionSearch)
	}
	topSelf := selfRes.MotionSearch.Matches[0]
	if topSelf.Clip != "walk" || topSelf.Frame != 9 || topSelf.Cost != 0 || topSelf.PoseCost != 0 || topSelf.VelCost != 0 || !topSelf.ContactMatch {
		t.Fatalf("expected exact self-match at frame 9 with zero cost, got %+v", topSelf)
	}

	// 3. Cross-clip query walk@0.2s -> run returns sorted top-5 candidates.
	code, stdout, stderr = clitest1.RunCapture(t, "clip", "search", rig, "-from", "walk", "-at", "0.2", "-to", "run", "-top", "5", "-json")
	var crossRes clispatial.ClipResult
	clitest1.DecodeOne(t, stdout, &crossRes)
	if code != clicore.ExitOK {
		t.Fatalf("clip search cross failed: exit %d %s\n%s", code, crossRes.Error, stderr)
	}
	if crossRes.MotionSearch == nil || len(crossRes.MotionSearch.Matches) != 5 {
		t.Fatalf("unexpected cross search report: %+v", crossRes.MotionSearch)
	}
	for i, m := range crossRes.MotionSearch.Matches {
		if m.Clip != "run" {
			t.Errorf("match[%d] clip=%q, want run", i, m.Clip)
		}
		if i > 0 && m.Cost < crossRes.MotionSearch.Matches[i-1].Cost {
			t.Errorf("matches not sorted by cost: %+v", crossRes.MotionSearch.Matches)
		}
	}

	// 4. Search across pre-built -db in human-readable mode.
	code, stdout, stderr = clitest1.RunCapture(t, "clip", "search", rig, "-from", "walk", "-at", "0.2", "-to", "all", "-db", dbPath, "-top", "3")
	if code != clicore.ExitOK {
		t.Fatalf("clip search with -db failed: exit %d\n%s", code, stderr)
	}
	if !strings.Contains(stdout, "#1") || !strings.Contains(stdout, "cost=") {
		t.Errorf("expected ranked table in human output, got:\n%s", stdout)
	}

	// 5. Validation errors.
	for _, args := range [][]string{
		{"clip", "database", "-o", filepath.Join(dir, "bad.glb"), rig},
		{"clip", "database", "-clips", "missing", "-o", dbPath, rig},
		{"clip", "search", rig},
		{"clip", "search", "-from", "walk", "-at", "-0.5", "-to", "run", rig},
		{"clip", "search", "-from", "walk", "-at", "0.2", "-to", "run", "-top", "0", rig},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code == clicore.ExitOK {
			t.Errorf("expected non-zero exit for %v", args)
		}
	}
}
