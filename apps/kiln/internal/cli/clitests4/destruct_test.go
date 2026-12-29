package clitests4

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

func TestDestructCLIBundleAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	outDir := filepath.Join(dir, "crate-kit")

	box, err := cadcore.Box(2, 2, 2)
	if err != nil {
		t.Fatalf("cad.Box: %v", err)
	}
	clitest1.WriteCADPolyGLB(t, inPath, "crate", box)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"destruct", inPath,
		"-chunks", "12",
		"-material", "stone",
		"-impact", "0.8,0.2,0.5",
		"-radial-bias", "0.8",
		"-inner-color", "#b5651d",
		"-inner-roughness", "0.92",
		"-seed", "7",
		"-out-dir", outDir,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("destruct exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var res clicore.DestructResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal destruct JSON: %v\n%s", err, stdout.String())
	}
	if !res.OK || !res.Watertight {
		t.Fatalf("expected ok & watertight result: %+v", res)
	}
	if res.Command != "destruct" {
		t.Errorf("Command = %q, want destruct", res.Command)
	}
	if res.ChunkCount != 12 {
		t.Errorf("ChunkCount = %d, want 12", res.ChunkCount)
	}
	if res.MaterialPreset.Name != "stone" {
		t.Errorf("MaterialPreset.Name = %q, want stone", res.MaterialPreset.Name)
	}
	if math.Abs(res.TotalMassKg-8.0*2600.0) > 5.0 {
		t.Errorf("TotalMassKg = %v, want ~%v", res.TotalMassKg, 8.0*2600.0)
	}
	if res.RecommendedSwapImpulse <= 0 {
		t.Errorf("RecommendedSwapImpulse = %v, want > 0", res.RecommendedSwapImpulse)
	}

	// Verify all three bundle files exist on disk.
	intactPath := filepath.Join(outDir, "intact.glb")
	fracturedPath := filepath.Join(outDir, "fractured.glb")
	manifestPath := filepath.Join(outDir, "destruct.json")

	intactBytes, err := os.ReadFile(intactPath)
	if err != nil {
		t.Fatalf("ReadFile(intact.glb): %v", err)
	}
	fracturedBytes, err := os.ReadFile(fracturedPath)
	if err != nil {
		t.Fatalf("ReadFile(fractured.glb): %v", err)
	}
	manifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("ReadFile(destruct.json): %v", err)
	}

	if len(intactBytes) != res.IntactBytes || len(fracturedBytes) != res.FracturedBytes || len(manifestBytes) != res.ManifestBytes {
		t.Errorf("reported byte sizes do not match files on disk")
	}

	var diskManifest authormeshislands.DestructManifest
	if err := json.Unmarshal(manifestBytes, &diskManifest); err != nil {
		t.Fatalf("unmarshal destruct.json: %v", err)
	}
	if diskManifest.ChunkCount != 12 || len(diskManifest.Chunks) != 12 {
		t.Fatalf("diskManifest chunks = %d (len=%d), want 12", diskManifest.ChunkCount, len(diskManifest.Chunks))
	}
	if diskManifest.InnerColor != "#b5651d" {
		t.Errorf("diskManifest.InnerColor = %q, want #b5651d", diskManifest.InnerColor)
	}
	if math.Abs(diskManifest.InnerRoughness-0.92) > 1e-4 {
		t.Errorf("diskManifest.InnerRoughness = %v, want 0.92", diskManifest.InnerRoughness)
	}
	if diskManifest.ImpactPoint == nil || math.Abs(diskManifest.ImpactPoint[0]-0.8) > 1e-4 {
		t.Errorf("diskManifest.ImpactPoint = %+v, want [0.8 0.2 0.5]", diskManifest.ImpactPoint)
	}

	// Verify fractured.glb contains chunk_000..chunk_011 and both outer/inner material slots.
	glbDoc := clitest4.ParseGLBJSONChunk(t, fracturedBytes)
	nodeNames := make(map[string]bool, len(glbDoc.Nodes))
	for _, n := range glbDoc.Nodes {
		nodeNames[n.Name] = true
	}
	for _, ch := range diskManifest.Chunks {
		if !nodeNames[ch.Name] {
			t.Errorf("fractured.glb missing node %q", ch.Name)
		}
	}
	hasOuter, hasInner := false, false
	for _, m := range glbDoc.Materials {
		if m.Name == authormeshislands.DestructOuterMaterialName {
			hasOuter = true
		}
		if m.Name == authormeshislands.DestructInnerMaterialName {
			hasInner = true
		}
	}
	if !hasOuter || !hasInner {
		t.Errorf("fractured.glb materials %+v missing outer (%v) or inner (%v)", glbDoc.Materials, hasOuter, hasInner)
	}
}

func TestDestructCLIExplodePreviewAndHumanOutput(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "vase.glb")
	outDir := filepath.Join(dir, "vase-kit")

	box, err := cadcore.Box(1, 1.5, 1)
	if err != nil {
		t.Fatalf("cad.Box: %v", err)
	}
	clitest1.WriteCADPolyGLB(t, inPath, "vase", box)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"destruct", inPath,
		"-chunks", "8",
		"-material", "ceramic",
		"-explode-preview", "0.25",
		"-out-dir", outDir,
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("destruct exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "ceramic") || !strings.Contains(stdout.String(), "8 chunks") {
		t.Errorf("unexpected human output: %q", stdout.String())
	}
}

func TestDestructCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"destruct"},
		{"destruct", "a.glb", "b.glb"},
		{"destruct", "a.glb", "-chunks", "0"},
		{"destruct", "a.glb", "-material", "plasma"},
		{"destruct", "a.glb", "-radial-bias", "2"},
		{"destruct", "a.glb", "-explode-preview", "-1"},
		{"destruct", "a.glb", "-inner-roughness", "1.5"},
		{"destruct", "a.glb", "-impact", "1,2"},
		{"destruct", "a.glb", "-levels", "9"},
		{"destruct", "a.glb", "-levels", "2", "-level-pieces", "8"},
		{"destruct", "a.glb", "-level-pieces", "8,x"},
		{"destruct", "a.glb", "-level-pieces", "8,0"},
		{"destruct", "a.glb", "-anchor", "roof"},
		{"destruct", "a.glb", "-bond-strength", "-5"},
		{"destruct", "a.glb", "-levels", "2", "-damage-thresholds", "500"},
		{"destruct", "a.glb", "-engine", "cryengine"},
		{"destruct", "a.glb", "-margin", "-0.1"},
		{"destruct", "a.glb", "-density", "-1"},
		{"destruct", "a.glb", "-format", "xyz"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(args, nil, &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}

// TestDestructCLIMarginDensityFormat covers what destruct took over from kiln fracture: -margin leaves gaps between chunks, -density replaces the preset's, -format writes the kit's meshes as another format the manifest names, -repair=false takes a closed input as it is, and with those flags at their defaults the kit is byte for byte the one destruct wrote before.
func TestDestructCLIMarginDensityFormat(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "block.glb")
	box, err := cadcore.Box(2, 2, 2)
	if err != nil {
		t.Fatalf("cad.Box: %v", err)
	}
	clitest1.WriteCADPolyGLB(t, inPath, "block", box)
	run := func(name string, extra ...string) clicore.DestructResult {
		t.Helper()
		args := append([]string{"destruct", inPath, "-chunks", "6", "-seed", "3", "-out-dir", filepath.Join(dir, name), "-json"}, extra...)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s", extra, code, stderr)
		}
		var res clicore.DestructResult
		if err := json.Unmarshal([]byte(stdout), &res); err != nil {
			t.Fatalf("%v: %v\n%s", extra, err, stdout)
		}
		return res
	}
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	plain := run("plain")
	run("explicit", "-margin", "0", "-density", "0", "-format", "glb", "-repair")
	for _, f := range []string{"intact.glb", "fractured.glb", "destruct.json"} {
		if !bytes.Equal(read(filepath.Join(dir, "plain", f)), read(filepath.Join(dir, "explicit", f))) {
			t.Errorf("%s differs with -margin 0 -density 0 -format glb", f)
		}
	}
	if math.Abs(plain.TotalVolume-8) > 1e-3 || plain.MaterialPreset.DensityKgM3 != 650 {
		t.Fatalf("default kit: volume %v, density %v", plain.TotalVolume, plain.MaterialPreset.DensityKgM3)
	}

	gapped := run("gapped", "-margin", "0.05", "-density", "1000", "-repair=false")
	if gapped.TotalVolume >= plain.TotalVolume-0.05 || !gapped.Watertight {
		t.Errorf("-margin 0.05: volume %v of %v, watertight %t", gapped.TotalVolume, plain.TotalVolume, gapped.Watertight)
	}
	if gapped.MaterialPreset.DensityKgM3 != 1000 || math.Abs(gapped.TotalMassKg-gapped.TotalVolume*1000) > 1e-3*gapped.TotalMassKg {
		t.Errorf("-density 1000: preset density %v, mass %v for volume %v", gapped.MaterialPreset.DensityKgM3, gapped.TotalMassKg, gapped.TotalVolume)
	}
	for i, ch := range gapped.Manifest.Chunks {
		if want := ch.Volume * 1000; math.Abs(ch.MassKg-want) > 1e-3*want {
			t.Errorf("chunk %d: mass %v, want %v", i, ch.MassKg, want)
		}
	}

	obj := run("obj", "-format", "obj")
	if obj.Manifest.IntactFile != "intact.obj" || obj.Manifest.FracturedFile != "fractured.obj" || filepath.Base(obj.FracturedFile) != "fractured.obj" {
		t.Fatalf("-format obj names %q and %q, writes %s", obj.Manifest.IntactFile, obj.Manifest.FracturedFile, obj.FracturedFile)
	}
	fractured := string(read(obj.FracturedFile))
	if !strings.Contains(fractured, "o chunk_000") || !strings.Contains(fractured, "usemtl "+authormeshislands.DestructInnerMaterialName) {
		t.Errorf("fractured.obj lacks chunk objects or the inner material:\n%.400s", fractured)
	}
	if len(obj.Sidecars) == 0 || obj.FracturedBytes != len(fractured) {
		t.Errorf("-format obj: sidecars %v, %d bytes reported for %d", obj.Sidecars, obj.FracturedBytes, len(fractured))
	}
	if _, err := os.Stat(filepath.Join(dir, "obj", "fractured.glb")); err == nil {
		t.Error("-format obj also wrote fractured.glb")
	}
}

// TestDestructCLILevelsAndExports runs the hierarchy flags end to end: level counts in the JSON result and every engine's files written beside the kit.
func TestDestructCLILevelsAndExports(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "wall.glb")
	outDir := filepath.Join(dir, "wall-kit")
	slab, err := cadcore.Box(2, 2, 0.2)
	if err != nil {
		t.Fatal(err)
	}
	slab.Translate(cadcore.Vec3{Y: 1})
	clitest1.WriteCADPolyGLB(t, inPath, "wall", slab)

	code, stdout, stderr := clitest1.RunCapture(t, "destruct", inPath,
		"-material", "concrete",
		"-levels", "2", "-level-pieces", "6,3",
		"-anchor", "y<0.05",
		"-connectivity",
		"-bond-strength", "25000",
		"-damage-thresholds", "500,50",
		"-engine", "unreal,unity,godot,nsgo",
		"-out-dir", outDir, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("destruct exit=%d\n%s\n%s", code, stdout, stderr)
	}
	var res clicore.DestructResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatal(err)
	}
	m := res.Manifest
	if m.Levels != 2 || m.LevelChunkCounts[0] != 6 || m.LevelChunkCounts[1] != 18 || m.Anchor != "y<0.05" || m.BondStrengthFixed != 25000 {
		t.Fatalf("manifest levels %d counts %v anchor %q fixed %v", m.Levels, m.LevelChunkCounts, m.Anchor, m.BondStrengthFixed)
	}
	for _, c := range m.Chunks {
		for _, nb := range c.Neighbours {
			if nb.BondStrength != 25000 {
				t.Fatalf("%s -> %s strength %v, want 25000", c.Name, nb.ID, nb.BondStrength)
			}
		}
	}
	want := []string{"wall.fbx", "wall.unreal.json", "wall_unreal_import.py", "wall.glb", "wall.unity.json", "wall.godot.json", "wall.scene.yaml"}
	if len(res.ExportFiles) != len(want) {
		t.Fatalf("export files %v, want %v", res.ExportFiles, want)
	}
	for i, name := range want {
		if filepath.Base(res.ExportFiles[i]) != name {
			t.Errorf("export %d is %s, want %s", i, res.ExportFiles[i], name)
		}
		if st, err := os.Stat(filepath.Join(outDir, name)); err != nil || st.Size() == 0 {
			t.Errorf("%s not written: %v", name, err)
		}
	}

	// node= anchors the chunks overlapping a node of the input; the slab's only node overlaps them all.
	code, stdout, stderr = clitest1.RunCapture(t, "destruct", inPath, "-anchor", "node=wall", "-chunks", "4", "-out-dir", filepath.Join(dir, "node-kit"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("destruct -anchor node=wall exit=%d\n%s\n%s", code, stdout, stderr)
	}
	res = clicore.DestructResult{}
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatal(err)
	}
	for _, c := range res.Manifest.Chunks {
		if c.Anchored == nil || !*c.Anchored {
			t.Errorf("%s not anchored by node=wall", c.Name)
		}
	}
	if code, _, _ := clitest1.RunCapture(t, "destruct", inPath, "-anchor", "node=missing", "-out-dir", filepath.Join(dir, "missing-kit")); code == clicore.ExitOK {
		t.Error("an anchor node the input lacks was accepted")
	}
}

// TestDestructPropsOfSeveralParts fractures the props kiln gen mesh builds of planks, hoops and fittings that touch or overlap, which welded together are no closed surface.
func TestDestructPropsOfSeveralParts(t *testing.T) {
	dir := t.TempDir()
	for name, gen := range map[string][]string{
		"crate":       {"crate"},
		"crate-scifi": {"crate", "-style", "scifi"},
		"barrel":      {"barrel"},
		"chest":       {"chest"},
	} {
		t.Run(name, func(t *testing.T) {
			run := func(res any, args ...string) {
				t.Helper()
				var stdout, stderr bytes.Buffer
				if code := cliassetgraph.Run(append(args, "-json"), nil, &stdout, &stderr); code != clicore.ExitOK {
					t.Fatalf("%v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
				}
				if err := json.Unmarshal(stdout.Bytes(), res); err != nil {
					t.Fatal(err)
				}
			}
			in := filepath.Join(dir, name+".glb")
			var made clicore.JSONResult
			run(&made, append(append([]string{"gen", "mesh"}, gen...), "-o", in)...)
			var res clicore.DestructResult
			run(&res, "destruct", in, "-levels", "2", "-level-pieces", "6,3", "-out-dir", filepath.Join(dir, name))
			counts := res.Manifest.LevelChunkCounts
			if !res.Watertight || len(counts) != 2 || counts[0] < 6 || counts[1] <= counts[0] {
				t.Errorf("watertight %v, chunks per level %v", res.Watertight, counts)
			}
			materials := func(path string) []string {
				t.Helper()
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var names []string
				for _, m := range clitest4.ParseGLBJSONChunk(t, data).Materials {
					names = append(names, m.Name)
				}
				slices.Sort(names)
				return names
			}
			own := materials(in)
			if got := materials(res.IntactFile); !slices.Equal(got, own) {
				t.Errorf("intact.glb has the materials %v, want the prop's %v", got, own)
			}
			own = append(own, authormeshislands.DestructInnerMaterialName)
			slices.Sort(own)
			if got := materials(res.FracturedFile); !slices.Equal(got, own) {
				t.Errorf("fractured.glb has the materials %v, want %v", got, own)
			}
			sums := [3]float64{}
			for _, c := range res.Manifest.Chunks {
				sums[c.Level] += c.Volume
			}
			for level, sum := range sums[1:] {
				if math.Abs(sum-res.TotalVolume) > 1e-3*res.TotalVolume {
					t.Errorf("level %d chunks hold %v m^3 of the prop's %v", level+1, sum, res.TotalVolume)
				}
			}
			// Whether the many parts of the barrel and the chest can be fractured as one solid depends on the rounding of each architecture.
			for _, d := range res.Diagnostics {
				if d.Code != diag.CodeDestructPartsOverlap || strings.HasPrefix(name, "crate") {
					t.Errorf("diagnostics %+v", res.Diagnostics)
				}
			}
		})
	}
}
