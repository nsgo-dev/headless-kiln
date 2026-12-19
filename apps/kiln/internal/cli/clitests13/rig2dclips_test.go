package clitests13

import (
	"encoding/json"
	"image/png"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/skeletal"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2d"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2danim"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2danim/rig2danimtest"
)

// writeHero writes the layered hero and its skeleton file into dir.
func writeHero(t *testing.T, dir string) (ase, skel string) {
	t.Helper()
	data, err := rig2danimtest.Aseprite(1)
	if err != nil {
		t.Fatal(err)
	}
	ase, skel = filepath.Join(dir, "hero.aseprite"), filepath.Join(dir, "hero.skeleton.yaml")
	if err := os.WriteFile(ase, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skel, []byte(rig2danimtest.SkeletonYAML(1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return ase, skel
}

// TestRig2dClips keys every clip on the layered hero, writes them into the Spine and NSGo Game files and renders their sprite strips, reporting each clip's length, loop, events and phases.
func TestRig2dClips(t *testing.T) {
	dir := t.TempDir()
	ase, skel := writeHero(t, dir)
	out := filepath.Join(dir, "rig")
	code, stdout, stderr := clitest1.RunCapture(t, "rig2d", "-in", ase, "-skeleton", skel, "-o", out, "-engine", "spine,nsgo", "-clips", strings.Join(rig2danim.Kinds, ","), "-sheet", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	var doc clidraw.Rig2dResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Clips) != len(rig2danim.Kinds) || doc.Roles["thigh.L"] != "upper_leg_l" || doc.Roles["hair3"] != rig2d.RoleHair {
		t.Fatalf("clips %d roles %v", len(doc.Clips), doc.Roles)
	}
	for i, c := range doc.Clips {
		if c.Name != rig2danim.Kinds[i] || c.Loop != rig2danim.Loops(c.Name) || c.Duration <= 0 || c.Frames < 2 {
			t.Fatalf("clip %+v", c)
		}
		f, err := os.Open(c.Sheet)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if b := img.Bounds(); b.Dx() != c.Cell[0]*c.Frames || b.Dy() != c.Cell[1] || c.Origin[0] <= 0 || c.Origin[1] <= 0 {
			t.Fatalf("%s: sheet %v, cell %v origin %v", c.Name, b, c.Cell, c.Origin)
		}
		var atlas struct{ Frames map[string]json.RawMessage }
		data, err := os.ReadFile(c.SheetAtlas)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &atlas); err != nil || len(atlas.Frames) != c.Frames {
			t.Fatalf("%s atlas: %v, %d frames", c.Name, err, len(atlas.Frames))
		}
	}
	walk, jump := doc.Clips[1], doc.Clips[3]
	if walk.GroundSpeed <= 0 || len(walk.Events) != 2 || walk.Events[0].Name != "footstep" || len(jump.Phases) != 4 || jump.Events[1].Name != "land" {
		t.Fatalf("walk %+v jump %+v", walk, jump)
	}
	skelData, err := os.ReadFile(filepath.Join(out, "hero.skel.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	sd, err := skeletal.Load(skelData)
	if err != nil {
		t.Fatalf("skeletal.Load: %v", err)
	}
	if len(sd.Animations) != len(rig2danim.Kinds) || !sd.Animations["walk"].Loop {
		t.Fatalf("NSGo animations %v", sd.Animations)
	}
	spine, err := os.ReadFile(filepath.Join(out, "hero.spine.json"))
	if err != nil {
		t.Fatal(err)
	}
	var sp struct {
		Events     map[string]json.RawMessage
		Animations map[string]json.RawMessage
	}
	if err := json.Unmarshal(spine, &sp); err != nil || len(sp.Animations) != len(rig2danim.Kinds) || sp.Events["footstep"] == nil {
		t.Fatalf("Spine animations: %v %d events %v", err, len(sp.Animations), sp.Events)
	}
	for _, f := range []string{"hero-walk.png", "hero-death.json"} {
		if !slices.ContainsFunc(doc.Clips, func(c clidraw.Rig2dClip) bool {
			return c.Sheet == filepath.Join(out, f) || c.SheetAtlas == filepath.Join(out, f)
		}) {
			t.Errorf("no %s among the clips' sheets", f)
		}
	}
}

// TestRig2dClipsGuessed keys clips on a guessed skeleton, writes the roles it found into the skeleton file, and refuses unknown clips, a bad -facing and a sheet without clips.
func TestRig2dClipsGuessed(t *testing.T) {
	dir := t.TempDir()
	ase, skel := writeHero(t, dir)
	out := filepath.Join(dir, "rig")
	for _, args := range [][]string{
		{"-clips", "fly"},
		{"-sheet"},
		{"-clips", "idle", "-facing", "up"},
	} {
		args = append([]string{"rig2d", "-in", ase, "-skeleton", skel, "-o", out}, args...)
		if code, stdout, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d %s %s", args, code, stdout, stderr)
		}
	}

	png, _ := clitest4.Rig2dFigure(t, dir)
	code, stdout, stderr := clitest1.RunCapture(t, "rig2d", "-in", png, "-o", out, "-engine", "nsgo", "-clips", "idle,hit", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("guessed: exit %d %s %s", code, stdout, stderr)
	}
	var doc clidraw.Rig2dResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(doc.Skeleton)
	if err != nil {
		t.Fatal(err)
	}
	sk, err := rig2d.ParseSkeleton(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Clips) != 2 || len(sk.Roles) == 0 || !slices.Contains(slices.Collect(maps.Values(sk.Roles)), rig2d.RoleHips) {
		t.Fatalf("clips %d, written roles %v", len(doc.Clips), sk.Roles)
	}
}
