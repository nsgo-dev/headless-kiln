package cli

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
)

const testBakeCADYAML = `version: 1
name: panel_plate
units: m
materials:
  hull:
    color: "#596b7a"
    metallic: 0.25
    roughness: 0.55
  brass:
    color: "#d9a640"
    metallic: 0.92
    roughness: 0.22
parts:
  - name: plate
    material: hull
    primitive: box
    size: [0.8, 0.24, 0.8]
    ops:
      - op: bevel
        edges: all
        width: 0.03
        segments: 2
      - op: inset
        faces: {kind: top, region: {minX: -0.3, maxX: 0.3, minZ: -0.3, maxZ: 0.3}}
        amount: 0.14
        depth: -0.04
      - op: subsurf
        levels: 1
  - name: bolt_fl
    material: brass
    primitive: cylinder
    radius: 0.045
    height: 0.04
    segments: 16
    move: [-0.26, 0.13, -0.26]
  - name: bolt_fr
    material: brass
    primitive: cylinder
    radius: 0.045
    height: 0.04
    segments: 16
    move: [0.26, 0.13, -0.26]
`

func TestBakemapsCADAutoDecimateAndRender(t *testing.T) {
	dir := t.TempDir()
	cadPath := filepath.Join(dir, "panel.cad.yaml")
	if err := os.WriteFile(cadPath, []byte(testBakeCADYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	out1 := filepath.Join(dir, "baked1.glb")
	out2 := filepath.Join(dir, "baked2.glb")
	mapsDir := filepath.Join(dir, "maps")
	previewPath := filepath.Join(dir, "preview.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"bakemaps", cadPath,
		"-o", out1,
		"-target-tris", "400",
		"-size", "128",
		"-maps", "all",
		"-maps-dir", mapsDir,
		"-ao-samples", "16",
		"-preview", previewPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln bakemaps failed (exit %d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc bakemapsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK {
		t.Fatalf("expected ok=true, got %+v", doc)
	}
	if doc.HighTriangles <= doc.LowTriangles {
		t.Fatalf("expected highTriangles (%d) > lowTriangles (%d)", doc.HighTriangles, doc.LowTriangles)
	}
	if doc.Size != 128 {
		t.Fatalf("expected size 128, got %d", doc.Size)
	}
	if doc.RayHitRate < 0.98 {
		t.Fatalf("expected rayHitRate >= 0.98, got %.4f (misses=%d)", doc.RayHitRate, doc.Misses)
	}
	if len(doc.Maps) != 7 || len(doc.MapFiles) != 7 {
		t.Fatalf("expected 7 maps and 7 mapFiles, got maps=%v mapFiles=%v", doc.Maps, doc.MapFiles)
	}
	for name, p := range doc.MapFiles {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open map %s (%s): %v", name, p, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode map %s: %v", name, err)
		}
		if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
			t.Fatalf("map %s unexpected bounds %v", name, img.Bounds())
		}
	}
	if _, err := os.Stat(previewPath); err != nil {
		t.Fatalf("preview png missing: %v", err)
	}

	// Determinism: run again without preview/maps-dir and verify bit-identical .glb bytes.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"bakemaps", cadPath,
		"-o", out2,
		"-target-tris", "400",
		"-size", "128",
		"-maps", "all",
		"-ao-samples", "16",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln bakemaps run 2 failed (exit %d): %s", code, stderr.String())
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("baked .glb is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}

	// Import, check, and render the baked .glb via kiln import / check / render to verify end-to-end NSGo Game compatibility.
	scenePath := filepath.Join(dir, "baked.scene.yaml")
	stdout.Reset()
	stderr.Reset()
	if code = Run([]string{"import", out1, "-o", scenePath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("kiln import on baked glb failed (exit %d): %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code = Run([]string{"check", scenePath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("kiln check on baked scene failed (exit %d): %s", code, stderr.String())
	}
	renderOut := filepath.Join(dir, "rendered.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"render", scenePath, "-o", renderOut, "-size", "160x120"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln render on baked scene failed (exit %d): %s", code, stderr.String())
	}
	if _, err := os.Stat(renderOut); err != nil {
		t.Fatalf("rendered png missing: %v", err)
	}
}

func TestBakemapsExplicitLowAndLODs(t *testing.T) {
	dir := t.TempDir()
	cadPath := filepath.Join(dir, "panel.cad.yaml")
	if err := os.WriteFile(cadPath, []byte(testBakeCADYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	highGLB := filepath.Join(dir, "high.glb")
	lowGLB := filepath.Join(dir, "low.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"cad", cadPath, "-o", highGLB}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("kiln cad failed: %s", stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"mesh", highGLB, "-target-tris", "300", "-o", lowGLB}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("kiln mesh failed: %s", stderr.String())
	}

	lodDir := filepath.Join(dir, "lods")
	stdout.Reset()
	stderr.Reset()
	code := Run([]string{
		"bakemaps", highGLB,
		"-low", lowGLB,
		"-unwrap-uv",
		"-lods", "1.0,0.5",
		"-size", "64",
		"-aa", "2",
		"-ao-samples", "8",
		"-o", lodDir,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln bakemaps -low -lods failed (exit %d): %s\n%s", code, stderr.String(), stdout.String())
	}

	var doc bakemapsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if !doc.OK || len(doc.LODs) != 2 || doc.LODManifest == "" {
		t.Fatalf("unexpected lod result: %+v", doc)
	}
	if doc.LODs[1].Triangles >= doc.LODs[0].Triangles {
		t.Fatalf("expected LOD1 (%d) < LOD0 (%d) triangles", doc.LODs[1].Triangles, doc.LODs[0].Triangles)
	}
	for _, lod := range doc.LODs {
		data, err := os.ReadFile(lod.File)
		if err != nil {
			t.Fatalf("read lod %d: %v", lod.Level, err)
		}
		g, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatalf("parse lod %d glb: %v", lod.Level, err)
		}
		if len(g.Textures) < 2 {
			t.Fatalf("expected baked textures embedded in lod %d, got %d", lod.Level, len(g.Textures))
		}
	}
}

func TestBakemapsPreservesSkin(t *testing.T) {
	dir := t.TempDir()
	sculptYAML := `version: 1
name: limb
resolution: 28
smoothness: 0.03
skinBlend: 0.06
color: '#c8a080'
bones:
  - name: upper
    head: [0, 0.8, 0]
    tail: [0, 0.4, 0]
  - name: lower
    parent: upper
    head: [0, 0.4, 0]
    tail: [0, 0.0, 0]
primitives:
  - shape: capsule
    a: [0, 0.78, 0]
    b: [0, 0.4, 0]
    radius: 0.09
    bone: upper
  - shape: capsule
    a: [0, 0.4, 0]
    b: [0, 0.02, 0]
    radius: 0.07
    bone: lower
`
	sculptPath := filepath.Join(dir, "limb.sculpt.yaml")
	if err := os.WriteFile(sculptPath, []byte(sculptYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	lowSkinned := filepath.Join(dir, "limb_low.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"sculpt", sculptPath, "-target-tris", "250", "-unwrap-uv", "-o", lowSkinned}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("kiln sculpt failed: %s", stderr.String())
	}

	bakedSkinned := filepath.Join(dir, "limb_baked.glb")
	stdout.Reset()
	stderr.Reset()
	code := Run([]string{
		"bakemaps", sculptPath,
		"-low", lowSkinned,
		"-size", "64",
		"-ao-samples", "8",
		"-o", bakedSkinned,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln bakemaps on skinned low failed (exit %d): %s\n%s", code, stderr.String(), stdout.String())
	}
	data, err := os.ReadFile(bakedSkinned)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("parse baked skinned glb: %v", err)
	}
	if len(g.Skins) == 0 {
		t.Fatal("expected glTF skin to be preserved in baked .glb")
	}
	if len(g.Textures) < 2 {
		t.Fatalf("expected baked PBR textures embedded in skinned .glb, got %d", len(g.Textures))
	}
}

func TestBakemapsUsageErrors(t *testing.T) {
	cases := [][]string{
		{"bakemaps", "-json"},
		{"bakemaps", "-size", "100", "foo.glb", "-json"},
		{"bakemaps", "-maps", "nope", "foo.glb", "-json"},
		{"bakemaps", "-aa", "3", "foo.glb", "-json"},
		{"bakemaps", "-low", "low.glb", "-target-tris", "100", "high.glb", "-json"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (2), got %d (stdout=%s stderr=%s)", args, code, stdout.String(), stderr.String())
		}
		var env result
		if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
			t.Errorf("args %v: expected valid JSON error envelope, got %v (%q)", args, err, stdout.String())
		} else if env.OK {
			t.Errorf("args %v: expected ok=false", args)
		}
	}
}
