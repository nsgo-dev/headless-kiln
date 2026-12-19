package authormeshcolorbake

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeDamageTestCrate writes a subdivided unit cube with two materials, its lid one and its sides and floor the other, each with UVs, and returns its triangle count.
func writeDamageTestCrate(t *testing.T, path string) int {
	t.Helper()
	cube := mnoiTestSubdividedCube(t, 2)
	var body, lid render3d.Mesh
	for _, tri := range mnoiExtractTriangles(&cube) {
		dst := &body
		n := cube.Normals[tri[0]].Add(cube.Normals[tri[1]]).Add(cube.Normals[tri[2]])
		if n.Y > 2.5 {
			dst = &lid
		}
		// Each face gets its own cell of a 3x2 UV grid, so no two faces share texels.
		cell := damageTestFaceCell(n)
		for _, i := range tri {
			uv := cube.UVs[i]
			dst.Indices = append(dst.Indices, uint32(len(dst.Positions)))
			dst.Positions = append(dst.Positions, cube.Positions[i])
			dst.Normals = append(dst.Normals, cube.Normals[i])
			dst.UVs = append(dst.UVs, math3d.Vec2{X: (float32(cell%3) + 0.05 + 0.9*uv.X) / 3, Y: (float32(cell/3) + 0.05 + 0.9*uv.Y) / 2})
		}
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("crate")
	if err := root.AddChild(node); err != nil {
		t.Fatal(err)
	}
	d := &scenemodel.Drawable{Node: node, Object: "crate", Parts: []scenemodel.Part{
		{Mesh: body, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "body", BaseColor: math3d.Vec4{X: 0.5, Y: 0.3, Z: 0.1, W: 1}, Roughness: 0.7}},
		{Mesh: lid, MeshID: 2, MaterialID: 2, Material: scenemodel.Material{Name: "lid", BaseColor: math3d.Vec4{X: 0.2, Y: 0.2, Z: 0.25, W: 1}, Roughness: 0.4, Metallic: 0.8}},
	}}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"crate": node},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    2,
		Materials: 2,
	}
	data, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("encode crate: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return mnoiTriCount(body) + mnoiTriCount(lid)
}

func damageTestOptions() DamageOptions {
	return DamageOptions{
		Stages:  4,
		Dent:    -1,
		Decals:  6,
		TexSize: 128,
		Chunks:  8,
		Missing: 0.4,
		Seed:    3,
		Exports: []string{"unity", "unreal", "godot"},
	}
}

func TestDamageStagesProgress(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "crate.glb")
	inTris := writeDamageTestCrate(t, in)

	res, err := BuildDamageStates(in, damageTestOptions())
	if err != nil {
		t.Fatalf("BuildDamageStates: %v", err)
	}
	man := res.Manifest
	if len(man.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", man.Warnings)
	}
	if len(man.Stages) != 4 || len(res.Models) != 4 {
		t.Fatalf("want 4 stages and models, got %d and %d", len(man.Stages), len(res.Models))
	}
	wantNames := []string{"intact", "scuffed", "damaged", "wrecked"}
	wantHealth := []float64{1, 0.75, 0.5, 0.25}
	for i, st := range man.Stages {
		if st.Name != wantNames[i] || st.File != wantNames[i]+".glb" || res.Models[i].Name != st.File {
			t.Errorf("stage %d named %q in %q, want %q", i, st.Name, st.File, wantNames[i])
		}
		if st.Health != wantHealth[i] {
			t.Errorf("stage %d health %v, want %v", i, st.Health, wantHealth[i])
		}
	}

	intact := man.Stages[0]
	if intact.Dent != 0 || intact.Decals != 0 || len(intact.Missing) != 0 || intact.Triangles != inTris || intact.Materials != 2 {
		t.Errorf("intact stage changed the model: %+v (input %d triangles)", intact, inTris)
	}
	if man.Chunks < 2 {
		t.Fatalf("partial fracture made %d chunks", man.Chunks)
	}
	for s := 1; s < 4; s++ {
		prev, st := man.Stages[s-1], man.Stages[s]
		if !(st.Dent > prev.Dent && st.MaxDisplacement > prev.MaxDisplacement && st.MeanDisplacement > prev.MeanDisplacement) {
			t.Errorf("stage %d does not dent deeper than %d: %+v vs %+v", s, s-1, st, prev)
		}
		if st.Decals < prev.Decals || st.DecalCoverage < prev.DecalCoverage {
			t.Errorf("stage %d decals %d (%.3f%%) below stage %d's %d (%.3f%%)", s, st.Decals, st.DecalCoverage, s-1, prev.Decals, prev.DecalCoverage)
		}
		if len(st.Missing) < len(prev.Missing) || !slices.Equal(st.Missing[:len(prev.Missing)], prev.Missing) {
			t.Errorf("stage %d missing %v does not extend stage %d's %v", s, st.Missing, s-1, prev.Missing)
		}
		if len(st.Debris) != len(st.Missing)-len(prev.Missing) {
			t.Errorf("stage %d debris %d for %d newly missing", s, len(st.Debris), len(st.Missing)-len(prev.Missing))
		}
	}
	last := man.Stages[3]
	if last.Decals != 6 || last.DecalCoverage <= 0 {
		t.Errorf("last stage carries %d decals covering %.3f%%, want 6 and > 0", last.Decals, last.DecalCoverage)
	}
	if len(man.Stages[1].Missing) != 0 || len(man.Stages[2].Missing) == 0 || len(last.Missing) <= len(man.Stages[2].Missing) {
		t.Errorf("missing pieces per stage %d, %d, %d: want none on scuffed and more on wrecked than damaged", len(man.Stages[1].Missing), len(man.Stages[2].Missing), len(last.Missing))
	}

	for i, f := range res.Models {
		doc, _ := parseTestGLB(t, f.Data)
		var names []string
		for _, m := range doc.Materials {
			names = append(names, m.Name)
		}
		want := []string{"body", "lid"}
		if len(man.Stages[i].Missing) > 0 {
			want = append(want, DamageCapMaterialName)
		}
		slices.Sort(names)
		slices.Sort(want)
		if !slices.Equal(names, want) || man.Stages[i].Materials != len(want) {
			t.Errorf("stage %d materials %v (%d counted), want %v", i, names, man.Stages[i].Materials, want)
		}
		for _, m := range doc.Meshes {
			for _, p := range m.Primitives {
				if _, ok := p.Attributes["TEXCOORD_0"]; !ok {
					t.Errorf("stage %d primitive lost its UVs: %v", i, p.Attributes)
				}
				if _, ok := p.Attributes["NORMAL"]; !ok {
					t.Errorf("stage %d primitive lost its normals: %v", i, p.Attributes)
				}
			}
		}
	}

	var parsed DamageManifest
	if err := json.Unmarshal(res.ManifestJSON, &parsed); err != nil {
		t.Fatalf("damage.json: %v", err)
	}
	if parsed.Version != DamageManifestVersion || len(parsed.Stages) != 4 || len(parsed.ExportFiles) != 4 {
		t.Errorf("damage.json: version %d, %d stages, exports %v", parsed.Version, len(parsed.Stages), parsed.ExportFiles)
	}

	byName := map[string][]byte{}
	for _, f := range res.Exports {
		byName[f.Name] = f.Data
	}
	for _, engine := range DamageExportEngines {
		var sc DamageSidecar
		if err := json.Unmarshal(byName["crate.damage."+engine+".json"], &sc); err != nil {
			t.Fatalf("%s sidecar: %v", engine, err)
		}
		if sc.Engine != engine || len(sc.Stages) != 4 || sc.Stages[3].Model != "wrecked.glb" || sc.Stages[3].Health != 0.25 {
			t.Errorf("%s sidecar: %+v", engine, sc)
		}
		d, g := sc.Stages[2].Debris, man.Stages[2].Debris
		if len(d) != len(g) || len(d) == 0 {
			t.Fatalf("%s sidecar debris %d, manifest %d", engine, len(d), len(g))
		}
		var want [3]float64
		switch engine {
		case "unity":
			want = [3]float64{-g[0].CenterOfMass[0], g[0].CenterOfMass[1], g[0].CenterOfMass[2]}
		case "unreal":
			want = [3]float64{g[0].CenterOfMass[0] * 100, g[0].CenterOfMass[2] * 100, g[0].CenterOfMass[1] * 100}
		default:
			want = g[0].CenterOfMass
		}
		for k := range 3 {
			if math.Abs(d[0].CenterOfMass[k]-want[k]) > 1e-4 {
				t.Errorf("%s debris centre %v, want %v", engine, d[0].CenterOfMass, want)
				break
			}
		}
	}
	if !strings.Contains(string(byName["crate_damage_unreal.py"]), "crate.damage.unreal.json") {
		t.Errorf("Unreal script does not read its sidecar")
	}

	again, err := BuildDamageStates(in, damageTestOptions())
	if err != nil {
		t.Fatalf("second BuildDamageStates: %v", err)
	}
	if !bytes.Equal(again.ManifestJSON, res.ManifestJSON) {
		t.Errorf("damage.json differs between identical runs")
	}
	for i := range res.Models {
		if !bytes.Equal(again.Models[i].Data, res.Models[i].Data) {
			t.Errorf("stage %d model differs between identical runs", i)
		}
	}
}

func TestDamageStagesKeepHoles(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "crate.glb")
	writeDamageTestCrate(t, in)
	o := damageTestOptions()
	o.Decals, o.Exports, o.Dent = 0, nil, 0
	capped, err := BuildDamageStates(in, o)
	if err != nil {
		t.Fatal(err)
	}
	o.Holes = "keep"
	open, err := BuildDamageStates(in, o)
	if err != nil {
		t.Fatal(err)
	}
	c, k := capped.Manifest.Stages[3], open.Manifest.Stages[3]
	if k.Materials != 2 || c.Materials != 3 || k.Triangles >= c.Triangles {
		t.Errorf("kept holes: %d materials, %d triangles; capped: %d materials, %d triangles", k.Materials, k.Triangles, c.Materials, c.Triangles)
	}
	if !slices.Equal(c.Missing, k.Missing) {
		t.Errorf("hole mode changed which pieces go: %v vs %v", c.Missing, k.Missing)
	}
	if c.Dent != 0 || c.MaxDisplacement != 0 {
		t.Errorf("-dent 0 still dented: %+v", c)
	}
}

func TestDamageCutKeepsOutsideAndInterpolates(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{X: -1, Y: -1}, {X: 1, Y: -1}, {X: 1, Y: 1}, {X: -1, Y: 1}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	cells := &damageCells{seeds: []cadcore.Vec3{{X: -1}, {X: 1}}, removed: []bool{false, true}}
	out, _ := damageCutMesh(m, nil, math3d.Mat4Identity(), newDamageCutter(cells, 1e-9))
	var area float64
	for _, tri := range mnoiExtractTriangles(&out) {
		p0, p1, p2 := out.Positions[tri[0]], out.Positions[tri[1]], out.Positions[tri[2]]
		area += 0.5 * math.Abs(float64(p1.Sub(p0).Cross(p2.Sub(p0)).Z))
	}
	if math.Abs(area-2) > 1e-5 {
		t.Errorf("kept area %v, want 2 (the half at x <= 0)", area)
	}
	for i, p := range out.Positions {
		if p.X > 1e-6 {
			t.Errorf("vertex %d at x=%v lies inside the removed cell", i, p.X)
		}
		if want := (p.X + 1) / 2; math.Abs(float64(out.UVs[i].X-want)) > 1e-5 {
			t.Errorf("vertex %d at x=%v has u=%v, want %v", i, p.X, out.UVs[i].X, want)
		}
	}
}

func TestDamageOptionsNormalize(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*DamageOptions)
		want string
	}{
		{"one stage", func(o *DamageOptions) { o.Stages = 1 }, "stages"},
		{"names count", func(o *DamageOptions) { o.StageNames = []string{"a", "b"} }, "stage names"},
		{"duplicate name", func(o *DamageOptions) { o.StageNames = []string{"a", "b", "c", "A"} }, "twice"},
		{"intact threshold", func(o *DamageOptions) { o.Thresholds = []float64{0.9, 0.6, 0.3, 0} }, "must be 1"},
		{"rising threshold", func(o *DamageOptions) { o.Thresholds = []float64{1, 0.5, 0.6, 0} }, "strictly"},
		{"missing share", func(o *DamageOptions) { o.Missing = 1 }, "missing"},
		{"one chunk", func(o *DamageOptions) { o.Chunks = 1 }, "2 chunks"},
		{"missing from", func(o *DamageOptions) { o.MissingFrom = 4 }, "first stage"},
		{"holes", func(o *DamageOptions) { o.Holes = "fill" }, "holes"},
		{"style", func(o *DamageOptions) { o.DecalStyles = []string{"graffiti"} }, "graffiti"},
		{"engine", func(o *DamageOptions) { o.Exports = []string{"cryengine"} }, "cryengine"},
	} {
		o := damageTestOptions()
		tc.edit(&o)
		if err := o.Normalize(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error %v, want one mentioning %q", tc.name, err, tc.want)
		}
	}
	o := DamageOptions{Stages: 6}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	if o.MissingFrom != 4 || len(o.StageNames) != 6 || o.StageNames[5] != "wrecked" || o.Thresholds[5] != authormorph.Round6(1.0/6) {
		t.Errorf("defaults for 6 stages: %+v", o)
	}
	if !slices.Equal(DefaultDamageDecalStyles, []string{"scorch", "crack"}) {
		t.Errorf("Normalize changed the default styles: %v", DefaultDamageDecalStyles)
	}
}

func TestDamageStagesOpenModelCutsByBounds(t *testing.T) {
	var m render3d.Mesh
	const n = 8
	for z := 0; z <= n; z++ {
		for x := 0; x <= n; x++ {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x)/n - 0.5, Z: float32(z)/n - 0.5})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(x) / n, Y: float32(z) / n})
		}
	}
	for z := range n {
		for x := range n {
			i := uint32(z*(n+1) + x)
			m.Indices = append(m.Indices, i, i+n+1, i+1, i+1, i+n+1, i+n+2)
		}
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "sheet.glb")
	data, err := sceneexportglb.EncodeGLBFull(mnoiTestBuiltFromMesh(m), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(in, data, 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := BuildDamageStates(in, DamageOptions{Stages: 2, Decals: 2, TexSize: 64, Chunks: 6, Missing: 0.5, Seed: 2})
	if err != nil {
		t.Fatalf("BuildDamageStates: %v", err)
	}
	man := res.Manifest
	last := man.Stages[1]
	if len(man.Warnings) == 0 || man.Holes != "keep" {
		t.Errorf("open model: warnings %v, holes %q; want a warning and kept holes", man.Warnings, man.Holes)
	}
	if len(last.Missing) == 0 || last.Materials != 1 || last.Triangles >= man.Stages[0].Triangles {
		t.Errorf("open model's wrecked stage: %+v", last)
	}
}

// damageTestFaceCell numbers the cube face a summed corner normal n points out of.
func damageTestFaceCell(n math3d.Vec3) int {
	switch {
	case n.X > 1.5:
		return 0
	case n.X < -1.5:
		return 1
	case n.Y > 1.5:
		return 2
	case n.Y < -1.5:
		return 3
	case n.Z > 1.5:
		return 4
	}
	return 5
}

func TestDamageStagesSkipDecalsOnOverlappingUVs(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "cube.glb")
	// Every face of the test cube spans all of UV space.
	data, err := sceneexportglb.EncodeGLBFull(mnoiTestBuiltFromMesh(mnoiTestSubdividedCube(t, 1)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(in, data, 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := BuildDamageStates(in, DamageOptions{Stages: 2, Decals: 3, TexSize: 64, Missing: 0, Dent: 0, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	last := res.Manifest.Stages[1]
	if len(res.Manifest.Warnings) != 1 || !strings.Contains(res.Manifest.Warnings[0], "overlap") || last.DecalCoverage != 0 {
		t.Errorf("overlapping UVs: warnings %v, coverage %v", res.Manifest.Warnings, last.DecalCoverage)
	}
}
