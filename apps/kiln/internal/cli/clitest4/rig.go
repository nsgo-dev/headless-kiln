package clitest4

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// rigModel rigs the model at path with kiln rig and its extra flags into dir, and returns the output's path and the JSON report.
func RigModel(t *testing.T, dir, path string, flags ...string) (string, clitintmask.RigResult) {
	t.Helper()
	out := filepath.Join(dir, strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))+"-rigged.glb")
	args := append([]string{"rig", path, "-o", out, "-json"}, flags...)
	code, st, stderr := clitest1.RunCapture(t, args...)
	var rr clitintmask.RigResult
	clitest1.DecodeOne(t, st, &rr)
	if code != clicore.ExitOK {
		t.Fatalf("rig: exit %d\n%s\n%s", code, st, stderr)
	}
	return out, rr
}

// checkInScene runs kiln check on a scene holding the model at path, which runs the skin checks a bare model file does not get, and returns its findings.
func CheckInScene(t *testing.T, path string) []diag.Diagnostic {
	t.Helper()
	sc := clitest1.WriteTestFile(t, path+".scene.yaml", fmt.Sprintf("version: 4\nname: check\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        \"y\": 1\n        posZ: 4\n        camera:\n          current: true\n      - id: sun\n        \"y\": 3\n        rotX: -0.9\n        light:\n          kind: directional\n      - id: m\n        model: %q\n", filepath.Base(path)))
	_, st, _ := clitest1.RunCapture(t, "check", sc, "-json")
	var r clicore.JSONResult
	clitest1.DecodeOne(t, st, &r)
	return r.Diagnostics
}

func PlainToonRigSource(t *testing.T, dir string) string {
	t.Helper()
	return ToonRigSource(t, dir, scenefbx.ToonLook{Part: "skin", Toon: scenefbx.ToonBands{Bands: 3}})
}

// toonRigSource writes rigHuman to dir with one material, skin, carrying look.
func ToonRigSource(t *testing.T, dir string, look scenefbx.ToonLook) string {
	t.Helper()
	sc := clitest2.LoadRestScene(t, clitest2.RigHuman)
	for _, d := range sc.Built.Drawables {
		for i := range d.Parts {
			d.Parts[i].Material.Name = "skin"
		}
	}
	data, err := sceneexportglb.EncodeGLBFull(sc.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err = scenefbx.WriteGLBToon(data, map[string]scenefbx.ToonLook{"skin": look})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "plain.glb")
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

// ChibiRigSource builds an unskinned anime-chibi mesh (body + head) with PBR-safe albedo and optional toon material metadata, writes it to dir/chibi.glb, and returns its path.
func ChibiRigSource(t *testing.T, dir string, toon bool) string {
	t.Helper()
	lm, err := basebody.TemplateLandmarks(basebody.TemplateAnimeChibi)
	if err != nil {
		t.Fatal(err)
	}
	sk, err := basebody.NewSkeletonFor(basebody.TemplateAnimeChibi, lm)
	if err != nil {
		t.Fatal(err)
	}
	full, err := basebody.Build(append(basebody.Layout(sk), basebody.HeadTube(sk)))
	if err != nil {
		t.Fatal(err)
	}
	pos := make([]math3d.Vec3, len(full.Pos))
	nrm := make([]math3d.Vec3, len(full.Pos))
	uvs := make([]math3d.Vec2, len(full.Pos))
	for i, p := range full.Pos {
		pos[i] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
		if i < len(full.Nrm) {
			nrm[i] = math3d.Vec3{X: float32(full.Nrm[i][0]), Y: float32(full.Nrm[i][1]), Z: float32(full.Nrm[i][2])}
		} else {
			nrm[i] = math3d.Vec3{Y: 1}
		}
		if i < len(full.UV) {
			uvs[i] = math3d.Vec2{X: float32(full.UV[i][0]), Y: float32(full.UV[i][1])}
		}
	}
	idx := make([]uint32, 0, len(full.Quads)*6+len(full.Tubes)*3)
	for _, q := range full.Quads {
		a, b, c, d := uint32(q[0]), uint32(q[1]), uint32(q[2]), uint32(q[3])
		idx = append(idx, a, b, c, a, c, d)
	}
	// Connect overlapping tubes with sliver triangles so autorig treats the chibi figure as one connected body rather than detached props.
	for ti := 1; ti < len(full.Tubes); ti++ {
		a := full.Vertex(ti, 0, 0)
		pa := full.Pos[a]
		best, bd := -1, math.Inf(1)
		for v, pv := range full.Pos {
			if full.Tube[v] == ti {
				continue
			}
			dx, dy, dz := pv[0]-pa[0], pv[1]-pa[1], pv[2]-pa[2]
			if d := dx*dx + dy*dy + dz*dz; d < bd {
				best, bd = v, d
			}
		}
		if best >= 0 {
			idx = append(idx, uint32(a), uint32(a+1), uint32(best))
		}
	}
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)
	node := scene3d.NewNode("chibi")
	_ = layer.AddChild(node)
	mat := scenemodel.Material{
		Name:      "skin",
		BaseColor: math3d.Vec4{X: 0.72, Y: 0.56, Z: 0.46, W: 1},
		Roughness: 0.7,
		Metallic:  0,
	}
	mesh := render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
	built := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "chibi",
			Parts:  []scenemodel.Part{{Mesh: mesh, MeshID: 1, Material: mat, MaterialID: 1}},
		}},
		Layers:  map[string]*scene3d.Node{"main": layer},
		Objects: map[string]*scene3d.Node{"chibi": node},
	}
	data, err := sceneexportglb.EncodeGLBFull(built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if toon {
		data, err = scenefbx.WriteGLBToon(data, map[string]scenefbx.ToonLook{
			"skin": {Part: "skin", Toon: scenefbx.ToonBands{Bands: 3}},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "chibi.glb")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
