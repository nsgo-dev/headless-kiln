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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

type clothproxyDoc struct {
	OK           bool    `json:"ok"`
	Error        string  `json:"error"`
	File         string  `json:"file"`
	Binding      string  `json:"binding"`
	Name         string  `json:"name"`
	Vertices     int     `json:"vertices"`
	MeanEdge     float64 `json:"meanEdge"`
	EdgeCV       float64 `json:"edgeCV"`
	Skinned      bool    `json:"skinned"`
	Render       int     `json:"renderVertices"`
	MaxBindDist  float64 `json:"maxBindDist"`
	MeanBindDist float64 `json:"meanBindDist"`
	Outside      int     `json:"outside"`
}

func runClothProxy(t *testing.T, args ...string) (int, clothproxyDoc) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"clothproxy"}, args...), nil, &stdout, &stderr)
	var doc clothproxyDoc
	if code != clicore.ExitUsage {
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("json: %v\n%s\n%s", err, stdout.String(), stderr.String())
		}
	}
	return code, doc
}

// v64of returns a part's vertex positions in float64; the test skirt's skin binds at rest, so they are its rest world positions too.
func v64of(p *scenemodel.Part) [][3]float64 {
	out := make([][3]float64, len(p.Mesh.Positions))
	for v, q := range p.Mesh.Positions {
		out[v] = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
	}
	return out
}

// TestClothProxyCLI builds a proxy for a dense skinned skirt and checks it end to end from the files: the budget and even edges, skin weights normalised and matching the skirt's at each proxy vertex, the waist pinned, every skirt vertex bound close to the proxy, the skirt following a deformed proxy through the sidecar, and byte-identical reruns.
func TestClothProxyCLI(t *testing.T) {
	const rings, segments = 33, 64
	dir := t.TempDir()
	skirt, body := filepath.Join(dir, "skirt.glb"), filepath.Join(dir, "body.glb")
	clitest1.WriteSkirtGLBSized(t, skirt, rings, segments)
	clitest3.WriteTestGLB(t, body, "torso", clitest1.InternalTestClosedCylinder(0.12, 0.3, 1.2), nil)

	run := func(name string) (clothproxyDoc, []byte, []byte) {
		t.Helper()
		out := filepath.Join(dir, name+".glb")
		code, doc := runClothProxy(t, skirt, "-anchor-joints", "Hips", "-max-verts", "300", "-backstop", body, "-o", out, "-json")
		if code != clicore.ExitOK || !doc.OK {
			t.Fatalf("clothproxy = %d %+v", code, doc)
		}
		glb, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		side, err := os.ReadFile(doc.Binding)
		if err != nil {
			t.Fatal(err)
		}
		return doc, glb, side
	}
	doc, glb, sideBytes := run("a")
	t.Logf("proxy %d vertices, edges mean %.4f CV %.3f; bind mean %.5f max %.5f", doc.Vertices, doc.MeanEdge, doc.EdgeCV, doc.MeanBindDist, doc.MaxBindDist)
	if doc.Name != "skirt"+sceneclothproxy.ClothProxySuffix || !doc.Skinned || doc.Binding != filepath.Join(dir, "a.binding.json") {
		t.Errorf("proxy %q skinned %v binding %q", doc.Name, doc.Skinned, doc.Binding)
	}
	if doc.Vertices > 300 || doc.Vertices < 200 {
		t.Errorf("proxy has %d vertices, want close under the budget of 300", doc.Vertices)
	}
	if doc.EdgeCV > 0.2 {
		t.Errorf("edge length CV %.3f, want an even proxy", doc.EdgeCV)
	}
	if doc.Render != rings*segments || doc.Outside != 0 || doc.MaxBindDist > 0.01 {
		t.Errorf("%d skirt vertices bound, %d outside, max distance %v; want all %d within 0.01 m", doc.Render, doc.Outside, doc.MaxBindDist, rings*segments)
	}

	sc, ds, err := climesh.LoadMeshInput(filepath.Join(dir, "a.glb"))
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load: %v %v", err, ds)
	}
	var garment, proxy *scenemodel.Part
	var proxySkin *scenemodel.Skin
	for _, d := range sc.Built.Drawables {
		switch d.Node.Name {
		case "skirt":
			garment = &d.Parts[0]
		case doc.Name:
			proxy, proxySkin = &d.Parts[0], d.Skin
		}
	}
	if garment == nil || proxy == nil || proxy.Skin == nil || proxySkin == nil {
		t.Fatal("the output lacks the skirt or its skinned proxy")
	}
	if len(proxy.Mesh.Positions) != doc.Vertices {
		t.Fatalf("proxy primitive has %d vertices, report says %d", len(proxy.Mesh.Positions), doc.Vertices)
	}
	ppos, gpos := v64of(proxy), v64of(garment)

	// Weights sum to 1 and match the skirt's Hips weight, max(1 - 2t, 0) at height 1 - t/2.
	hips := -1
	for i, j := range proxySkin.Joints {
		if j.Name == "Hips" {
			hips = i
		}
	}
	worstW := 0.0
	for v, p := range ppos {
		w := proxy.Skin.Weights[v]
		ws := [4]float32{w.X, w.Y, w.Z, w.W}
		sum, h := 0.0, 0.0
		for k := range 4 {
			sum += float64(ws[k])
			if int(proxy.Skin.Joints[v][k]) == hips {
				h += float64(ws[k])
			}
		}
		if math.Abs(sum-1) > 1e-5 {
			t.Fatalf("proxy vertex %d weights sum to %v", v, sum)
		}
		want := max(1-2*(1-p[1])/0.5, 0)
		worstW = max(worstW, math.Abs(h-want))
	}
	if worstW > 0.03 {
		t.Errorf("proxy Hips weight is up to %.4f off the skirt's", worstW)
	}

	// The waist is pinned, the hem free up to the cap, and COLOR_0 carries the same masks.
	maxd, _, err := sceneclothproxy.ReadVertexAttributeGLB(glb, sceneclothproxy.ClothMaxDistAttribute)
	if err != nil || len(maxd) != 1 || len(maxd[0]) != doc.Vertices {
		t.Fatalf("%s: %d primitives, err %v", sceneclothproxy.ClothMaxDistAttribute, len(maxd), err)
	}
	waist, hem := 0, 0
	for v, p := range ppos {
		m := maxd[0][v]
		c := proxy.VertexColors[v]
		if p[1] > 1-1e-5 {
			waist++
			if m != 0 || c.Z != 1 {
				t.Errorf("waist vertex %d: MaxDistance %v, pin colour %v; want pinned", v, m, c.Z)
			}
		}
		if p[1] < 0.5+1e-5 {
			hem++
			if m < 0.9*0.15 || math.Abs(float64(c.X)-float64(m)/0.15) > 1e-3 {
				t.Errorf("hem vertex %d: MaxDistance %v, colour %v; want near the 0.15 cap", v, m, c.X)
			}
		}
	}
	if waist < 8 || hem < 8 {
		t.Errorf("%d proxy vertices on the waistband and %d on the hem, want the outline kept", waist, hem)
	}
	if back, w, err := sceneclothproxy.ReadVertexAttributeGLB(glb, sceneclothproxy.ClothBackstopAttribute); err != nil || len(back) != 1 || w != 2 {
		t.Errorf("%s: %d primitives of width %d, err %v", sceneclothproxy.ClothBackstopAttribute, len(back), w, err)
	}

	// Reconstruct the skirt from the sidecar on a proxy moved rigidly, then bent by a smooth wave.
	var side clidraw.ClothProxySidecar
	if err := json.Unmarshal(sideBytes, &side); err != nil {
		t.Fatal(err)
	}
	if len(side.Parts) != 1 || side.Parts[0].Vertices != len(gpos) || len(side.Parts[0].Tri) != 3*len(gpos) || side.Engines["unreal"] == nil || side.Engines["nsgo"] == nil {
		t.Fatalf("sidecar parts %+v", len(side.Parts))
	}
	sp := side.Parts[0]
	reconstruct := func(px [][3]float64) [][3]float64 {
		out := make([][3]float64, sp.Vertices)
		for v := range out {
			var x [3][3]float64
			for k := range 3 {
				x[k] = px[sp.Tri[3*v+k]]
			}
			e1, e2 := clitest1.Sub3f(x[1], x[0]), clitest1.Sub3f(x[2], x[0])
			tn := unit3f(e1)
			n := unit3f(cross3f(e1, e2))
			s := cross3f(n, tn)
			for c := range 3 {
				out[v][c] = float64(sp.Bary[3*v])*x[0][c] + float64(sp.Bary[3*v+1])*x[1][c] + float64(sp.Bary[3*v+2])*x[2][c] +
					float64(sp.Offset[3*v])*tn[c] + float64(sp.Offset[3*v+1])*s[c] + float64(sp.Offset[3*v+2])*n[c]
			}
		}
		return out
	}
	check := func(name string, f func([3]float64) [3]float64, tol float64) {
		t.Helper()
		moved := make([][3]float64, len(ppos))
		for v, p := range ppos {
			moved[v] = f(p)
		}
		got := reconstruct(moved)
		worst := 0.0
		for v, p := range gpos {
			want := f(p)
			worst = max(worst, math.Sqrt((got[v][0]-want[0])*(got[v][0]-want[0])+(got[v][1]-want[1])*(got[v][1]-want[1])+(got[v][2]-want[2])*(got[v][2]-want[2])))
		}
		t.Logf("%s round trip: worst %.6f m", name, worst)
		if worst > tol {
			t.Errorf("%s: the skirt strays %.6f m from the deformed proxy's, want under %v", name, worst, tol)
		}
	}
	check("rest", func(p [3]float64) [3]float64 { return p }, 1e-5)
	check("rigid", func(p [3]float64) [3]float64 {
		c, s := math.Cos(0.8), math.Sin(0.8)
		return [3]float64{c*p[0] + s*p[2] + 0.4, p[1] - 0.2, -s*p[0] + c*p[2] + 1}
	}, 1e-4)
	check("wave", func(p [3]float64) [3]float64 {
		k := 2 * math.Pi / 0.8
		return [3]float64{p[0] + 0.03*math.Sin(k*p[1]), p[1] + 0.02*math.Sin(k*p[0]), p[2] + 0.03*math.Cos(k*p[1]+0.5)}
	}, 0.005)

	_, glb2, side2 := run("b")
	if !bytes.Equal(glb, glb2) || !bytes.Equal(sideBytes, bytes.ReplaceAll(side2, []byte(`"b.glb"`), []byte(`"a.glb"`))) {
		t.Error("two runs on one skirt differ")
	}

	if code, doc := runClothProxy(t, skirt, "-garment", "cape", "-anchor-joints", "Hips", "-o", filepath.Join(dir, "c.glb"), "-json"); code == clicore.ExitOK || !strings.Contains(doc.Error, "skirt") {
		t.Errorf("an unknown garment: exit %d error %q, want a failure naming the meshes", code, doc.Error)
	}
	if code, _ := runClothProxy(t, skirt, "-max-verts", "300"); code != clicore.ExitUsage {
		t.Errorf("no pin source: exit %d, want usage", code)
	}
}

func cross3f(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func unit3f(a [3]float64) [3]float64 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}
