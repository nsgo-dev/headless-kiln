package clitests7

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

func runMeshCache(t *testing.T, args ...string) clipose.MeshcacheResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"meshcache"}, append(args, "-json")...), nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("meshcache %v: exit %d, stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var doc clipose.MeshcacheResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout.String())
	}
	return doc
}

func readMeshCacheFile(t *testing.T, path string) *authorbuild.MeshCache {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	format, err := authorbuild.MeshCacheFormatFromPath(path)
	if err != nil {
		t.Fatal(err)
	}
	c, err := authorbuild.ParseMeshCache(data, format)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestMeshCacheCLIRoundTrip(t *testing.T) {
	dir := t.TempDir()
	rig := clitest3.WriteTestRiggedGLBForVAT(t, dir)
	for _, ext := range []string{".pc2", ".mdd"} {
		t.Run(ext, func(t *testing.T) {
			src := filepath.Join(dir, "walk"+ext)
			doc := runMeshCache(t, "export", rig, "-clip", "walk", "-fps", "20", "-o", src)
			if !doc.OK || doc.Export == nil || doc.Export.Frames != 21 || doc.Export.Points != 4 {
				t.Fatalf("export doc %+v %+v", doc.JSONResult, doc.Export)
			}
			applied := filepath.Join(dir, "applied"+ext+".glb")
			doc = runMeshCache(t, "apply", rig, "-cache", src, "-fps", "20", "-o", applied)
			if doc.Apply == nil || doc.Apply.MorphTargets != 21 || doc.Apply.Keys != 21 || len(doc.Apply.Unskinned) != 1 {
				t.Fatalf("apply doc %+v", doc.Apply)
			}
			first, err := os.ReadFile(applied)
			if err != nil {
				t.Fatal(err)
			}
			runMeshCache(t, "apply", rig, "-cache", src, "-fps", "20", "-o", applied)
			if second, _ := os.ReadFile(applied); !bytes.Equal(first, second) {
				t.Fatal("meshcache apply is not deterministic")
			}
			back := filepath.Join(dir, "back"+ext)
			runMeshCache(t, "export", applied, "-clip", authorbuild.DefaultMeshCacheClip, "-fps", "20", "-o", back)
			want, got := readMeshCacheFile(t, src), readMeshCacheFile(t, back)
			if len(got.Frames) != len(want.Frames) {
				t.Fatalf("%d frames back, want %d", len(got.Frames), len(want.Frames))
			}
			moved := false
			for f := range want.Frames {
				for v := range want.Frames[f] {
					for k := range 3 {
						if math.Abs(float64(got.Frames[f][v][k]-want.Frames[f][v][k])) > 1e-5 {
							t.Fatalf("frame %d vertex %d: %v, want %v", f, v, got.Frames[f][v], want.Frames[f][v])
						}
						moved = moved || want.Frames[f][v][k] != want.Frames[0][v][k]
					}
				}
			}
			if !moved {
				t.Fatal("the exported clip does not move")
			}
		})
	}
}

func TestMeshCacheCLIEvalFrame(t *testing.T) {
	dir := t.TempDir()
	rig := clitest3.WriteTestRiggedGLBForVAT(t, dir)
	src := filepath.Join(dir, "walk.mdd")
	runMeshCache(t, "export", rig, "-o", src)
	out := filepath.Join(dir, "frame.glb")
	doc := runMeshCache(t, "apply", rig, "-cache", src, "-play-mode", "custom", "-eval-frame", "15", "-deform-mode", "integrate", "-o", out)
	if doc.Apply == nil || doc.Apply.EvalFrame == nil || *doc.Apply.EvalFrame != 15 || doc.Apply.Clip != "" || doc.Apply.MorphTargets != 0 {
		t.Fatalf("apply doc %+v", doc.Apply)
	}
	// Frame 15 of 30 is the walk's peak: the top vertices sit 0.4 higher and 0.3 forward.
	c := readMeshCacheFile(t, func() string {
		p := filepath.Join(dir, "frame.pc2")
		runMeshCache(t, "export", out, "-o", p)
		return p
	}())
	if top := c.Frames[0][3]; math.Abs(float64(top[1])-1.4) > 1e-5 || math.Abs(float64(top[2])-0.3) > 1e-5 {
		t.Fatalf("baked top vertex %v", top)
	}
}

func TestMeshCacheCLIUsage(t *testing.T) {
	dir := t.TempDir()
	rig := clitest3.WriteTestRiggedGLBForVAT(t, dir)
	small := filepath.Join(dir, "small.pc2")
	data, err := authorbuild.EncodeMeshCache(&authorbuild.MeshCache{Format: authorbuild.MeshCachePC2, Points: 3, Frames: [][][3]float32{make([][3]float32, 3)}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(small, data, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"meshcache"},
		{"meshcache", rig},
		{"meshcache", "bake", rig},
		{"meshcache", "apply", rig},
		{"meshcache", "apply", rig, "-cache", filepath.Join(dir, "x.abc")},
		{"meshcache", "apply", rig, "-cache", small, "-eval-frame", "2"},
		{"meshcache", "apply", rig, "-cache", small, "-play-mode", "custom", "-frame-start", "2"},
		{"meshcache", "apply", rig, "-cache", small, "-factor", "2"},
		{"meshcache", "apply", rig, "-cache", small, "-interpolation", "cubic"},
		{"meshcache", "apply", rig, "-cache", small, "-deform-mode", "add"},
		{"meshcache", "apply", rig, "-cache", small, "-forward-axis", "y", "-up-axis", "-y"},
		{"meshcache", "apply", rig, "-cache", small, "-flip-axis", "w"},
		{"meshcache", "apply", rig, "-cache", small, "-o", filepath.Join(dir, "x.obj")},
		{"meshcache", "apply", rig, "-cache", small, "-o", filepath.Join(dir, "x.glb")},
		{"meshcache", "export", rig},
		{"meshcache", "export", rig, "-o", filepath.Join(dir, "x.obj")},
		{"meshcache", "export", rig, "-o", filepath.Join(dir, "x.pc2"), "-cache", small},
		{"meshcache", "export", rig, "-o", filepath.Join(dir, "x.pc2"), "-space", "local"},
		{"meshcache", "export", rig, "-o", filepath.Join(dir, "x.pc2"), "-fps", "0"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d (stderr %s)", args[1:], code, clicore.ExitUsage, stderr.String())
		}
	}
}
