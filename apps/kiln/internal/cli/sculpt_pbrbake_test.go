package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

const pbrSculptYAML = `version: 1
name: totem
resolution: 36
triangles: 600
smoothness: 0.01
colorBlend: 0.06
color: '#c8a888'
roughness: 0.8
metallic: 0.0
materials:
  - name: bronze
    color: '#b88a44'
    roughness: 0.25
    metallic: 0.9
primitives:
  - shape: sphere
    pos: [-0.14, 0.25, 0]
    radius: 0.16
    detail:
      - type: stripes
        layer: normal
        amplitude: 0.01
        scale: 0.07
        dir: [0, 1, 0]
  - shape: sphere
    pos: [0.14, 0.25, 0]
    radius: 0.16
    material: bronze
`

const skinnedPBRSculptYAML = `version: 1
name: puppet
resolution: 32
triangles: 500
smoothness: 0.01
colorBlend: 0.06
color: '#c8a888'
roughness: 0.8
metallic: 0.0
aoDarken: 0.4
curvatureRoughness: 0.25
materials:
  - name: armor
    color: '#8899aa'
    roughness: 0.2
    metallic: 0.9
bones:
  - name: root
    head: [0, 0.1, 0]
    tail: [0, 0.35, 0]
  - name: head
    parent: root
    head: [0, 0.35, 0]
    tail: [0, 0.55, 0]
primitives:
  - shape: sphere
    pos: [0, 0.22, 0]
    radius: 0.16
    bone: root
  - shape: sphere
    pos: [0, 0.44, 0]
    radius: 0.13
    material: armor
    bone: head
    detail:
      - type: stripes
        layer: normal
        amplitude: 0.008
        scale: 0.05
        dir: [0, 1, 0]
`

// TestSculptAOAndORMGLB verifies baking BaseColor, Normal, AO, and ORM maps onto
// one shared UV atlas, embedding a single shared ORM PNG for OcclusionTexture and
// MetallicRoughnessTexture on one merged material, deterministic .glb bytes, and complete -json reporting.
func TestSculptAOAndORMGLB(t *testing.T) {
	dir := t.TempDir()
	glb1 := filepath.Join(dir, "totem1.glb")
	glb2 := filepath.Join(dir, "totem2.glb")

	sr1, _ := sculptIn(t, dir, "totem", pbrSculptYAML, glb1,
		"-color-texture", "128", "-normal-map", "128", "-ao-map", "128", "-orm-map", "128")
	sr2, _ := sculptIn(t, dir, "totem", pbrSculptYAML, glb2,
		"-color-texture", "128", "-normal-map", "128", "-ao-map", "128", "-orm-map", "128")

	if sr1.ColorTexture == nil || sr1.ColorTexture.Size != 128 {
		t.Fatalf("colorTexture = %+v, want size 128", sr1.ColorTexture)
	}
	if sr1.NormalMap == nil || sr1.NormalMap.Size != 128 {
		t.Fatalf("normalMap = %+v, want size 128", sr1.NormalMap)
	}
	if sr1.AOMap == nil || sr1.AOMap.Size != 128 || !sr1.AOMap.PackedInORM || sr1.AOMap.MinAO >= 0.75 || sr1.AOMap.MeanAO <= sr1.AOMap.MinAO {
		t.Fatalf("aoMap = %+v, want packed 128-texel AO with darker crevices", sr1.AOMap)
	}
	if sr1.ORMMap == nil || sr1.ORMMap.Size != 128 || !sr1.ORMMap.HasAO || sr1.ORMMap.Coverage <= 0.1 {
		t.Fatalf("ormMap = %+v, want 128-texel ORM with HasAO", sr1.ORMMap)
	}
	if *sr1.AOMap != *sr2.AOMap || *sr1.ORMMap != *sr2.ORMMap {
		t.Fatalf("non-deterministic JSON reports: run1=%+v/%+v run2=%+v/%+v", sr1.AOMap, sr1.ORMMap, sr2.AOMap, sr2.ORMMap)
	}
	b1, err := os.ReadFile(glb1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(glb2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatal("baked .glb is not deterministic across runs")
	}

	gdoc, err := gltf.LoadFS(os.DirFS(dir), "totem1.glb")
	if err != nil {
		t.Fatal(err)
	}
	// Every map bakes into the one atlas, so the sculpt's two materials draw alike and merge into one, named after the sculpt.
	if len(gdoc.Materials) != 1 || gdoc.Materials[0].Name != "totem" || len(gdoc.Meshes) != 1 || len(gdoc.Meshes[0].Primitives) != 1 {
		t.Fatalf("got %d materials (%v) and %d meshes, want one material named totem on one primitive", len(gdoc.Materials), gdoc.Materials, len(gdoc.Meshes))
	}
	for _, m := range gdoc.Materials {
		if m.BaseColorTexture == nil || m.NormalTexture == nil || m.OcclusionTexture == nil || m.MetallicRoughnessTexture == nil {
			t.Fatalf("material %q missing baked textures: base=%v norm=%v occ=%v mr=%v",
				m.Name, m.BaseColorTexture != nil, m.NormalTexture != nil, m.OcclusionTexture != nil, m.MetallicRoughnessTexture != nil)
		}
		if m.OcclusionTexture.TextureIndex != m.MetallicRoughnessTexture.TextureIndex {
			t.Fatalf("material %q occlusion (%d) and metallicRoughness (%d) should share one packed ORM texture",
				m.Name, m.OcclusionTexture.TextureIndex, m.MetallicRoughnessTexture.TextureIndex)
		}
		if m.RoughnessFactor != 1 || m.MetallicFactor != 1 {
			t.Fatalf("material %q roughness/metallic factors = %v/%v, want 1/1", m.Name, m.RoughnessFactor, m.MetallicFactor)
		}
		for name, idx := range map[string]int{
			"baseColor": m.BaseColorTexture.TextureIndex,
			"normal":    m.NormalTexture.TextureIndex,
			"orm":       m.MetallicRoughnessTexture.TextureIndex,
		} {
			img, err := gdoc.DecodeImage(gdoc.Textures[idx].ImageIndex())
			if err != nil {
				t.Fatalf("decode %s: %v", name, err)
			}
			if b := img.Bounds(); b.Dx() != 128 || b.Dy() != 128 {
				t.Fatalf("%s bounds = %v, want 128x128", name, b)
			}
		}
	}
}

// TestSculptAOOnlyAndORMWithoutAO checks standalone -ao-map and -orm-map with -ao-map off.
func TestSculptAOOnlyAndORMWithoutAO(t *testing.T) {
	dir := t.TempDir()
	srAO, _ := sculptIn(t, dir, "ao_only", pbrSculptYAML, filepath.Join(dir, "ao_only.glb"),
		"-normal-map", "off", "-ao-map", "128", "-ao-strength", "0.7", "-ao-radius", "0.1")
	if srAO.AOMap == nil || srAO.AOMap.PackedInORM || srAO.ORMMap != nil {
		t.Fatalf("ao-only result: AO=%+v ORM=%+v", srAO.AOMap, srAO.ORMMap)
	}
	gAO, err := gltf.LoadFS(os.DirFS(dir), "ao_only.glb")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range gAO.Materials {
		if m.OcclusionTexture == nil || m.MetallicRoughnessTexture != nil {
			t.Fatalf("ao-only material %q: occ=%v mr=%v, want occ only", m.Name, m.OcclusionTexture != nil, m.MetallicRoughnessTexture != nil)
		}
	}

	srORM, _ := sculptIn(t, dir, "orm_no_ao", pbrSculptYAML, filepath.Join(dir, "orm_no_ao.glb"),
		"-normal-map", "off", "-orm-map", "128", "-ao-map", "off")
	if srORM.AOMap != nil || srORM.ORMMap == nil || srORM.ORMMap.HasAO {
		t.Fatalf("orm-no-ao result: AO=%+v ORM=%+v", srORM.AOMap, srORM.ORMMap)
	}
	gORM, err := gltf.LoadFS(os.DirFS(dir), "orm_no_ao.glb")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range gORM.Materials {
		if m.OcclusionTexture != nil || m.MetallicRoughnessTexture == nil {
			t.Fatalf("orm-no-ao material %q: occ=%v mr=%v, want mr only", m.Name, m.OcclusionTexture != nil, m.MetallicRoughnessTexture != nil)
		}
	}
}

// TestSculptPBRReloadRenderAndSkinned verifies that a skinned multi-material sculpt
// baked with AO, ORM, normal, and baseColor maps reloads into kiln render cleanly
// and shades differently when AO/ORM maps are stripped.
func TestSculptPBRReloadRenderAndSkinned(t *testing.T) {
	dir := t.TempDir()
	glb := filepath.Join(dir, "puppet.glb")
	// Auto mode should trigger BaseColor (skinned + aoDarken), Normal (layer: normal), AO (aoDarken), and ORM (curvatureRoughness), all at 128 when one explicit size is passed.
	sr, _ := sculptIn(t, dir, "puppet", skinnedPBRSculptYAML, glb, "-ao-map", "128")
	if sr.ColorTexture == nil || sr.NormalMap == nil || sr.AOMap == nil || sr.ORMMap == nil {
		t.Fatalf("expected all 4 maps baked in auto mode with -ao-map 128: color=%v norm=%v ao=%v orm=%v",
			sr.ColorTexture != nil, sr.NormalMap != nil, sr.AOMap != nil, sr.ORMMap != nil)
	}
	if sr.ColorTexture.Size != 128 || sr.NormalMap.Size != 128 || sr.AOMap.Size != 128 || sr.ORMMap.Size != 128 {
		t.Fatalf("expected shared size 128, got color=%d norm=%d ao=%d orm=%d",
			sr.ColorTexture.Size, sr.NormalMap.Size, sr.AOMap.Size, sr.ORMMap.Size)
	}

	const w, h = 96, 64
	full := litFrame(t, dir, "puppet.glb", "", w, h, nil)
	stripped := litFrame(t, dir, "puppet.glb", "", w, h, func(sc *sceneclothedit1.Scene) {
		for _, d := range sc.Built.Drawables {
			for i := range d.Parts {
				if d.Parts[i].Material.OcclusionTexture == nil || d.Parts[i].Material.MetallicRoughnessTexture == nil {
					t.Fatalf("reloaded skinned part %d missing AO or ORM texture", i)
				}
				d.Parts[i].Material.OcclusionTexture = nil
				d.Parts[i].Material.MetallicRoughnessTexture = nil
				d.Parts[i].Material.Roughness = 0.5
				d.Parts[i].Material.Metallic = 0.0
			}
		}
	})
	diff := meanDiff(full, stripped)
	t.Logf("skinned PBR render mean channel diff with vs without AO+ORM: %.3f", diff)
	if diff < 0.2 {
		t.Fatalf("reloaded AO+ORM maps had negligible visual effect (mean diff %.4f)", diff)
	}
}

// TestSculptWithoutNewFlagsByteIdentical ensures existing sculpt runs without
// -ao-map/-orm-map (and without AO/ORM YAML fields) produce byte-identical output
// to passing -ao-map off -orm-map off and embed no AO/ORM textures.
func TestSculptWithoutNewFlagsByteIdentical(t *testing.T) {
	dir := t.TempDir()
	defGLB := filepath.Join(dir, "def.glb")
	offGLB := filepath.Join(dir, "off.glb")

	srDef, _ := sculptIn(t, dir, "def", pbrSculptYAML, defGLB, "-normal-map", "off")
	srOff, _ := sculptIn(t, dir, "off", pbrSculptYAML, offGLB, "-normal-map", "off", "-ao-map", "off", "-orm-map", "off")
	if srDef.AOMap != nil || srDef.ORMMap != nil || srOff.AOMap != nil || srOff.ORMMap != nil {
		t.Fatalf("unexpected AO/ORM baked without flags: def=%+v/%+v off=%+v/%+v", srDef.AOMap, srDef.ORMMap, srOff.AOMap, srOff.ORMMap)
	}
	bDef, err := os.ReadFile(defGLB)
	if err != nil {
		t.Fatal(err)
	}
	bOff, err := os.ReadFile(offGLB)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bDef, bOff) {
		t.Fatal("default sculpt run differs from -ao-map off -orm-map off")
	}
}

// TestSculptPBRUsageAndFormatDrops checks CLI usage validation and export-attribute-dropped warnings for .obj/.stl.
func TestSculptPBRUsageAndFormatDrops(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "totem.sculpt.yaml")
	writeFile(t, in, pbrSculptYAML)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-ao-map", "100"}, "-ao-map must be auto, off or a power of two"},
		{[]string{"-orm-map", "100"}, "-orm-map must be auto, off or a power of two"},
		{[]string{"-ao-map", "128", "-orm-map", "256"}, "must be the same size"},
		{[]string{"-orm-map", "128", "-normal-map", "256"}, "must be the same size"},
		{[]string{"-ao-map", "128", "-o", filepath.Join(dir, "totem.obj")}, "-ao-map 128 needs a .glb or USD output"},
		{[]string{"-orm-map", "128", "-o", filepath.Join(dir, "totem.stl")}, "-orm-map 128 needs a .glb or USD output"},
		{[]string{"-orm-map", "128", "-o", filepath.Join(dir, "totem.fbx")}, "an .fbx keeps no occlusion or metallic-roughness map"},
		{[]string{"-ao-radius", "-0.1"}, "-ao-radius must be non-negative"},
		{[]string{"-ao-strength", "1.5"}, "-ao-strength must be between 0 and 1"},
	} {
		args := append([]string{"sculpt", in, "-o", filepath.Join(dir, "totem.glb")}, c.args...)
		code, _, stderr := runCapture(t, args...)
		if code != ExitUsage || !strings.Contains(stderr, c.want) {
			t.Errorf("%v: exit %d, stderr %q, want usage error mentioning %q", c.args, code, stderr, c.want)
		}
	}

	// Exporting a sculpt with aoDarken/curvatureRoughness to .obj and .stl should report export-attribute-dropped.
	for _, ext := range []string{".obj", ".stl"} {
		sr, _ := sculptIn(t, dir, "drop"+ext, skinnedPBRSculptYAML, filepath.Join(dir, "drop"+ext))
		found := false
		for _, d := range sr.Diagnostics {
			if d.Code == diag.CodeExportAttributeDropped && strings.Contains(d.Message, "ambient occlusion") && strings.Contains(d.Message, "metallic-roughness") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%s export: expected export-attribute-dropped warning mentioning AO and ORM settings, got %+v", ext, sr.Diagnostics)
		}
	}
}
