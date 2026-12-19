package clitests3

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
)

const (
	skirtRings    = 9  // waistband ring 0 at y=1 down to the hem, ring 8 at y=0.5
	skirtSegments = 16 // vertices round each ring
)

// writeSkirtGLB writes a flared skirt (radius 0.15 at the waist, 0.3 at the hem) skinned to Hips at the waistband, blending ring by ring into LeftUpLeg or RightUpLeg by side, fully on the legs from the middle ring down.
func writeSkirtGLB(t *testing.T, path string) {
	t.Helper()
	clitest1.WriteSkirtGLBSized(t, path, skirtRings, skirtSegments)
}

type clothmaskDoc struct {
	OK          bool    `json:"ok"`
	Error       string  `json:"error"`
	File        string  `json:"file"`
	Sidecar     string  `json:"sidecar"`
	Script      string  `json:"script"`
	Vertices    int     `json:"vertices"`
	Pinned      int     `json:"pinned"`
	Inside      int     `json:"inside"`
	MinBackstop float64 `json:"minBackstop"`
	MaxBackstop float64 `json:"maxBackstop"`
}

func runClothMask(t *testing.T, args ...string) (int, clothmaskDoc, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"clothmask"}, args...), nil, &stdout, &stderr)
	var doc clothmaskDoc
	if code != clicore.ExitUsage {
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("json: %v\n%s\n%s", err, stdout.String(), stderr.String())
		}
	}
	return code, doc, stderr.String()
}

func TestClothMaskCLI(t *testing.T) {
	dir := t.TempDir()
	skirt := filepath.Join(dir, "skirt.glb")
	body := filepath.Join(dir, "body.glb")
	writeSkirtGLB(t, skirt)
	clitest3.WriteTestGLB(t, body, "torso", clitest1.InternalTestClosedCylinder(0.12, 0.3, 1.2), nil)

	run := func(name string, extra ...string) (clothmaskDoc, []byte, []byte) {
		t.Helper()
		out, side := filepath.Join(dir, name+".glb"), filepath.Join(dir, name+".json")
		args := append([]string{skirt, "-anchor-joints", "Hips", "-max-dist", "0.15", "-falloff", "smooth", "-backstop", body, "-sidecar", side, "-o", out, "-json"}, extra...)
		code, doc, stderr := runClothMask(t, args...)
		if code != clicore.ExitOK || !doc.OK {
			t.Fatalf("clothmask = %d %+v; stderr=%s", code, doc, stderr)
		}
		glb, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		sc, err := os.ReadFile(side)
		if err != nil {
			t.Fatal(err)
		}
		return doc, glb, sc
	}
	doc, glb, sideBytes := run("a", "-pack-vcolor", "r=maxdist,g=backstop")
	if doc.Vertices != skirtRings*skirtSegments || doc.Pinned != 3*skirtSegments {
		t.Errorf("vertices %d pinned %d, want %d and the %d of the three hip-weighted rings", doc.Vertices, doc.Pinned, skirtRings*skirtSegments, 3*skirtSegments)
	}

	maxd, w, err := sceneclothproxy.ReadVertexAttributeGLB(glb, sceneclothproxy.ClothMaxDistAttribute)
	if err != nil || len(maxd) != 1 || w != 1 || len(maxd[0]) != doc.Vertices {
		t.Fatalf("%s: %d primitives of width %d, err %v", sceneclothproxy.ClothMaxDistAttribute, len(maxd), w, err)
	}
	back, w, err := sceneclothproxy.ReadVertexAttributeGLB(glb, sceneclothproxy.ClothBackstopAttribute)
	if err != nil || len(back) != 1 || w != 2 || len(back[0]) != 2*doc.Vertices {
		t.Fatalf("%s: %d primitives of width %d, err %v", sceneclothproxy.ClothBackstopAttribute, len(back), w, err)
	}
	vals := maxd[0]
	for s := range skirtSegments {
		if v := vals[s]; v != 0 {
			t.Errorf("waistband vertex %d MaxDistance %v, want 0", s, v)
		}
		if v := vals[(skirtRings-1)*skirtSegments+s]; v < 0.9*0.15 || v > 0.15+1e-6 {
			t.Errorf("hem vertex %d MaxDistance %v, want near 0.15", s, v)
		}
	}
	for r := 3; r < skirtRings; r++ {
		if a, b := vals[(r-1)*skirtSegments], vals[r*skirtSegments]; b < a {
			t.Errorf("MaxDistance falls from ring %d (%v) to ring %d (%v)", r-1, a, r, b)
		}
	}
	if doc.Inside != 0 || doc.MinBackstop <= 0 {
		t.Errorf("a skirt outside the body has %d vertices inside and backstop min %v, want none and > 0", doc.Inside, doc.MinBackstop)
	}
	for v := range doc.Vertices {
		if d, r := back[0][2*v], back[0][2*v+1]; d <= 0 || math.Abs(float64(r)-1.5) > 1e-6 {
			t.Fatalf("vertex %d backstop (%v, %v), want a positive distance and radius 10 x 0.15", v, d, r)
		}
	}
	if !bytes.Contains(glb, []byte(`"COLOR_0"`)) {
		t.Error("-pack-vcolor wrote no COLOR_0")
	}

	var sc clidraw.ClothMaskSidecar
	if err := json.Unmarshal(sideBytes, &sc); err != nil {
		t.Fatal(err)
	}
	if sc.Unity == nil || sc.Unreal == nil || len(sc.Unity.Meshes) != 1 || len(sc.Unreal.Meshes) != 1 {
		t.Fatalf("sidecar engines: %+v", sc)
	}
	coefs, um := sc.Unity.Meshes[0].Coefficients, sc.Unreal.Meshes[0]
	if len(coefs) != doc.Vertices || len(um.MaxDistance) != doc.Vertices || len(um.BackstopDistance) != doc.Vertices {
		t.Fatalf("sidecar lengths %d %d %d, want %d", len(coefs), len(um.MaxDistance), len(um.BackstopDistance), doc.Vertices)
	}
	for v := range doc.Vertices {
		c := coefs[v]
		if c.MaxDistance != vals[v] || c.CollisionSphereDistance == nil || *c.CollisionSphereDistance != back[0][2*v] {
			t.Fatalf("vertex %d Unity coefficient %+v, attributes %v and %v", v, c, vals[v], back[0][2*v])
		}
		if um.MaxDistance[v] != vals[v]*100 || um.BackstopDistance[v] != back[0][2*v]*100 || um.BackstopRadius[v] != back[0][2*v+1]*100 {
			t.Fatalf("vertex %d Unreal maps %v %v %v cm, attributes %v %v %v m", v, um.MaxDistance[v], um.BackstopDistance[v], um.BackstopRadius[v], vals[v], back[0][2*v], back[0][2*v+1])
		}
	}
	if len(sc.Unreal.Maps) != 3 || math.Abs(float64(sc.Unreal.Maps[0].Max)-15) > 1e-4 || sc.VertexColor["r"] != "maxdist" || sc.VertexColor["g"] != "backstop" {
		t.Errorf("sidecar maps %+v, vertex colour %v", sc.Unreal.Maps, sc.VertexColor)
	}
	py, err := os.ReadFile(doc.Script)
	if err != nil || !strings.Contains(string(py), `"a.json"`) || !strings.Contains(string(py), `"a.glb"`) || strings.Contains(string(py), "%!") {
		t.Fatalf("Unreal script %s: %v\n%s", doc.Script, err, py)
	}

	_, glb2, side2 := run("b", "-pack-vcolor", "r=maxdist,g=backstop")
	side2 = bytes.ReplaceAll(side2, []byte(`"b.`), []byte(`"a.`))
	if !bytes.Equal(glb, glb2) || !bytes.Equal(sideBytes, side2) {
		t.Error("two runs on the same input differ")
	}

	// Without a body, the anchor alone pins and the backstop is absent.
	out := filepath.Join(dir, "c.glb")
	if code, doc, stderr := runClothMask(t, skirt, "-anchor-joints", "Hips", "-out-attr", "_MAXD", "-o", out, "-json"); code != clicore.ExitOK || !doc.OK || doc.Pinned != 3*skirtSegments {
		t.Fatalf("anchor-only clothmask = %d %+v; %s", code, doc, stderr)
	}
	glb3, _ := os.ReadFile(out)
	if bytes.Contains(glb3, []byte(sceneclothproxy.ClothBackstopAttribute)) || !bytes.Contains(glb3, []byte(`"_MAXD"`)) {
		t.Error("anchor-only output must carry _MAXD and no backstop")
	}

	if code, doc, _ := runClothMask(t, skirt, "-anchor-joints", "Neck", "-o", filepath.Join(dir, "d.glb"), "-json"); code == clicore.ExitOK || !strings.Contains(doc.Error, "Neck") {
		t.Errorf("unknown anchor joint = %d %q, want a failure naming it", code, doc.Error)
	}
	for _, args := range [][]string{
		{skirt},
		{skirt, "-anchor-joints", "Hips", "-pin-below", "0.1"},
		{skirt, "-anchor-joints", "Hips", "-engine", "unity"},
		{skirt, "-anchor-joints", "Hips", "-pack-vcolor", "g=backstop"},
		{skirt, "-anchor-joints", "Hips", "-pack-vcolor", "x=maxdist"},
		{skirt, "-anchor-joints", "Hips", "-sidecar", "cloth.yaml"},
	} {
		if code, _, _ := runClothMask(t, args...); code != clicore.ExitUsage {
			t.Errorf("clothmask %v = %d, want ExitUsage", args, code)
		}
	}
}
