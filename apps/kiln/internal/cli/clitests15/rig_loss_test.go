package clitests15

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestRigKeptOrReported runs the commands that rewrite a model on one with a skin and a walk clip: each output holds both, or a model-dropped-content warning names exactly what it lost.
func TestRigKeptOrReported(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	rig := filepath.Join(dir, "rig.glb")
	for _, tc := range []struct {
		name string
		args []string // OUT is the output path, or folder, of the case.
		out  string
		// lost says what the output may not hold: "", "clip", "skin and clip".
		lost string
	}{
		{"merge", []string{"merge", rig, rig, "-o", "OUT"}, "merge.glb", "skin and clip"},
		{"split loose", []string{"split", rig, "-out-dir", "OUT"}, "loose/*.glb", ""},
		{"split material", []string{"split", rig, "-by", "material", "-out-dir", "OUT"}, "material/*.glb", ""},
		{"split primitive", []string{"split", rig, "-by", "primitive", "-out-dir", "OUT"}, "primitive/*.glb", ""},
		{"split normals", []string{"split", rig, "-by", "normals", "-angle", "60", "-min-tris", "8", "-out-dir", "OUT"}, "normals/*.glb", ""},
		{"split recenter", []string{"split", rig, "-recenter", "bottom", "-out-dir", "OUT"}, "recenter/*.glb", ""},
		{"merge parts", []string{"merge", rig, rig, "-keep-parts", "-o", "OUT"}, "parts.glb", "clip"},
		{"parts filter", []string{"parts", "filter", rig, "-keep", "*", "-o", "OUT"}, "filter.glb", "clip"},
		{"mesh fbx", []string{"mesh", rig, "-o", "OUT"}, "mesh.fbx", ""},
		{"mesh dae", []string{"mesh", rig, "-o", "OUT"}, "mesh.dae", ""},
		{"mesh usdz", []string{"mesh", rig, "-o", "OUT"}, "mesh.usdz", ""},
		{"mesh obj", []string{"mesh", rig, "-o", "OUT"}, "mesh.obj", "skin and clip"},
		{"mesh ground fbx", []string{"mesh", rig, "-ground", "-o", "OUT"}, "ground.fbx", "clip"},
		{"pivot glb", []string{"pivot", rig, "-rotate-y", "90", "-o", "OUT"}, "pivot.glb", ""},
		{"pivot fbx", []string{"pivot", rig, "-rotate-y", "90", "-o", "OUT"}, "pivot.fbx", ""},
		{"pivot snapped fbx", []string{"pivot", rig, "-snap-grid", "0.01", "-o", "OUT"}, "snapped.fbx", "skin and clip"},
		{"pivot obj", []string{"pivot", rig, "-o", "OUT"}, "pivot.obj", "skin and clip"},
		{"unwrap fbx", []string{"unwrap", rig, "-o", "OUT"}, "unwrap.fbx", ""},
		{"unwrap obj", []string{"unwrap", rig, "-o", "OUT"}, "unwrap.obj", "skin and clip"},
		{"optimize fbx", []string{"optimize", rig, "-o", "OUT"}, "optimize.fbx", ""},
		{"smooth fbx", []string{"smooth", rig, "-o", "OUT"}, "smooth.fbx", ""},
		{"meshflip stl", []string{"meshflip", rig, "-o", "OUT"}, "flip.stl", "skin and clip"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			outs := filepath.Join(dir, "out", filepath.FromSlash(tc.out))
			path := outs
			if strings.Contains(tc.out, "*") {
				path = filepath.Dir(outs)
			}
			args := []string{}
			for _, a := range tc.args {
				args = append(args, strings.ReplaceAll(a, "OUT", path))
			}
			args = append(args, "-json")
			code, stdout, stderr := clitest1.RunCapture(t, args...)
			if code != clicore.ExitOK {
				t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
			}
			var doc clicore.JSONResult
			clitest1.DecodeOne(t, stdout, &doc)
			var warned strings.Builder
			for _, d := range doc.Diagnostics {
				if d.Code == diag.CodeModelDroppedContent {
					warned.WriteString(d.Message + "\n")
				}
			}
			files, err := filepath.Glob(outs)
			if err != nil || len(files) == 0 {
				t.Fatalf("no output %s: %v", outs, err)
			}
			for _, f := range files {
				var skins, clips int
				glb, ok, err := climesh.ImportModelGLB(f)
				if filepath.Ext(f) == ".glb" {
					glb, err = os.ReadFile(f)
					ok = true
				}
				if err != nil {
					t.Fatal(err)
				}
				if ok {
					if skins, clips, err = scenecore5.GLBRigCounts(glb); err != nil {
						t.Fatal(err)
					}
				}
				for _, c := range []struct {
					what, name string
					kept       bool
				}{{"skin", "1 skin", skins > 0}, {"clip", "1 clip (walk)", clips > 0}} {
					lost := strings.Contains(tc.lost, c.what)
					if c.kept == lost {
						t.Errorf("%s holds %d skins and %d clips, want lost: %q", filepath.Base(f), skins, clips, tc.lost)
					}
					if strings.Contains(warned.String(), c.name) != lost {
						t.Errorf("warnings %q, want %q named: %v", warned.String(), c.name, lost)
					}
				}
			}
		})
	}
}

// TestMeshReportsLostClipChannels gives a rig's walk clip a channel on a node outside the scene, which no output can carry: mesh says so for every format that keeps clips, and names the whole clip for one that does not.
func TestMeshReportsLostClipChannels(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	rig := filepath.Join(dir, "rig.glb")
	glb, err := os.ReadFile(rig)
	if err != nil {
		t.Fatal(err)
	}
	glb, err = clitintmask.EditGLB(glb, func(doc map[string]any) error {
		nodes := doc["nodes"].([]any)
		doc["nodes"] = append(nodes, map[string]any{"name": "stray"})
		walk := doc["animations"].([]any)[0].(map[string]any)
		channels := walk["channels"].([]any)
		first := channels[0].(map[string]any)
		walk["channels"] = append(channels, map[string]any{
			"sampler": first["sampler"],
			"target":  map[string]any{"node": len(nodes), "path": first["target"].(map[string]any)["path"]},
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rig, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	for ext, code := range map[string]string{
		"glb": diag.CodeExportAnimDropped, "fbx": diag.CodeExportAnimDropped, "dae": diag.CodeExportAnimDropped, "usda": diag.CodeExportAnimDropped,
		"obj": diag.CodeModelDroppedContent,
	} {
		exit, stdout, stderr := clitest1.RunCapture(t, "mesh", rig, "-o", filepath.Join(dir, "out."+ext), "-json")
		if exit != clicore.ExitOK {
			t.Fatalf("%s: exit %d\n%s", ext, exit, stderr)
		}
		var doc clicore.JSONResult
		clitest1.DecodeOne(t, stdout, &doc)
		var got []string
		for _, d := range doc.Diagnostics {
			if (d.Code == diag.CodeExportAnimDropped || d.Code == diag.CodeModelDroppedContent) && strings.Contains(d.Message, "walk") && !strings.Contains(d.Message, "events of walk") {
				got = append(got, d.Code)
			}
		}
		if len(got) != 1 || got[0] != code {
			t.Errorf(".%s: warnings %v, want one %s: %+v", ext, got, code, doc.Diagnostics)
		}
	}
}

// TestSplitKeepsMorphTargets splits a mesh of two triangles with a morph target, and each piece has the target's offsets of its own vertices.
func TestSplitKeepsMorphTargets(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.glb"), filepath.Join(dir, "out")
	mesh := render3d.Mesh{Indices: []uint32{0, 1, 2, 3, 4, 5}}
	open := scenemodel.MorphTarget{Name: "open"}
	for i := range 6 {
		side := float32(i / 3)
		mesh.Positions = append(mesh.Positions, math3d.Vec3{X: 5*side + float32(i%3), Y: float32(i % 3 % 2)})
		mesh.Normals = append(mesh.Normals, math3d.Vec3{Z: 1})
		open.Positions = append(open.Positions, math3d.Vec3{Z: 1 + side})
	}
	clitest3.SdefWriteGLB(t, in, []render3d.Mesh{mesh}, []scenemodel.MorphTarget{open}, nil)
	if code, _, stderr := clitest1.RunCapture(t, "split", in, "-out-dir", out); code != clicore.ExitOK {
		t.Fatal(stderr)
	}
	files, err := filepath.Glob(filepath.Join(out, "*.glb"))
	if err != nil || len(files) != 2 {
		t.Fatalf("pieces %v, %v", files, err)
	}
	for _, f := range files {
		sc, _, err := climesh.LoadMeshInput(f)
		if err != nil {
			t.Fatal(err)
		}
		d := sc.Built.Drawables[0]
		want := math3d.Vec3{Z: 1}
		if d.Parts[0].Mesh.Positions[0].X >= 5 {
			want.Z = 2
		}
		got := clitest3.MorphByName(t, d, "open").Positions
		if len(got) != 3 || got[0] != want || got[1] != want || got[2] != want {
			t.Errorf("%s: offsets %v, want %v", filepath.Base(f), got, want)
		}
	}
}
