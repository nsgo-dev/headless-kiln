package clitests4

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/alembic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
)

// abcFrames reads an archive written by ExportAlembic back into one cache frame per sample: every Xform's PolyMesh P in turn, moved to world space by the Xform's matrix when world is set.
func abcFrames(t *testing.T, path string, world bool) (*alembic.ArchiveInfo, [][][3]float32) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	a, err := alembic.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	var frames [][][3]float32
	for _, x := range a.Top.Children {
		if len(x.Children) != 1 {
			t.Fatalf("xform %s has %d children", x.Name, len(x.Children))
		}
		g := x.Children[0].Prop(".geom")
		p := g.Prop("P")
		if frames == nil {
			frames = make([][][3]float32, p.NumSamples)
		}
		if p.NumSamples != len(frames) {
			t.Fatalf("%s has %d samples, another mesh %d", x.Name, p.NumSamples, len(frames))
		}
		for _, name := range []string{".faceIndices", ".faceCounts"} {
			if pr := g.Prop(name); pr == nil || !pr.Constant() || pr.NumSamples != len(frames) {
				t.Fatalf("%s %s is not constant over %d samples: %+v", x.Name, name, len(frames), pr)
			}
		}
		vals := x.Prop(".xform").Prop(".vals")
		for f := range frames {
			v, err := p.Float32s(f)
			if err != nil {
				t.Fatal(err)
			}
			m, err := vals.Float64s(f)
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i+2 < len(v); i += 3 {
				q := [3]float32{v[i], v[i+1], v[i+2]}
				if world {
					for r := range 3 {
						q[r] = float32(m[r]*float64(v[i]) + m[4+r]*float64(v[i+1]) + m[8+r]*float64(v[i+2]) + m[12+r])
					}
				}
				frames[f] = append(frames[f], q)
			}
		}
	}
	return a, frames
}

func readPC2(t *testing.T, path string) *authorbuild.MeshCache {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	c, err := authorbuild.ParseMeshCache(data, authorbuild.MeshCachePC2)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func assertFramesNear(t *testing.T, what string, got [][][3]float32, want [][][3]float32, tol float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d frames, want %d", what, len(got), len(want))
	}
	moved := false
	for f := range want {
		if len(got[f]) != len(want[f]) {
			t.Fatalf("%s frame %d: %d points, want %d", what, f, len(got[f]), len(want[f]))
		}
		for v := range want[f] {
			for k := range 3 {
				if d := math.Abs(float64(got[f][v][k] - want[f][v][k])); d > tol {
					t.Fatalf("%s frame %d point %d: %v, want %v", what, f, v, got[f][v], want[f][v])
				}
				moved = moved || want[f][v][k] != want[0][v][k]
			}
		}
	}
	if len(want) > 1 && !moved {
		t.Fatalf("%s: nothing moves, so the comparison proves nothing", what)
	}
}

// TestExportModelAlembicMatchesPC2 exports a model file's clip to an .abc, as kiln meshcache export did before kiln export took model files, and matches it against meshcache's .pc2 of the same clip.
func TestExportModelAlembicMatchesPC2(t *testing.T) {
	dir := t.TempDir()
	walk := filepath.Join(dir, "walk.glb")
	clitest4.WritePlantedWalkGLB(t, walk)
	run := func(args ...string) {
		t.Helper()
		if code, stdout, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s\n%s", args, code, stdout, stderr)
		}
	}
	for _, space := range []string{"object", "world"} {
		pc2, abc := filepath.Join(dir, space+".pc2"), filepath.Join(dir, space+".abc")
		run("meshcache", "export", walk, "-fps", "24", "-space", space, "-o", pc2)
		run("export", walk, "-fps", "24", "-space", space, "-o", abc)
		c := readPC2(t, pc2)
		a, frames := abcFrames(t, abc, false)
		if len(frames) != len(c.Frames) || len(frames) != 25 {
			t.Fatalf("%s: %d abc frames, %d pc2 frames, want 25", space, len(frames), len(c.Frames))
		}
		if ts := a.TimeSamplings[1]; math.Abs(ts.TimePerCycle-1.0/24) > 1e-15 || ts.MaxSamples != 25 {
			t.Fatalf("%s: time sampling %+v", space, ts)
		}
		assertFramesNear(t, space+" P", frames, c.Frames, 0)

		again := filepath.Join(dir, space+"-again.abc")
		run("export", walk, "-fps", "24", "-space", space, "-o", again)
		first, _ := os.ReadFile(abc)
		second, _ := os.ReadFile(again)
		if !bytes.Equal(first, second) {
			t.Fatalf("%s: two exports differ", space)
		}
	}
	// Object-space P under its Xform's matrices lands where the world-space cache does.
	_, placed := abcFrames(t, filepath.Join(dir, "object.abc"), true)
	assertFramesNear(t, "object P placed by its xform", placed, readPC2(t, filepath.Join(dir, "world.pc2")).Frames, 1e-5)

	for _, args := range [][]string{
		{"meshcache", "export", walk, "-o", filepath.Join(dir, "bad.abc")},
		{"export", walk, "-space", "local", "-o", filepath.Join(dir, "bad.abc")},
		{"export", walk, "-o", filepath.Join(dir, "bad.glb")},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Fatalf("%v: exit %d, want usage", args, code)
		}
	}
}

func TestClothSimAlembicMatchesMorph(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "flag.glb")
	clitest1.WriteClothSheetTestGLB(t, in, false)
	bake := []string{"clothsim", in, "-wind", "3.5,0,1.0", "-frames", "8", "-fps", "24", "-warmup", "4", "-seed", "5"}
	morph, abc, pc2 := filepath.Join(dir, "flag-morph.glb"), filepath.Join(dir, "flag.abc"), filepath.Join(dir, "flag.pc2")
	for _, args := range [][]string{
		append(slices.Clone(bake), "-animate", "-o", morph),
		append(slices.Clone(bake), "-format", "abc", "-o", abc),
		{"meshcache", "export", morph, "-fps", "24", "-o", pc2},
	} {
		if code, stdout, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s\n%s", args, code, stdout, stderr)
		}
	}
	_, frames := abcFrames(t, abc, false)
	c := readPC2(t, pc2)
	if len(frames) != 8 {
		t.Fatalf("%d frames, want the 8 baked", len(frames))
	}
	assertFramesNear(t, "cloth P", frames, c.Frames, 0)
	assertDecodesBack(t, abc)

	if code, _, _ := clitest1.RunCapture(t, append(slices.Clone(bake), "-format", "abc", "-o", filepath.Join(dir, "x.glb"))...); code != clicore.ExitUsage {
		t.Fatalf("-format abc with a .glb: exit %d, want usage", code)
	}
}

func TestHairCardGroomRoundTrips(t *testing.T) {
	dir := t.TempDir()
	glb, abc := filepath.Join(dir, "hair.glb"), filepath.Join(dir, "hair.abc")
	if code, stdout, stderr := clitest1.RunCapture(t, "gen", "mesh", "haircard", "-style", "long", "-strands", "12", "-segments", "6", "-seed", "3", "-o", glb, "-groom", abc, "-json"); code != clicore.ExitOK {
		t.Fatalf("haircard -groom: exit %d\n%s\n%s", code, stdout, stderr)
	}
	sc, _, err := scenespline.BuildHairCards(scenescatter.HairCardSpec{Style: "long", Strands: 12, Segments: 6, Seed: 3})
	if err != nil {
		t.Fatal(err)
	}
	want := sc.HairGroom()
	data, err := os.ReadFile(abc)
	if err != nil {
		t.Fatal(err)
	}
	a, err := alembic.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	root := a.Top.Child("hair_long")
	if root == nil || len(root.Children) != 1 {
		t.Fatalf("groom root: %+v", root)
	}
	if v, _ := root.Prop(".xform").Prop(".arbGeomParams").Prop("groom_version_minor").Sample(0); !bytes.Equal(v, []byte{5, 0}) {
		t.Fatalf("groom_version_minor = %v", v)
	}
	curves := root.Find("hair_long_Group_0_Strands/Curves")
	if curves == nil || curves.Meta["schema"] != "AbcGeom_Curve_v2" {
		t.Fatalf("strand curves: %+v", curves)
	}
	g := curves.Prop(".geom")
	counts, _ := g.Prop("nVertices").Int32s(0)
	p, _ := g.Prop("P").Float32s(0)
	w, _ := g.Prop("width").Float32s(0)
	uv, _ := g.Prop(".arbGeomParams").Prop("groom_root_uv").Float32s(0)
	if len(counts) != 12 || len(uv) != 24 {
		t.Fatalf("%d curves and %d root UV values, want 12 strands", len(counts), len(uv))
	}
	k := 0
	for i, s := range want.Strands {
		if int(counts[i]) != len(s.Points) || len(s.Points) != 7 {
			t.Fatalf("strand %d: %d points, want %d (7)", i, counts[i], len(s.Points))
		}
		for j, q := range s.Points {
			if p[3*k] != float32(q[0]) || p[3*k+1] != float32(q[1]) || p[3*k+2] != float32(q[2]) || w[k] != float32(s.Widths[j]) {
				t.Fatalf("strand %d point %d: %v width %v, want %v width %v", i, j, p[3*k:3*k+3], w[k], q, s.Widths[j])
			}
			k++
		}
		if s.Widths[0] <= s.Widths[len(s.Widths)-1] || uv[2*i] < 0 || uv[2*i] > 1 || uv[2*i+1] < 0 || uv[2*i+1] > 1 {
			t.Fatalf("strand %d widths %v root uv %v", i, s.Widths, uv[2*i:2*i+2])
		}
	}
	assertDecodesBack(t, abc)
	if code, _, _ := clitest1.RunCapture(t, "gen", "mesh", "haircard", "-o", glb, "-groom", filepath.Join(dir, "hair.usd")); code != clicore.ExitUsage {
		t.Fatalf("-groom without .abc: exit %d, want usage", code)
	}

	// Children grown from guides write the guides as a second group flagged groom_guide 1.
	guides := filepath.Join(dir, "guides.yaml")
	if err := os.WriteFile(guides, []byte("guides:\n  - points: [[0, 0.112, 0.01], [0, 0.2, -0.05], [0, 0.18, -0.15]]\n  - points: [[0.05, 0.1, 0], [0.12, 0.12, -0.05]]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "gen", "mesh", "haircard", "-guides", guides, "-children", "6", "-segments", "4", "-o", glb, "-groom", abc); code != clicore.ExitOK {
		t.Fatalf("haircard -guides -groom: exit %d\n%s\n%s", code, stdout, stderr)
	}
	if data, err = os.ReadFile(abc); err != nil {
		t.Fatal(err)
	}
	if a, err = alembic.Read(data); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]struct{ curves, guide int }{"hair_guides/hair_guides_Group_0_Strands/Curves": {6, 0}, "hair_guides/hair_guides_Group_0_Guides/Curves": {2, 1}} {
		c := a.Top.Find(path)
		if c == nil {
			t.Fatalf("no %s", path)
		}
		n, _ := c.Prop(".geom").Prop("nVertices").Int32s(0)
		flag, _ := c.Prop(".geom").Prop(".arbGeomParams").Prop("groom_guide").Int32s(0)
		if len(n) != want.curves || !slices.Equal(flag, []int32{int32(want.guide)}) {
			t.Fatalf("%s: %d curves, groom_guide %v, want %d and %d", path, len(n), flag, want.curves, want.guide)
		}
	}
	assertDecodesBack(t, abc)
}

func TestExportSceneAlembic(t *testing.T) {
	dir := t.TempDir()
	clitest4.WritePlantedWalkGLB(t, filepath.Join(dir, "walk.glb"))
	scenePath := filepath.Join(dir, "walk.scene.yaml")
	if err := os.WriteFile(scenePath, []byte("version: 4\nname: Walk\nlayers:\n  - name: main\n    objects:\n      - id: walker\n        model: walk.glb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "walk.abc")
	code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", out, "-fps", "12", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("export .abc: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var res clibakemaps.ExportResult
	clitest1.DecodeOne(t, stdout, &res)
	if res.Format != "abc" || res.Alembic == nil || res.Alembic.Clip != "walk" || res.Alembic.Frames != 13 || res.Animations != 1 {
		t.Fatalf("export result %+v alembic %+v", res, res.Alembic)
	}
	_, frames := abcFrames(t, out, false)
	if len(frames) != 13 {
		t.Fatalf("%d frames, want 13", len(frames))
	}
	assertDecodesBack(t, out)

	static := filepath.Join(dir, "static.abc")
	if code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", static, "-model-clips", "drop", "-json"); code != clicore.ExitOK {
		t.Fatalf("export .abc static: exit %d\n%s\n%s", code, stdout, stderr)
	}
	a, frames := abcFrames(t, static, false)
	if len(frames) != 1 || len(a.TimeSamplings) != 1 {
		t.Fatalf("static: %d frames, %d time samplings", len(frames), len(a.TimeSamplings))
	}
	assertDecodesBack(t, static)
	for _, args := range [][]string{
		{"-quantize"},
		{"-unit", "cm"},
		{"-t", "0.5"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"export", scenePath, "-o", static}, args...)...); code != clicore.ExitUsage {
			t.Fatalf("export .abc %v: exit %d, want usage", args, code)
		}
	}
}
