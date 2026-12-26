package clitests2

import (
	"bytes"
	"encoding/json"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/impostorshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestImpostorShaderSpecMatchesBakeCamera holds impostorshader's frame basis and frame lookup to the orthographic cameras kiln billboard bakes each frame with: the same right and up axes, and a point lands where the camera projects it, v down.
func TestImpostorShaderSpecMatchesBakeCamera(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	center := math3d.Vec3{X: 0.3, Y: 1.2, Z: -0.4}
	const radius = 1.6
	for _, hemi := range []bool{true, false} {
		cells, err := mediatexdelight.OctahedralGrid(8, hemi)
		if err != nil {
			t.Fatal(err)
		}
		for _, cell := range cells {
			d := cell.Direction
			cam := climesh.ImpostorOrthoCamera(center, radius, math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])})
			right, up := impostorshader.FrameBasis(d)
			for i, pair := range [][2][3]float64{{right, vec3f(cam.Right())}, {up, vec3f(cam.Up())}} {
				for k := range 3 {
					if math.Abs(pair[0][k]-pair[1][k]) > 1e-5 {
						t.Fatalf("cell (%d,%d) axis %d: spec %v, camera %v", cell.Col, cell.Row, i, pair[0], pair[1])
					}
				}
			}
			vp := cam.ProjMatrix().Mul(cam.ViewMatrix())
			for range 8 {
				x := [3]float64{(rng.Float64() - 0.5) * radius, (rng.Float64() - 0.5) * radius, (rng.Float64() - 0.5) * radius}
				ndc := vp.TransformPoint(math3d.Vec3{X: center.X + float32(x[0]), Y: center.Y + float32(x[1]), Z: center.Z + float32(x[2])})
				wantU, wantV := float64(ndc.X)*0.5+0.5, 0.5-float64(ndc.Y)*0.5
				ray := [3]float64{-d[0], -d[1], -d[2]}
				u, v := impostorshader.FrameUV(d, x, ray, radius, 0)
				if math.Abs(u-wantU) > 1e-4 || math.Abs(v-wantV) > 1e-4 {
					t.Fatalf("cell (%d,%d) point %v: spec uv (%v,%v), camera (%v,%v)", cell.Col, cell.Row, x, u, v, wantU, wantV)
				}
			}
		}
	}
}

func vec3f(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }

// TestBillboardShaders checks that -shader writes every target's files with the bake's constants, the same bytes on a second run, and leaves the atlases and impostor.json exactly as a run without it writes them.
func TestBillboardShaders(t *testing.T) {
	dir := t.TempDir()
	modelPath := filepath.Join(dir, "sword.glb")
	if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "weapon", "-type", "sword", "-o", modelPath); code != clicore.ExitOK {
		t.Fatalf("weapon sword failed (%d): %s", code, stderr)
	}
	bake := func(name string, extra ...string) (string, climesh.BillboardResult) {
		out := filepath.Join(dir, name)
		args := append([]string{"billboard", "-mode", "octahedral", "-grid", "4", "-atlas-size", "64", "-o", out, "-json"}, extra...)
		code, stdout, stderr := clitest1.RunCapture(t, append(args, modelPath)...)
		if code != clicore.ExitOK {
			t.Fatalf("billboard %v failed (%d): %s", extra, code, stderr)
		}
		var doc climesh.BillboardResult
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		return out, doc
	}
	plain, plainDoc := bake("plain")
	if len(plainDoc.Shaders) != 0 {
		t.Fatalf("shaders without -shader: %v", plainDoc.Shaders)
	}
	if _, err := os.Stat(filepath.Join(plain, "shaders")); !os.IsNotExist(err) {
		t.Fatalf("shaders directory written without -shader: %v", err)
	}
	withShaders, doc := bake("shaded", "-shader", "wgsl,godot,unreal-hlsl,unity-hlsl")
	_, again := bake("shaded2", "-shader", "unity-hlsl,unreal-hlsl,godot,wgsl", "-shader-out", filepath.Join(dir, "elsewhere"))

	for _, name := range []string{"albedo.png", "normal.png", "depth.png", "impostor.json"} {
		a, errA := os.ReadFile(filepath.Join(plain, name))
		b, errB := os.ReadFile(filepath.Join(withShaders, name))
		if errA != nil || errB != nil || !bytes.Equal(a, b) {
			t.Errorf("%s differs with -shader (%v, %v)", name, errA, errB)
		}
	}

	wantNames := []string{"KilnImpostor.hlsl", "KilnImpostorVertex.hlsl", "KilnImpostorPixel.hlsl", "KilnImpostorUnreal.md", "kiln_impostor.gdshader", "kiln_impostor.wgsl"}
	// A -shader-out outside the NSGo Game project of -o gets a copy of the WGSL inside it for the material to name.
	nsgoCopy := filepath.Join(dir, "shaded2", "shaders", "kiln_impostor.wgsl")
	if len(doc.Shaders) != len(wantNames) || len(again.Shaders) != len(wantNames)+1 || again.Shaders[len(wantNames)] != nsgoCopy {
		t.Fatalf("shaders = %v and %v, want %v", doc.Shaders, again.Shaders, wantNames)
	}
	if a, errA := os.ReadFile(doc.Shaders[len(wantNames)-1]); errA != nil {
		t.Fatal(errA)
	} else if b, errB := os.ReadFile(nsgoCopy); errB != nil || !bytes.Equal(a, b) {
		t.Fatalf("the NSGo Game copy of the WGSL differs (%v)", errB)
	}
	if !strings.Contains(string(mustRead(t, filepath.Join(dir, "shaded2", climesh.ImpostorMaterialFile))), "shader: shaders/kiln_impostor.wgsl") {
		t.Error("the material does not name the copy of the WGSL")
	}
	var m mediatexdelight.ImpostorManifest
	raw, err := os.ReadFile(filepath.Join(withShaders, "impostor.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for i, want := range wantNames {
		if doc.Shaders[i] != filepath.Join(withShaders, "shaders", want) || again.Shaders[i] != filepath.Join(dir, "elsewhere", want) {
			t.Fatalf("shader %d = %s and %s, want %s", i, doc.Shaders[i], again.Shaders[i], want)
		}
		a, errA := os.ReadFile(doc.Shaders[i])
		b, errB := os.ReadFile(again.Shaders[i])
		if errA != nil || errB != nil || !bytes.Equal(a, b) {
			t.Fatalf("%s differs between runs (%v, %v)", want, errA, errB)
		}
		if strings.HasSuffix(want, ".md") {
			continue
		}
		for _, v := range []float64{m.ShaderParams.SphereRadius, m.ShaderParams.DepthNear, m.ShaderParams.DepthFar} {
			lit := strconv.FormatFloat(v, 'f', -1, 64)
			if !strings.Contains(string(a), lit) {
				t.Errorf("%s lacks the bake's constant %s", want, lit)
			}
		}
	}
}
