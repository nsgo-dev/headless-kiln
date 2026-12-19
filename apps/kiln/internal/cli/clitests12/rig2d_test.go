package clitests12

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/skeletal"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

// TestRig2dPNG rigs one PNG and writes the Spine and Godot files, the atlas page and the preview.
func TestRig2dPNG(t *testing.T) {
	dir := t.TempDir()
	png, skel := clitest4.Rig2dFigure(t, dir)
	out := filepath.Join(dir, "rig")
	preview := filepath.Join(dir, "preview.png")
	code, stdout, stderr := clitest1.RunCapture(t, "rig2d", "-in", png, "-skeleton", skel, "-o", out, "-engine", "spine,godot,unity", "-preview", preview, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	var doc clidraw.Rig2dResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Bones != 4 || len(doc.Parts) != 1 || doc.Parts[0].Name != "figure" || doc.Parts[0].Triangles == 0 || doc.Preview != preview {
		t.Fatalf("result %+v", doc)
	}
	want := []string{"figure.png", "figure.spine.json", "figure.atlas", "figure.tscn", "figure.unity.json", "KilnRig2D.cs"}
	if len(doc.Files) != len(want) {
		t.Fatalf("files %v", doc.Files)
	}
	for i, f := range doc.Files {
		if f != filepath.Join(out, want[i]) {
			t.Fatalf("file %d %s, want %s", i, f, want[i])
		}
		if _, err := os.Stat(f); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(preview); err != nil {
		t.Fatal(err)
	}
}

// TestRig2dAseprite rigs each visible layer of an Aseprite file as a part, limiting the arm to its bones.
func TestRig2dAseprite(t *testing.T) {
	dir := t.TempDir()
	in := clitest4.Rig2dLayered(t, dir)
	skel := filepath.Join(dir, "layered.yaml")
	if err := os.WriteFile(skel, []byte(clitest4.Rig2dSkeleton+"parts:\n  arm:\n    bones: [arm, forearm]\n    bone: arm\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "rig")
	code, stdout, stderr := clitest1.RunCapture(t, "rig2d", "-in", in, "-skeleton", skel, "-o", out, "-engine", "spine", "-name", "hero", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	var doc clidraw.Rig2dResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Parts) != 2 || doc.Parts[0].Name != "body" || doc.Parts[1].Name != "arm" || doc.Parts[1].Bone != "arm" || len(doc.Files) != 3 {
		t.Fatalf("result %+v", doc)
	}
	data, err := os.ReadFile(filepath.Join(out, "hero.spine.json"))
	if err != nil {
		t.Fatal(err)
	}
	var spine struct {
		Slots []struct{ Name, Bone string }
	}
	if err := json.Unmarshal(data, &spine); err != nil {
		t.Fatal(err)
	}
	if len(spine.Slots) != 2 || spine.Slots[1].Name != "arm" || spine.Slots[1].Bone != "arm" {
		t.Fatalf("slots %+v", spine.Slots)
	}
	atlas, err := os.ReadFile(filepath.Join(out, "hero.atlas"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(atlas), "hero.png\n") {
		t.Fatalf("atlas %q", atlas)
	}
}

func TestRig2dUsage(t *testing.T) {
	dir := t.TempDir()
	png, skel := clitest4.Rig2dFigure(t, dir)
	bad := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(bad, []byte("bones:\n  - {name: a, head: [0, 0], tail: [0, 9]}\n  - {name: b, head: [0, 0], tail: [0, 9]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	layered := clitest4.Rig2dLayered(t, dir)
	for _, args := range [][]string{
		{"rig2d"},
		{"rig2d", "-in", layered},
		{"rig2d", "-in", png, "-skeleton", skel, "-engine", "unreal"},
		{"rig2d", "-in", png, "-skeleton", skel, "-influences", "5"},
		{"rig2d", "-in", png, "-skeleton", skel, "-frame", "1"},
		{"rig2d", "-in", png, "-skeleton", bad},
	} {
		if code, stdout, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d: %s %s", args, code, stdout, stderr)
		}
	}
}

// TestRig2dAutoSkeleton rigs a PNG without a skeleton file and writes the guessed one beside the rig.
func TestRig2dAutoSkeleton(t *testing.T) {
	dir := t.TempDir()
	png, _ := clitest4.Rig2dFigure(t, dir)
	out := filepath.Join(dir, "rig")
	code, stdout, stderr := clitest1.RunCapture(t, "rig2d", "-in", png, "-o", out, "-engine", "godot", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	var doc clidraw.Rig2dResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(out, "figure.skeleton.yaml")
	if doc.Skeleton != want || doc.Bones < 3 || len(doc.Files) != 3 || doc.Files[0] != want {
		t.Fatalf("result %+v", doc)
	}
	// The guessed skeleton rigs the sprite again as a file.
	again := filepath.Join(dir, "again")
	if code, stdout, stderr := clitest1.RunCapture(t, "rig2d", "-in", png, "-skeleton", want, "-o", again); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	a, err := os.ReadFile(filepath.Join(out, "figure.tscn"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(again, "figure.tscn"))
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Fatal("the written skeleton rigs differently from the guess")
	}
}

// TestRig2dRegions rigs a PNG of two separate blobs and a speck: both blobs are meshed, the Spine rig gives the second its own slot, NSGo Game loads the rig with every vertex weighted, and the speck is left out with a warning.
func TestRig2dRegions(t *testing.T) {
	dir := t.TempDir()
	png, skel := clitest4.Rig2dBlobs(t, dir)
	out := filepath.Join(dir, "rig")
	code, stdout, stderr := clitest1.RunCapture(t, "rig2d", "-in", png, "-skeleton", skel, "-o", out, "-engine", "spine,nsgo", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	var doc clidraw.Rig2dResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Parts) != 1 || doc.Parts[0].Regions != 2 || len(doc.Warnings) != 1 || !strings.Contains(doc.Warnings[0], "(50.5, 60.5)") {
		t.Fatalf("result %+v", doc)
	}
	want := []string{"blobs.png", "blobs.spine.json", "blobs.atlas", "blobs.skel.yaml", "blobs.json"}
	if len(doc.Files) != len(want) {
		t.Fatalf("files %v", doc.Files)
	}
	for i, f := range doc.Files {
		if f != filepath.Join(out, want[i]) {
			t.Fatalf("file %d %s, want %s", i, f, want[i])
		}
	}
	var spine struct {
		Slots []struct{ Name, Bone string }
	}
	if err := json.Unmarshal(clitest3.ReadFile(t, filepath.Join(out, "blobs.spine.json")), &spine); err != nil {
		t.Fatal(err)
	}
	if len(spine.Slots) != 2 || spine.Slots[0].Name != "blobs" || spine.Slots[1].Name != "blobs-2" {
		t.Fatalf("spine slots %+v", spine.Slots)
	}
	sd, err := skeletal.Load(clitest3.ReadFile(t, filepath.Join(out, "blobs.skel.yaml")))
	if err != nil {
		t.Fatalf("skeletal.Load: %v", err)
	}
	atlas := clitest3.LoadAtlas(t, clitest3.ReadFile(t, filepath.Join(out, "blobs.png")), clitest3.ReadFile(t, filepath.Join(out, "blobs.json")))
	att := sd.Skins["default"]["blobs"]
	if _, ok := atlas.Frames[att.Frame]; !ok || att.Mesh == nil || len(sd.Bones) != 2 {
		t.Fatalf("attachment %+v, bones %+v", att, sd.Bones)
	}
	if len(att.Mesh.Weights) != doc.Parts[0].Vertices || len(att.Mesh.Triangles) != 3*doc.Parts[0].Triangles {
		t.Fatalf("mesh of %d vertices and %d indices; want %+v", len(att.Mesh.Weights), len(att.Mesh.Triangles), doc.Parts[0])
	}
	sk := skeletal.NewSkeleton(sd, atlas)
	sk.UpdateWorldTransforms()
	xy, tris, ok := sk.DeformedMesh("blobs", nil)
	if !ok {
		t.Fatal("no mesh on slot blobs")
	}
	area := 0.0
	for i := 0; i+2 < len(tris); i += 3 {
		a, b, c := tris[i], tris[i+1], tris[i+2]
		area += math.Abs(float64((xy[2*b]-xy[2*a])*(xy[2*c+1]-xy[2*a+1])-(xy[2*b+1]-xy[2*a+1])*(xy[2*c]-xy[2*a]))) / 2
	}
	if want := math.Pi * (18*22 + 12*14); math.Abs(area-want) > 0.08*want {
		t.Errorf("NSGo Game draws %v square pixels, want about %v", area, want)
	}
	// Without -json the warning goes to stderr.
	code, stdout, stderr = clitest1.RunCapture(t, "rig2d", "-in", png, "-skeleton", skel, "-o", filepath.Join(dir, "plain"))
	if code != clicore.ExitOK || !strings.Contains(stderr, "kiln rig2d: warning: part \"blobs\"") {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
}
