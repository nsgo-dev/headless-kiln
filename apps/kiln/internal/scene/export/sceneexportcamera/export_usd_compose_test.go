package sceneexportcamera

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmtlx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportusd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/usdatest"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// usdTwoPartCube is the cube of usdCubeScene drawn as two parts, its first three faces in material paint and the rest in trim.
func usdTwoPartCube() *scenemodel.Built {
	b := usdCubeScene(scenemodel.Material{})
	d := b.Drawables[0]
	whole := d.Parts[0].Mesh
	half := func(lo, hi int) render3d.Mesh {
		m := whole
		m.Indices = append([]uint32(nil), whole.Indices[lo:hi]...)
		return m
	}
	d.Parts = []scenemodel.Part{
		{Mesh: half(0, 18), MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "paint", BaseColor: math3d.Vec4{X: 1, W: 1}}},
		{Mesh: half(18, 36), MeshID: 2, MaterialID: 2, Material: scenemodel.Material{Name: "trim", BaseColor: math3d.Vec4{Z: 1, W: 1}}},
	}
	return b
}

// usdVariantScene is b's first drawable again with the materials of the parts swap names, as a scene loaded with a variant selected pairs with b.
func usdVariantScene(b *scenemodel.Built, swap map[int]string) *scenemodel.Built {
	d := *b.Drawables[0]
	d.Parts = slices.Clone(d.Parts)
	for pi, name := range swap {
		d.Parts[pi].Material = scenemodel.Material{Name: name, BaseColor: math3d.Vec4{Y: 1, W: 1}}
		d.Parts[pi].MaterialID = uint32(10 + pi)
	}
	return &scenemodel.Built{Drawables: []*scenemodel.Drawable{&d}}
}

func parseUSDA(t *testing.T, data []byte) *usdatest.Layer {
	t.Helper()
	l, err := usdatest.Parse(data)
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, data)
	}
	return l
}

// overBinding is the material a variant binds on the prim segs below the root.
func overBinding(t *testing.T, v *usdatest.Prim, segs ...string) string {
	t.Helper()
	p := v
	for _, s := range segs {
		if p = p.Child(s); p == nil {
			t.Fatalf("variant %s writes nothing over %s", v.Name, strings.Join(segs, "/"))
		}
		if p.Specifier != "over" {
			t.Fatalf("variant %s writes %s %s, want over", v.Name, p.Specifier, p.Name)
		}
	}
	return p.Props["material:binding"]
}

func TestEncodeUSDAMaterialVariantSet(t *testing.T) {
	b := usdTwoPartCube()
	opts := sceneexportsolid.SolidOptions{USDVariants: []scenecore.USDVariant{
		{Name: "red", Built: usdVariantScene(b, map[int]string{0: "red"})},
		{Name: "navy trim", Built: usdVariantScene(b, map[int]string{1: "navy"})},
	}}
	data, _, tris, err := EncodeUSDA(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if tris != 12 {
		t.Fatalf("%d triangles, want 12", tris)
	}
	l := parseUSDA(t, data)
	root := l.Find("/Root")
	if !slices.Equal(root.VariantSets, []string{"materialVariant"}) || root.Selection["materialVariant"] != "default" {
		t.Fatalf("root variant sets %v selecting %v", root.VariantSets, root.Selection)
	}
	var names []string
	for _, v := range root.Variants["materialVariant"] {
		names = append(names, v.Name)
	}
	if !slices.Equal(names, []string{"default", "red", "navy_trim"}) {
		t.Fatalf("variants %v", names)
	}
	// Both subsets switch under some variant, so neither binds outside the variants, where it would be the stronger opinion.
	for _, sub := range []string{"paint", "trim"} {
		p := l.Find("/Root/main/cube/Mesh/" + sub)
		if p == nil || p.Type != "GeomSubset" {
			t.Fatalf("no GeomSubset %s:\n%s", sub, data)
		}
		if _, ok := p.Props["material:binding"]; ok {
			t.Fatalf("subset %s binds outside the variant set", sub)
		}
	}
	want := map[string][2]string{
		"default":   {"paint", "trim"},
		"red":       {"red", "trim"},
		"navy_trim": {"paint", "navy"},
	}
	for name, mats := range want {
		v := root.Variant("materialVariant", name)
		for i, sub := range []string{"paint", "trim"} {
			if got := overBinding(t, v, "main", "cube", "Mesh", sub); got != "</Root/Materials/"+mats[i]+">" {
				t.Errorf("variant %s binds %s to %s, want %s", name, sub, got, mats[i])
			}
		}
	}
	for _, m := range []string{"paint", "trim", "red", "navy"} {
		if p := l.Find("/Root/Materials/" + m); p == nil || p.Type != "Material" || p.Specifier != "def" {
			t.Errorf("no material %s", m)
		}
	}
}

func TestEncodeUSDAVariantBindsWholeMesh(t *testing.T) {
	b := usdCubeScene(scenemodel.Material{Name: "paint"})
	v := usdVariantScene(b, map[int]string{0: "gold"})
	data, _, _, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{USDVariants: []scenecore.USDVariant{{Name: "gold", Built: v}}})
	if err != nil {
		t.Fatal(err)
	}
	l := parseUSDA(t, data)
	if _, ok := l.Find("/Root/main/cube/Mesh").Props["material:binding"]; ok {
		t.Fatal("the switched mesh binds outside the variant set")
	}
	root := l.Find("/Root")
	if got := overBinding(t, root.Variant("materialVariant", "gold"), "main", "cube", "Mesh"); got != "</Root/Materials/gold>" {
		t.Fatalf("gold binds %s", got)
	}
	if got := overBinding(t, root.Variant("materialVariant", "default"), "main", "cube", "Mesh"); got != "</Root/Materials/paint>" {
		t.Fatalf("default binds %s", got)
	}
}

func TestEncodeUSDAVariantMustPair(t *testing.T) {
	b := usdTwoPartCube()
	v := usdVariantScene(b, map[int]string{0: "red"})
	v.Drawables[0].Parts = v.Drawables[0].Parts[:1]
	if _, _, _, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{USDVariants: []scenecore.USDVariant{{Name: "red", Built: v}}}); err == nil || !strings.Contains(err.Error(), "parts") {
		t.Fatalf("a variant scene that does not pair exported (err %v)", err)
	}
}

// usdLODCube is usdCubeScene with a two-level LOD chain, the coarser level the cube's first three faces.
func usdLODCube() *scenemodel.Built {
	b := usdCubeScene(scenemodel.Material{Name: "paint"})
	p := &b.Drawables[0].Parts[0]
	coarse := p.Mesh
	coarse.Indices = append([]uint32(nil), p.Mesh.Indices[:18]...)
	p.LODs = []scenemodel.PartLOD{{Mesh: p.Mesh, MeshID: 1}, {Mesh: coarse, MeshID: 2}}
	return b
}

func TestEncodeUSDALODVariantSet(t *testing.T) {
	b := usdLODCube()
	data, _, tris, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{USDLODs: true, USDVariants: []scenecore.USDVariant{{Name: "gold", Built: usdVariantScene(b, map[int]string{0: "gold"})}}})
	if err != nil {
		t.Fatal(err)
	}
	if tris != 12 {
		t.Fatalf("%d triangles, want the finest level's 12", tris)
	}
	l := parseUSDA(t, data)
	root := l.Find("/Root")
	if !slices.Equal(root.VariantSets, []string{"lod", "materialVariant"}) || root.Selection["lod"] != "LOD0" {
		t.Fatalf("root variant sets %v selecting %v", root.VariantSets, root.Selection)
	}
	if l.Find("/Root/main/cube/Mesh") != nil {
		t.Fatal("the LOD mesh is defined outside the lod variant set")
	}
	for k, faces := range []int{12, 6} {
		v := root.Variants["lod"][k]
		mesh := v.Child("main").Child("cube").Child("Mesh")
		if mesh == nil || mesh.Specifier != "def" || mesh.Type != "Mesh" {
			t.Fatalf("LOD%d defines no Mesh:\n%s", k, data)
		}
		if got := strings.Count(mesh.Props["faceVertexCounts"], "3"); got != faces {
			t.Errorf("LOD%d has %d faces, want %d", k, got, faces)
		}
		if _, ok := mesh.Props["material:binding"]; ok {
			t.Errorf("LOD%d binds the switched mesh", k)
		}
	}
	if got := overBinding(t, root.Variant("materialVariant", "gold"), "main", "cube", "Mesh"); got != "</Root/Materials/gold>" {
		t.Fatalf("gold binds %s on the LOD mesh", got)
	}
}

// usdDefs is the path of every prim each layer defines, by layer.
func usdDefs(ls ...*usdatest.Layer) map[string]int {
	out := map[string]int{}
	for _, l := range ls {
		var walk func(parent string, ps []*usdatest.Prim)
		walk = func(parent string, ps []*usdatest.Prim) {
			for _, p := range ps {
				path := parent + "/" + p.Name
				if p.Specifier == "def" {
					out[path]++
				}
				walk(path, p.Children)
			}
		}
		walk("", l.Prims)
	}
	return out
}

func TestEncodeUSDASublayersSplitEveryPrimOnce(t *testing.T) {
	b, clip, _ := usdRig()
	b.Drawables[0].Parts[0].Mesh.UVs = []math3d.Vec2{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}}
	b.Drawables[0].Parts[0].Material.BaseColorTexture = solidTexture("base")
	flat, flatFiles, _, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{Animation: clip, Sidecar: "rig"})
	if err != nil {
		t.Fatal(err)
	}
	want := usdDefs(parseUSDA(t, flat))
	for _, split := range [][]string{{sceneexportusd.USDLayerGeometry}, {sceneexportusd.USDLayerMaterials}, {sceneexportusd.USDLayerMaterials, sceneexportusd.USDLayerGeometry}} {
		root, files, _, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{Animation: clip, Sidecar: "rig", USDLayers: split})
		if err != nil {
			t.Fatal(err)
		}
		rl := parseUSDA(t, root)
		var wantSubs []string
		for _, part := range sceneexportusd.USDLayerParts {
			if slices.Contains(split, part) {
				wantSubs = append(wantSubs, "./rig."+part+".usda")
			}
		}
		if !slices.Equal(rl.SubLayers, wantSubs) {
			t.Fatalf("%v: subLayers %v, want %v", split, rl.SubLayers, wantSubs)
		}
		layers := []*usdatest.Layer{rl}
		for _, s := range wantSubs {
			i := slices.IndexFunc(files, func(f sceneexportmesh.MeshFile) bool { return "./"+f.Name == s })
			if i < 0 {
				t.Fatalf("%v: no file for sublayer %s", split, s)
			}
			sl := parseUSDA(t, files[i].Data)
			if sl.Prims[0].Specifier != "over" || sl.Prims[0].Name != "Root" {
				t.Fatalf("%s does not write over the root prim", s)
			}
			if !bytes.Contains(files[i].Data, []byte("timeCodesPerSecond = 30")) {
				t.Fatalf("%s does not keep the stage's time codes per second, which would rescale its samples", s)
			}
			layers = append(layers, sl)
		}
		got := usdDefs(layers...)
		for path, n := range got {
			if n != 1 {
				t.Errorf("%v: %s is defined %d times", split, path, n)
			}
		}
		if len(got) != len(want) {
			t.Errorf("%v: the layers define %d prims, the flat layer %d", split, len(got), len(want))
		}
		for path := range want {
			if got[path] == 0 {
				t.Errorf("%v: no layer defines %s", split, path)
			}
		}
		if len(files) != len(flatFiles)+len(wantSubs) {
			t.Errorf("%v: %d files beside the root, want the %d maps and %d sublayers", split, len(files), len(flatFiles), len(wantSubs))
		}
	}
	if _, _, _, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{USDLayers: []string{"placements"}}); err == nil {
		t.Fatal("a layer part EncodeUSDA does not write was accepted")
	}
}

// TestEncodeUSDACompositionOptionsWithoutEffect holds that the composition options leave a layer byte for byte as it was when the scene has nothing for them: no LOD chains and variants that switch no material.
func TestEncodeUSDACompositionOptionsWithoutEffect(t *testing.T) {
	b := usdTwoPartCube()
	plain, _, _, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{Sidecar: "cube"})
	if err != nil {
		t.Fatal(err)
	}
	same, _, _, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{Sidecar: "cube", USDLODs: true, USDVariants: []scenecore.USDVariant{{Name: "same", Built: usdVariantScene(b, nil)}}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(plain, same) {
		t.Fatalf("composition options without effect changed the layer:\n%s\n---\n%s", plain, same)
	}
	parseUSDA(t, plain)
}

func TestEncodeUSDACompositionDeterministic(t *testing.T) {
	encode := func() ([]byte, []sceneexportmesh.MeshFile) {
		b := usdLODCube()
		data, files, _, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{Sidecar: "cube", USDLODs: true, USDLayers: []string{sceneexportusd.USDLayerGeometry, sceneexportusd.USDLayerMaterials}, USDVariants: []scenecore.USDVariant{
			{Name: "gold", Built: usdVariantScene(b, map[int]string{0: "gold"})},
			{Name: "red", Built: usdVariantScene(b, map[int]string{0: "red"})},
		}})
		if err != nil {
			t.Fatal(err)
		}
		return data, files
	}
	first, files := encode()
	for range 3 {
		again, files2 := encode()
		if !bytes.Equal(first, again) || len(files) != len(files2) {
			t.Fatal("export differs between runs")
		}
		for i := range files {
			if files[i].Name != files2[i].Name || !bytes.Equal(files[i].Data, files2[i].Data) {
				t.Fatalf("%s differs between runs", files[i].Name)
			}
		}
	}
}

// TestUSDToolsComposeVariantsAndSublayers runs OpenUSD's usdcat and usdchecker, where they are installed, over a layer with both variant sets split into sublayers: the stage must open, and flattened it must bind the default variant's materials to the finest level.
func TestUSDToolsComposeVariantsAndSublayers(t *testing.T) {
	usdcat, err := exec.LookPath("usdcat")
	if err != nil {
		t.Skip("usdcat is not installed")
	}
	// Two parts of three faces each at LOD0, of one and a half at LOD1.
	b := usdLODCube()
	p := &b.Drawables[0].Parts[0]
	p.Mesh.Indices = p.Mesh.Indices[:18]
	coarse := p.Mesh
	coarse.Indices = coarse.Indices[:9]
	p.LODs = []scenemodel.PartLOD{{Mesh: p.Mesh, MeshID: 1}, {Mesh: coarse, MeshID: 2}}
	b.Drawables[0].Parts = append(b.Drawables[0].Parts, *p)
	b.Drawables[0].Parts[1].Material = scenemodel.Material{Name: "trim"}
	b.Drawables[0].Parts[1].MaterialID = 2
	opts := sceneexportsolid.SolidOptions{Sidecar: "cube", USDLODs: true, USDLayers: []string{sceneexportusd.USDLayerGeometry, sceneexportusd.USDLayerMaterials}, USDVariants: []scenecore.USDVariant{
		{Name: "gold", Built: usdVariantScene(b, map[int]string{0: "gold"})},
	}}
	for ext, encode := range map[string]func(*scenemodel.Built, sceneexportsolid.SolidOptions) ([]byte, []sceneexportmesh.MeshFile, int, error){".usda": EncodeUSDA, ".usdc": EncodeUSDC} {
		t.Run(ext, func(t *testing.T) {
			data, files, _, err := encode(b, opts)
			if err != nil {
				t.Fatal(err)
			}
			checkComposed(t, usdcat, "cube"+ext, append(files, sceneexportmesh.MeshFile{Name: "cube" + ext, Data: data}))
		})
	}
}

// checkComposed holds usdcat's flattening of the layer root, one of files, and of a layer that references it with other variants selected to the scene TestUSDToolsComposeVariantsAndSublayers writes.
func checkComposed(t *testing.T, usdcat, root string, files []sceneexportmesh.MeshFile) {
	dir := t.TempDir()
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.Name), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := exec.Command(usdcat, "--flatten", filepath.Join(dir, root)).CombinedOutput()
	if err != nil {
		t.Fatalf("usdcat --flatten: %v\n%s", err, out)
	}
	flat := parseUSDA(t, out)
	mesh := flat.Find("/Root/main/cube/Mesh")
	if mesh == nil || mesh.Props["faceVertexCounts"] == "" {
		t.Fatalf("the flattened stage has no LOD0 mesh:\n%s", out)
	}
	if got := mesh.Child("paint").Props["material:binding"]; got != "</Root/Materials/paint>" {
		t.Fatalf("the flattened stage binds paint to %s:\n%s", got, out)
	}
	if flat.Find("/Root/Materials/gold") == nil {
		t.Fatalf("the flattened stage lost the gold material:\n%s", out)
	}
	// A prim referencing the layer selects the other variants, as a set dresser would.
	pick := "#usda 1.0\n(\n    defaultPrim = \"Pick\"\n)\n\ndef \"Pick\" (\n    variants = {\n        string lod = \"LOD1\"\n        string materialVariant = \"gold\"\n    }\n    prepend references = @./" + root + "@\n)\n{\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "pick.usda"), []byte(pick), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = exec.Command(usdcat, "--flatten", filepath.Join(dir, "pick.usda")).CombinedOutput()
	if err != nil {
		t.Fatalf("usdcat --flatten pick.usda: %v\n%s", err, out)
	}
	picked := parseUSDA(t, out).Find("/Pick/main/cube/Mesh")
	if picked == nil || strings.Count(picked.Props["faceVertexCounts"], "3") != 6 {
		t.Fatalf("LOD1 is not 6 faces:\n%s", out)
	}
	if got := picked.Child("paint").Props["material:binding"]; got != "</Pick/Materials/gold>" {
		t.Fatalf("the gold variant binds paint to %s:\n%s", got, out)
	}
	if got := picked.Child("trim").Props["material:binding"]; got != "</Pick/Materials/trim>" {
		t.Fatalf("the gold variant binds trim to %s:\n%s", got, out)
	}
	if checker, err := exec.LookPath("usdchecker"); err == nil {
		if out, err := exec.Command(checker, filepath.Join(dir, root)).CombinedOutput(); err != nil {
			t.Fatalf("usdchecker: %v\n%s", err, out)
		}
	}
}

// TestUSDATestParsesExports holds the structural parser the composition tests use to the layers Kiln already wrote: a textured, skinned and animated one must parse.
func TestUSDATestParsesExports(t *testing.T) {
	b, clip, _ := usdRig()
	b.Drawables[0].Parts[0].Mesh.UVs = []math3d.Vec2{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}}
	b.Drawables[0].Parts[0].Material.BaseColorTexture = solidTexture("base")
	for _, mode := range sceneexportmtlx.USDMaterialModes {
		data, _, _, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{Animation: clip, Sidecar: "rig", USDMaterial: mode})
		if err != nil {
			t.Fatal(err)
		}
		if l := parseUSDA(t, data); l.DefaultPrim != "Root" || l.Find("/Root/Materials") == nil {
			t.Fatalf("%s: parsed no root or materials", mode)
		}
	}
	if _, err := usdatest.Parse([]byte("#usda 1.0\n\ndef Xform \"Root\"\n{\n")); err == nil {
		t.Fatal("an unclosed prim parsed")
	}
}
