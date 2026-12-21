package clitests2

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBakemapsCADAutoDecimateAndRender(t *testing.T) {
	dir := t.TempDir()
	cadPath := filepath.Join(dir, "panel.cad.yaml")
	if err := os.WriteFile(cadPath, []byte(clitest1.InternalTestBakeCADYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	out1 := filepath.Join(dir, "baked1.glb")
	out2 := filepath.Join(dir, "baked2.glb")
	mapsDir := filepath.Join(dir, "maps")
	previewPath := filepath.Join(dir, "preview.png")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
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
	if code != clicore.ExitOK {
		t.Fatalf("kiln bakemaps failed (exit %d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clibakemaps.BakemapsResult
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
	if len(doc.Maps) != 18 || len(doc.MapFiles) != 18 {
		t.Fatalf("expected 18 maps and 18 mapFiles, got maps=%v mapFiles=%v", doc.Maps, doc.MapFiles)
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
	code = cliassetgraph.Run([]string{
		"bakemaps", cadPath,
		"-o", out2,
		"-target-tris", "400",
		"-size", "128",
		"-maps", "all",
		"-ao-samples", "16",
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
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
	if code = cliassetgraph.Run([]string{"import", out1, "-o", scenePath}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln import on baked glb failed (exit %d): %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code = cliassetgraph.Run([]string{"check", scenePath}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln check on baked scene failed (exit %d): %s", code, stderr.String())
	}
	renderOut := filepath.Join(dir, "rendered.png")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"render", scenePath, "-o", renderOut, "-size", "160x120"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln render on baked scene failed (exit %d): %s", code, stderr.String())
	}
	if _, err := os.Stat(renderOut); err != nil {
		t.Fatalf("rendered png missing: %v", err)
	}
}

func TestBakemapsExplicitLowAndLODs(t *testing.T) {
	dir := t.TempDir()
	cadPath := filepath.Join(dir, "panel.cad.yaml")
	if err := os.WriteFile(cadPath, []byte(clitest1.InternalTestBakeCADYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	highGLB := filepath.Join(dir, "high.glb")
	lowGLB := filepath.Join(dir, "low.glb")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"cad", cadPath, "-o", highGLB}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln cad failed: %s", stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"mesh", highGLB, "-target-tris", "300", "-o", lowGLB}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln mesh failed: %s", stderr.String())
	}

	lodDir := filepath.Join(dir, "lods")
	stdout.Reset()
	stderr.Reset()
	code := cliassetgraph.Run([]string{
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
	if code != clicore.ExitOK {
		t.Fatalf("kiln bakemaps -low -lods failed (exit %d): %s\n%s", code, stderr.String(), stdout.String())
	}

	var doc clibakemaps.BakemapsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if !doc.OK || len(doc.LODs) != 2 || doc.ImportSidecar == "" || doc.File == "" {
		t.Fatalf("unexpected lod result: %+v", doc)
	}
	if doc.LODs[1].Triangles >= doc.LODs[0].Triangles {
		t.Fatalf("expected LOD1 (%d) < LOD0 (%d) triangles", doc.LODs[1].Triangles, doc.LODs[0].Triangles)
	}
	data, err := os.ReadFile(doc.File)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("parse lod chain glb: %v", err)
	}
	if len(g.Textures) < 2 {
		t.Fatalf("expected baked textures embedded in the lod chain, got %d", len(g.Textures))
	}
	// Both levels draw the one baked atlas: a second level adds geometry, not images.
	lod1 := false
	for _, n := range g.Nodes {
		lod1 = lod1 || strings.HasSuffix(n.Name, "_LOD1")
	}
	if !lod1 {
		t.Error("the chain has no _LOD1 node")
	}

	// -lod-layout siblings keeps the levels in the scene, without MSFT_lod.
	stdout.Reset()
	stderr.Reset()
	sibDir := filepath.Join(dir, "lods-siblings")
	if code := cliassetgraph.Run([]string{"bakemaps", highGLB, "-low", lowGLB, "-unwrap-uv", "-lods", "1.0,0.5", "-lod-layout", "siblings", "-size", "64", "-aa", "2", "-ao-samples", "8", "-o", sibDir, "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln bakemaps -lod-layout siblings failed (exit %d): %s\n%s", code, stderr.String(), stdout.String())
	}
	var sib clibakemaps.BakemapsResult
	if err := json.Unmarshal(stdout.Bytes(), &sib); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	sdata, err := os.ReadFile(sib.File)
	if err != nil {
		t.Fatal(err)
	}
	sg, err := gltf.Load(sdata, nil)
	if err != nil {
		t.Fatalf("parse lod chain glb: %v", err)
	}
	inScene := false
	reach := slices.Clone(sg.Scenes[0].Roots)
	for len(reach) > 0 {
		n := sg.Nodes[reach[0]]
		reach = append(reach[1:], n.Children...)
		inScene = inScene || strings.HasSuffix(n.Name, "_LOD1")
	}
	if slices.Contains(sg.ExtensionsUsed, "MSFT_lod") || !inScene {
		t.Errorf("-lod-layout siblings: extensionsUsed %v, _LOD1 in the scene %v; want no MSFT_lod and the level in the scene", sg.ExtensionsUsed, inScene)
	}
	for _, bad := range [][]string{
		{"bakemaps", highGLB, "-low", lowGLB, "-lod-layout", "siblings", "-o", filepath.Join(dir, "x")},
		{"bakemaps", highGLB, "-low", lowGLB, "-lods", "1.0,0.5", "-lod-layout", "stacked", "-o", filepath.Join(dir, "x")},
	} {
		if code := cliassetgraph.Run(bad, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want ExitUsage", bad, code)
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
	if code := cliassetgraph.Run([]string{"sculpt", sculptPath, "-target-tris", "250", "-unwrap-uv", "-o", lowSkinned}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln sculpt failed: %s", stderr.String())
	}

	bakedSkinned := filepath.Join(dir, "limb_baked.glb")
	stdout.Reset()
	stderr.Reset()
	code := cliassetgraph.Run([]string{
		"bakemaps", sculptPath,
		"-low", lowSkinned,
		"-size", "64",
		"-ao-samples", "8",
		"-o", bakedSkinned,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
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
		{"bakemaps", "-bevel-radius", "0.1", "-json"},
		{"bakemaps", "-bevel-radius", "-1", "foo.glb", "-json"},
		{"bakemaps", "-bevel-samples", "32", "foo.glb", "-json"},
		{"bakemaps", "-bevel-radius", "0.1", "-bevel-samples", "4", "foo.glb", "-json"},
		{"bakemaps", "-bevel-radius", "0.1", "-bevel-sharp-angle", "180", "foo.glb", "-json"},
		{"bakemaps", "-bevel-radius", "0.1", "-maps", "ao", "foo.glb", "-json"},
		{"bakemaps", "-device", "tpu", "foo.glb", "-json"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(args, nil, &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Errorf("args %v: expected ExitUsage (2), got %d (stdout=%s stderr=%s)", args, code, stdout.String(), stderr.String())
		}
		var env clicore.JSONResult
		if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
			t.Errorf("args %v: expected valid JSON error envelope, got %v (%q)", args, err, stdout.String())
		} else if env.OK {
			t.Errorf("args %v: expected ok=false", args)
		}
	}
}

// TestBakemapsDevice checks -device on the cli test binary, which links no GPU backend: auto bakes on the cpu, records why and writes the maps cpu does, and gpu fails.
func TestBakemapsDevice(t *testing.T) {
	dir := t.TempDir()
	cadPath := filepath.Join(dir, "panel.cad.yaml")
	if err := os.WriteFile(cadPath, []byte(clitest1.InternalTestBakeCADYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	bake := func(device string) (clibakemaps.BakemapsResult, map[string][]byte, int, string) {
		mapsDir := filepath.Join(dir, device)
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"bakemaps", cadPath, "-o", filepath.Join(dir, device+".glb"), "-target-tris", "400", "-size", "64", "-maps", "normal,ao,curvature,thickness,position", "-ao-samples", "8", "-maps-dir", mapsDir, "-device", device, "-json"}, nil, &stdout, &stderr)
		var doc clibakemaps.BakemapsResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("-device %s: unmarshal json: %v\n%s", device, err, stdout.String())
		}
		maps := map[string][]byte{}
		for name, p := range doc.MapFiles {
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			maps[name] = b
		}
		return doc, maps, code, stderr.String()
	}
	cpu, cpuMaps, code, stderr := bake("cpu")
	if code != clicore.ExitOK || cpu.Device != "cpu" || cpu.DeviceFallback != "" {
		t.Fatalf("-device cpu: exit %d, device %q, fallback %q: %s", code, cpu.Device, cpu.DeviceFallback, stderr)
	}
	auto, autoMaps, code, stderr := bake("auto")
	if code != clicore.ExitOK || auto.Device != "cpu" || auto.DeviceFallback == "" {
		t.Fatalf("-device auto: exit %d, device %q, fallback %q: %s", code, auto.Device, auto.DeviceFallback, stderr)
	}
	if len(cpuMaps) != 5 {
		t.Fatalf("-device cpu wrote %d maps, want 5", len(cpuMaps))
	}
	for name, b := range cpuMaps {
		if !bytes.Equal(b, autoMaps[name]) {
			t.Errorf("-device auto %s map differs from the -device cpu one", name)
		}
	}
	if gpu, _, code, _ := bake("gpu"); code != clicore.ExitFailed || gpu.OK || !strings.Contains(gpu.Error, "no hardware GPU") {
		t.Fatalf("-device gpu without a GPU: exit %d, %+v", code, gpu.JSONResult)
	}
}

// TestBakemapsTransfersSkinToAutoLowPoly checks that a skinned input baked without -low keeps its skeleton, inverse bind matrices and clips, with the decimated mesh bound to the joints at the input's rest pose.
func TestBakemapsTransfersSkinToAutoLowPoly(t *testing.T) {
	dir := t.TempDir()
	rig := clitest4.WriteAnimatedRigGLB(t, dir)
	out := filepath.Join(dir, "rig_baked.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "bakemaps", rig, "-size", "64", "-ao-samples", "4", "-o", out, "-json")
	var doc clibakemaps.BakemapsResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK {
		t.Fatalf("bakemaps: exit %d\n%s\n%s", code, stdout, stderr)
	}
	for _, d := range doc.Diagnostics {
		if d.Severity == diag.Error {
			t.Errorf("unexpected %s", d.String())
		}
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("parse baked glb: %v", err)
	}
	if len(g.Skins) != 1 || len(g.Skins[0].Joints) != 3 || len(g.Skins[0].InverseBindMatrices) != 3 {
		t.Fatalf("baked glb skins %+v, want one skin with 3 joints and their inverse bind matrices", g.Skins)
	}
	weighted := false
	for _, m := range g.Meshes {
		for _, p := range m.Primitives {
			weighted = weighted || (len(p.Joints0) == len(p.Positions) && len(p.Weights0) == len(p.Positions) && len(p.Positions) > 0)
		}
	}
	if !weighted {
		t.Fatal("baked mesh has no JOINTS_0/WEIGHTS_0")
	}
	joint := map[int]bool{}
	for _, j := range g.Skins[0].Joints {
		joint[j] = true
	}
	animatesJoint := false
	for _, a := range g.Animations {
		for _, ch := range a.Channels {
			animatesJoint = animatesJoint || joint[ch.TargetNode]
		}
	}
	if !animatesJoint {
		t.Fatalf("baked glb has %d animations and none moves a skin joint", len(g.Animations))
	}

	// The skinned low-poly mesh sits where the input sits at rest.
	highSc, _, _, err := clibakemaps.LoadBakeInput(rig)
	if err != nil {
		t.Fatal(err)
	}
	lowSc, _, _, err := clibakemaps.LoadBakeInput(out)
	if err != nil {
		t.Fatal(err)
	}
	hb, ok1 := scenemesh.RestWorldBounds(highSc.Built)
	lb, ok2 := scenemesh.RestWorldBounds(lowSc.Built)
	if !ok1 || !ok2 {
		t.Fatal("no rest bounds")
	}
	for _, d := range []float32{hb.Min.X - lb.Min.X, hb.Min.Y - lb.Min.Y, hb.Min.Z - lb.Min.Z, hb.Max.X - lb.Max.X, hb.Max.Y - lb.Max.Y, hb.Max.Z - lb.Max.Z} {
		if d > 0.02 || d < -0.02 {
			t.Fatalf("baked rest bounds %+v differ from the input's %+v", lb, hb)
		}
	}
}

// TestBakemapsWarnsLowUVCoverage checks that a -low mesh whose UV charts fill a corner of the atlas is reported.
func TestBakemapsWarnsLowUVCoverage(t *testing.T) {
	dir := t.TempDir()
	high := filepath.Join(dir, "panel.cad.yaml")
	if err := os.WriteFile(high, []byte(clitest1.InternalTestBakeCADYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	// A box whose six faces all map into the 0..0.2 corner of UV space.
	obj := `v -0.4 -0.12 -0.4
v 0.4 -0.12 -0.4
v 0.4 0.12 -0.4
v -0.4 0.12 -0.4
v -0.4 -0.12 0.4
v 0.4 -0.12 0.4
v 0.4 0.12 0.4
v -0.4 0.12 0.4
vt 0 0
vt 0.2 0
vt 0.2 0.2
vt 0 0.2
f 1/1 4/4 3/3 2/2
f 5/1 6/2 7/3 8/4
f 1/1 5/2 8/3 4/4
f 2/1 3/2 7/3 6/4
f 4/1 8/2 7/3 3/4
f 1/1 2/2 6/3 5/4
`
	low := filepath.Join(dir, "low.obj")
	if err := os.WriteFile(low, []byte(obj), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := clitest1.RunCapture(t, "bakemaps", high, "-low", low, "-size", "64", "-ao-samples", "2", "-o", filepath.Join(dir, "out.glb"), "-json")
	var doc clibakemaps.BakemapsResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK {
		t.Fatalf("bakemaps: exit %d\n%s\n%s", code, stdout, stderr)
	}
	if doc.UVCoverage >= clibakemaps.MinBakeUVCoverage {
		t.Fatalf("uvCoverage %v, want the corner charts under %v", doc.UVCoverage, clibakemaps.MinBakeUVCoverage)
	}
	found := false
	for _, d := range doc.Diagnostics {
		found = found || (d.Code == diag.CodeBakeUVCoverageLow && d.Severity == diag.Warning && strings.Contains(d.Fix, "-unwrap-uv"))
	}
	if !found {
		t.Fatalf("no %s warning in %+v", diag.CodeBakeUVCoverageLow, doc.Diagnostics)
	}
}

// TestBakemapsPreviewWithExplicitLow renders -preview from an explicit multi-material low-poly input: a CAD file, whose scene numbers materials from 1, and a mesh.
func TestBakemapsPreviewWithExplicitLow(t *testing.T) {
	dir := t.TempDir()
	cadPath := filepath.Join(dir, "panel.cad.yaml")
	if err := os.WriteFile(cadPath, []byte(clitest1.InternalTestBakeCADYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	highGLB := filepath.Join(dir, "high.glb")
	lowGLB := filepath.Join(dir, "low.glb")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"cad", cadPath, "-o", highGLB}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln cad failed: %s", stderr.String())
	}
	if code := cliassetgraph.Run([]string{"mesh", highGLB, "-target-tris", "300", "-o", lowGLB}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln mesh failed: %s", stderr.String())
	}
	for _, tc := range []struct{ name, high, low string }{
		{"glb-high-cad-low", highGLB, cadPath},
		{"cad-high-cad-low", cadPath, cadPath},
		{"glb-high-glb-low", highGLB, lowGLB},
	} {
		t.Run(tc.name, func(t *testing.T) {
			preview := filepath.Join(dir, tc.name+".png")
			stdout.Reset()
			stderr.Reset()
			code := cliassetgraph.Run([]string{
				"bakemaps", tc.high,
				"-low", tc.low,
				"-unwrap-uv",
				"-size", "64",
				"-aa", "2",
				"-ao-samples", "8",
				"-o", filepath.Join(dir, tc.name+".glb"),
				"-preview", preview,
				"-json",
			}, nil, &stdout, &stderr)
			if code != clicore.ExitOK {
				t.Fatalf("kiln bakemaps -low %s -preview failed (exit %d): %s\n%s", filepath.Base(tc.low), code, stderr.String(), stdout.String())
			}
			if _, err := os.Stat(preview); err != nil {
				t.Fatalf("preview png missing: %v", err)
			}
		})
	}
}
