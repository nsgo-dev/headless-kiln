package clitests15

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
)

// polygonCage is an .obj box 2 m on edge from the ground up with three by three quads to a side, its top of another material, the UVs of each side its own.
func polygonCage(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("mtllib cage.mtl\no cage\n")
	vert := map[[3]int]int{}
	var faces [2]strings.Builder
	uvs := 0
	// Each side is spanned by u and v from its corner o, u cross v pointing out.
	for i, side := range [][3][3]int{
		{{0, 3, 0}, {0, 0, 1}, {1, 0, 0}},
		{{0, 0, 0}, {1, 0, 0}, {0, 0, 1}},
		{{0, 0, 0}, {0, 0, 1}, {0, 1, 0}},
		{{3, 0, 0}, {0, 1, 0}, {0, 0, 1}},
		{{0, 0, 0}, {0, 1, 0}, {1, 0, 0}},
		{{0, 0, 3}, {1, 0, 0}, {0, 1, 0}},
	} {
		out := &faces[min(i, 1)]
		for q := range 9 {
			out.WriteString("f")
			for _, c := range [4][2]int{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
				x, y := q%3+c[0], q/3+c[1]
				var p [3]int
				for k := range p {
					p[k] = side[0][k] + x*side[1][k] + y*side[2][k]
				}
				if vert[p] == 0 {
					vert[p] = len(vert) + 1
					fmt.Fprintf(&b, "v %.6f %.6f %.6f\n", float64(p[0])*2/3-1, float64(p[1])*2/3, float64(p[2])*2/3-1)
				}
				uvs++
				fmt.Fprintf(&b, "vt %.6f %.6f\n", (float64(i%3)+float64(x)/3)/3, (float64(i/3)+float64(y)/3)/2)
				fmt.Fprintf(out, " %d/%d", vert[p], uvs)
			}
			out.WriteString("\n")
		}
	}
	b.WriteString("usemtl trim\n" + faces[0].String() + "usemtl paint\n" + faces[1].String())
	path := filepath.Join(dir, "cage.obj")
	for name, text := range map[string]string{"cage.obj": b.String(), "cage.mtl": "newmtl paint\nKd 0.2 0.4 0.8\nnewmtl trim\nKd 0.8 0.7 0.3\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

// faceCounts are the triangles, quads and larger polygons of a model file, how many corners they have together and how many triangles are flat.
type faceCounts struct{ tris, quads, ngons, corners, flat int }

func countFaces(t *testing.T, path string) (c faceCounts, materials int) {
	t.Helper()
	sc, ds, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil {
		t.Fatalf("load %s: %v %v", path, err, ds)
	}
	for _, d := range sc.Built.Drawables {
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			materials++
			if len(m.UVs) != len(m.Positions) {
				t.Errorf("%s: a part has %d UVs for %d vertices", filepath.Base(path), len(m.UVs), len(m.Positions))
			}
			meshfaces.Each(m, func(corners []uint32) {
				c.corners += len(corners)
				switch len(corners) {
				case 3:
					c.tris++
				case 4:
					c.quads++
				default:
					c.ngons++
				}
			})
			for i := 0; i+2 < len(m.Indices); i += 3 {
				a, b, e := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
				if area := math.Sqrt(float64(b.Sub(a).Cross(e.Sub(a)).LenSq())) / 2; area < 1e-10 {
					c.flat++
				}
			}
		}
	}
	return c, materials
}

// TestPolygonsSurviveAChainOfEdits takes a cage of quads through inset, extrude, bevel, boolean and subdivision in the file formats that hold polygons and in .glb, which holds triangles.
func TestPolygonsSurviveAChainOfEdits(t *testing.T) {
	for _, tc := range []struct {
		name string
		ext  [5]string
	}{
		{"obj", [5]string{".obj", ".obj", ".obj", ".obj", ".obj"}},
		{"glb", [5]string{".glb", ".glb", ".glb", ".glb", ".obj"}},
		{"mixed", [5]string{".fbx", ".ply", ".fbx", ".usda", ".fbx"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			in := polygonCage(t, dir)
			if c, _ := countFaces(t, in); c != (faceCounts{quads: 54, corners: 216}) {
				t.Fatalf("the cage reads as %+v, want 54 quads", c)
			}
			cutter := filepath.Join(dir, "cutter.obj")
			cube := "v -.2 -1 -.2\nv .2 -1 -.2\nv .2 3 -.2\nv -.2 3 -.2\nv -.2 -1 .2\nv .2 -1 .2\nv .2 3 .2\nv -.2 3 .2\nf 1 4 3 2\nf 5 6 7 8\nf 1 2 6 5\nf 4 8 7 3\nf 1 5 8 4\nf 2 3 7 6\n"
			if err := os.WriteFile(cutter, []byte(cube), 0o644); err != nil {
				t.Fatal(err)
			}
			var got []faceCounts
			step := func(name string, args ...string) {
				out := filepath.Join(dir, fmt.Sprintf("%d-%s%s", len(got), name, tc.ext[len(got)]))
				args = append([]string{name, "-o", out}, args...)
				if code, stdout, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
					t.Fatalf("%v: exit %d: %s%s", args, code, stdout, stderr)
				}
				in = out
				c, _ := countFaces(t, in)
				if c.flat > 0 {
					t.Errorf("%s: %d triangles without area", name, c.flat)
				}
				got = append(got, c)
			}
			step("inset", "-region", "-faces", "normal:0,1,0&box:-0.3,1.9,-0.3,0.3,2.1,0.3", "-width", "0.1", in)
			step("meshextrude", "-region", "-faces", "normal:0,1,0&box:-0.3,1.9,-0.3,0.3,2.1,0.3&sphere:0,2,0,0.15", "-distance", "0.4", in)
			step("bevel", "-width", "0.05", "-angle", "30", in)
			step("boolean", "-offset", "0.61,0,0.13", in, cutter)
			before, _ := countFaces(t, in)
			step("subdiv", "-scheme", "catmull", "-levels", "1", in)

			if want := (faceCounts{quads: 58, corners: 232}); got[0] != want {
				t.Errorf("inset leaves %+v, want %+v", got[0], want)
			}
			if want := (faceCounts{quads: 62, corners: 248}); got[1] != want {
				t.Errorf("extrude leaves %+v, want %+v", got[1], want)
			}
			// The bevel keeps the 62 quads and adds three along each of the 12 edges of the box and one along each of the 12 of the boss, and triangles where three edges meet.
			if c := got[2]; c.quads != 62+12*3+12 || c.tris > 16 {
				t.Errorf("bevel leaves %+v", c)
			}
			// The square hole goes through one quad of the top and one of the bottom, or a few, and its own four sides are quads.
			if c := got[3]; c.quads < got[2].quads-8 || c.tris > got[2].tris+16 {
				t.Errorf("boolean leaves %+v of %+v", c, got[2])
			}
			if c := got[4]; c.tris != 0 || c.ngons != 0 || c.quads != before.corners {
				t.Errorf("subdivision leaves %+v, want a quad for each of %d corners", c, before.corners)
			}
			t.Logf("%s: %+v", tc.name, got)
		})
	}
}

// TestMeshToolsKeepPolygons runs the mesh tools on the cage of 54 quads, each through a .glb, which must name what each leaves.
func TestMeshToolsKeepPolygons(t *testing.T) {
	dir := t.TempDir()
	cage := polygonCage(t, dir)
	graph := filepath.Join(dir, "spread.geonodes.yaml")
	if err := os.WriteFile(graph, []byte("inputs: {model: geometry}\nnodes:\n  out: {type: Extrude Mesh, mode: FACES, in: {Mesh: input.model, Offset Scale: 0.1, Individual: true}}\noutput: out\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args               []string
		tris, quads, ngons int
	}{
		{[]string{"array", "-count", "3", "-offset", "5,0,0"}, 0, 162, 0},
		{[]string{"mirror", "-axis", "x", "-plane-offset", "3"}, 0, 108, 0},
		{[]string{"mirror", "-axis", "x", "-bisect"}, 0, 66, 0},
		{[]string{"meshclean"}, 0, 54, 0},
		{[]string{"weld"}, 0, 54, 0},
		// The axis of the cylinder goes through the middle of the top and the bottom, so its seam cuts those two quads.
		{[]string{"unwrap"}, 4, 52, 0},
		{[]string{"unwrap", "-mode", "planar"}, 0, 54, 0},
		{[]string{"edgesplit"}, 0, 54, 0},
		{[]string{"meshquantize"}, 0, 54, 0},
		{[]string{"meshinflate", "-amount", "0.05"}, 0, 54, 0},
		// The two materials are one closed surface, so there is no rim where they meet.
		{[]string{"solidify", "-thickness", "0.05"}, 0, 108, 0},
		{[]string{"mesh", "-solidify", "0.05"}, 0, 108, 0},
		{[]string{"maskextract", "-mask", "box:-2,-1,-2,2,3,2", "-thickness", "0.05"}, 0, 108, 0},
		{[]string{"meshdouble"}, 0, 108, 0},
		{[]string{"loopcut", "-axis", "y", "-at", "1"}, 0, 66, 0},
		{[]string{"bisect", "-plane", "y", "-ratio", "0.5", "-fill=false"}, 0, 33, 0},
		{[]string{"bisect", "-plane", "y", "-ratio", "0.5"}, 0, 33, 1},
		{[]string{"subdiv", "-scheme", "simple", "-levels", "1"}, 0, 216, 0},
		{[]string{"inset", "-thickness", "0.3"}, 0, 270, 0},
		{[]string{"meshextrude", "-distance", "0.1", "-select", "up"}, 0, 54 + 9*4, 0},
		{[]string{"meshformula", cage, "x = x*1.1 + 0.1*y*y"}, 0, 54, 0},
		// Formulas per face are per triangle, and half a quad is a triangle.
		{[]string{"meshformula", "-on", "face", cage, "delete = face < 1"}, 1, 53, 0},
		{[]string{"meshnodes", graph, cage}, 0, 54 + 54*4, 0},
	} {
		t.Run(strings.ReplaceAll(strings.Join(tc.args, " "), dir+string(filepath.Separator), ""), func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out.glb")
			args := append([]string{tc.args[0], "-o", out}, tc.args[1:]...)
			if !slices.Contains(args, cage) {
				args = append(args, cage)
			}
			if code, stdout, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
				t.Fatalf("exit %d: %s%s", code, stdout, stderr)
			}
			if c, _ := countFaces(t, out); c.tris != tc.tris || c.quads != tc.quads || c.ngons != tc.ngons || c.flat != 0 {
				t.Errorf("leaves %+v, want %d triangles, %d quads and %d larger polygons", c, tc.tris, tc.quads, tc.ngons)
			}
		})
	}
}

// TestEditsCloseWhereMaterialsMeet checks that the tools which cut or thicken a surface leave a box whose top is of another material closed.
func TestEditsCloseWhereMaterialsMeet(t *testing.T) {
	dir := t.TempDir()
	cage := polygonCage(t, dir)
	for _, args := range [][]string{
		{"bevel", "-width", "0.05", "-segments", "2"},
		{"bevel", "-width", "0.05", "-segments", "2", "-material", "trim"},
		{"bevel", "-width", "0.05", "-segments", "3", "-affect", "vertices"},
		{"bevel", "-width", "0.02", "-thickness", "0.2"},
		{"solidify", "-thickness", "0.2", "-offset", "0"},
		{"mesh", "-solidify", "0.2", "-solidify-offset", "0"},
		{"stack", "-stack", solidifyStack(t, dir)},
		{"maskextract", "-mask", "box:-2,1,-2,2,3,2", "-thickness", "0.1"},
		{"maskextract", "-mask", "box:-2,-1,-2,2,3,2", "-thickness", "0.1"},
		{"loopcut", "-near", "1,1.9,0"},
		{"loopcut", "-offset-sharp", "0.1"},
		{"inset", "-region", "-faces", "normal:0,1,0|normal:1,0,0", "-width", "0.05"},
		{"meshextrude", "-region", "-faces", "normal:0,1,0|normal:1,0,0", "-distance", "0.2"},
	} {
		out := filepath.Join(dir, "out.glb")
		if code, stdout, stderr := clitest1.RunCapture(t, append(append([]string{args[0], "-o", out}, args[1:]...), cage)...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d: %s%s", args, code, stdout, stderr)
		}
		if code, stdout, stderr := clitest1.RunCapture(t, "check", out, "-require-whole-watertight"); code != clicore.ExitOK {
			t.Errorf("%v leaves a model check does not pass: %s%s", args, stdout, stderr)
		}
		if _, materials := countFaces(t, out); materials != 2 {
			t.Errorf("%v leaves %d materials, want 2", args, materials)
		}
	}
	code, _, stderr := clitest1.RunCapture(t, "bevel", "-o", filepath.Join(dir, "out.glb"), "-material", "gold", cage)
	if code != clicore.ExitUsage || !strings.Contains(stderr, `"gold"`) || !strings.Contains(stderr, "paint, trim") {
		t.Errorf("-material gold: exit %d: %s, want an error naming the model's materials", code, stderr)
	}
}

// solidifyStack is a modifier stack that gives a model walls 0.1 m thick.
func solidifyStack(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "shell.stack.yaml")
	if err := os.WriteFile(path, []byte("modifiers:\n  - type: solidify\n    thickness: 0.1\n    offset: 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// crowdedEdges counts the edges of a model file, all its parts together, that more than two triangles run along.
func crowdedEdges(t *testing.T, path string) int {
	t.Helper()
	sc, ds, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil {
		t.Fatalf("load %s: %v %v", path, err, ds)
	}
	uses := map[[2]scenecore3.QuantVert]int{}
	for _, d := range sc.Built.Drawables {
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			for i := 0; i+2 < len(m.Indices); i += 3 {
				for k := range 3 {
					a, b := scenecore5.QuantizeWorld(m.Positions[m.Indices[i+k]]), scenecore5.QuantizeWorld(m.Positions[m.Indices[i+(k+1)%3]])
					if a == b {
						continue
					}
					if uses[[2]scenecore3.QuantVert{b, a}] > 0 {
						a, b = b, a
					}
					uses[[2]scenecore3.QuantVert{a, b}]++
				}
			}
		}
	}
	crowded := 0
	for _, n := range uses {
		if n > 2 {
			crowded++
		}
	}
	return crowded
}

// TestThickeningTwoMaterialsIsThickeningOne checks that the commands which give a surface thickness make of a box in two materials what they make of it in one, with no edge more than two faces share.
func TestThickeningTwoMaterialsIsThickeningOne(t *testing.T) {
	dir := t.TempDir()
	two := polygonCage(t, dir)
	text, err := os.ReadFile(two)
	if err != nil {
		t.Fatal(err)
	}
	one := filepath.Join(dir, "one.obj")
	if err := os.WriteFile(one, []byte(strings.ReplaceAll(string(text), "usemtl paint", "usemtl trim")), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"mesh", "-solidify", "0.1"},
		{"stack", "-stack", solidifyStack(t, dir)},
		{"wire", "-thickness", "0.02"},
		{"wire", "-thickness", "0.02", "-skip-diagonals=false"},
		{"wire", "-thickness", "0.02", "-min-angle", "30", "-replace=false"},
		{"maskextract", "-mask", "box:-2,1,-2,2,3,2", "-thickness", "0.1"},
		{"maskextract", "-mask", "box:-2,1,-2,0.5,3,0.5", "-thickness", "0.1"},
		{"maskextract", "-mask", "box:-2,1,-2,0.5,3,0.5", "-thickness", "0"},
	} {
		var counts [2]faceCounts
		for i, in := range []string{one, two} {
			out := filepath.Join(dir, "out.glb")
			if code, stdout, stderr := clitest1.RunCapture(t, append(append([]string{args[0], "-o", out}, args[1:]...), in)...); code != clicore.ExitOK {
				t.Fatalf("%v: exit %d: %s%s", args, code, stdout, stderr)
			}
			counts[i], _ = countFaces(t, out)
			if n := crowdedEdges(t, out); n != 0 {
				t.Errorf("%v of %s: %d edges have more than two faces", args, filepath.Base(in), n)
			}
		}
		if counts[0] != counts[1] {
			t.Errorf("%v leaves %+v of two materials and %+v of one", args, counts[1], counts[0])
		}
	}
}
