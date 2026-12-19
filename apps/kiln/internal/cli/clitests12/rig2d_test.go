package clitests12

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clitest4"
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
