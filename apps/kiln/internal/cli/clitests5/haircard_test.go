package clitests5

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
)

func TestHairCardCLICards(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "ponytail.glb")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"gen", "mesh", "haircard",
		"-mode", "cards",
		"-style", "ponytail",
		"-strands", "24",
		"-segments", "6",
		"-curl", "0.15",
		"-gravity", "0.9",
		"-seed", "7",
		"-color", "#2a1d15",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc climatops.HaircardResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("parse json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Generator != "mesh/haircard" || doc.Mode != scenescatter.HairCardModeCards {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.CardStats == nil {
		t.Fatal("expected cardStats in JSON output")
	}
	if doc.CardStats.Style != scenescatter.HairStylePonytail || doc.CardStats.Strands != 24 || doc.CardStats.Segments != 6 {
		t.Fatalf("unexpected cardStats: %+v", doc.CardStats)
	}
	if !doc.CardStats.HasTangents || doc.CardStats.HasVertexColors || !doc.CardStats.DoubleSided || doc.MaskAttribute != scenescatter.HairMaskAttribute {
		t.Fatalf("expected tangents, no vertex colors, double-sided, %s masks: %+v %q", scenescatter.HairMaskAttribute, doc.CardStats, doc.MaskAttribute)
	}
	if doc.Bytes <= 0 {
		t.Fatalf("expected positive GLB bytes, got %d", doc.Bytes)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output file missing: %v", err)
	}
}

func TestHairCardCLICustomHead(t *testing.T) {
	dir := t.TempDir()
	// Generate a closed cylindrical/capsule mesh via `kiln curve` to use as custom head.
	headPath := filepath.Join(dir, "head.glb")
	var out1, err1 bytes.Buffer
	code := cliassetgraph.Run([]string{
		"curve", "-points", "0,0,0;0,0.24,0", "-radius", "0.12", "-segments", "6", "-o", headPath,
	}, nil, &out1, &err1)
	if code != clicore.ExitOK {
		t.Fatalf("create test head mesh: exit=%d stderr=%s", code, err1.String())
	}

	// 1. Hair cards conformed to custom head.
	cardsOut := filepath.Join(dir, "custom_bob.glb")
	var out2, err2 bytes.Buffer
	code = cliassetgraph.Run([]string{
		"gen", "mesh", "haircard", "-mode", "cards", "-style", "bob", "-head", headPath,
		"-strands", "16", "-segments", "6", "-o", cardsOut, "-json",
	}, nil, &out2, &err2)
	if code != clicore.ExitOK {
		t.Fatalf("haircard custom head: exit=%d stderr=%s", code, err2.String())
	}
	var cardsDoc climatops.HaircardResult
	if err := json.Unmarshal(out2.Bytes(), &cardsDoc); err != nil {
		t.Fatalf("parse cards json: %v", err)
	}
	if cardsDoc.CardStats == nil || !cardsDoc.CardStats.CustomHead {
		t.Fatalf("expected customHead=true, got %+v", cardsDoc.CardStats)
	}
}

func TestHairCardCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "haircard", "-mode", "cards"}},
		{"bad ext", []string{"gen", "mesh", "haircard", "-mode", "cards", "-o", filepath.Join(dir, "out.obj")}},
		{"bad mode", []string{"gen", "mesh", "haircard", "-mode", "braids", "-o", outPath}},
		{"pos arg in cards", []string{"gen", "mesh", "haircard", "-mode", "cards", "extra.glb", "-o", outPath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Fatalf("args=%v got exit=%d, want ExitUsage (%d); stderr=%s", tc.args, code, clicore.ExitUsage, stderr.String())
			}
		})
	}
}

// TestHairCardFurShellsMovedToFur checks that the removed -mode fur-shells fails with the kiln fur command that took it over.
func TestHairCardFurShellsMovedToFur(t *testing.T) {
	code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "haircard", "-mode", "fur-shells", "in.glb", "-o", filepath.Join(t.TempDir(), "fur.glb"))
	if code != clicore.ExitUsage || !strings.Contains(stderr, "was merged into kiln fur: run kiln fur <model> -o <out.glb> -format layers -hair-mask") {
		t.Fatalf("haircard -mode fur-shells: exit %d, stderr %q", code, stderr)
	}
}

// TestHairCardCLIRenderNotTinted renders the written hair cards with -device cpu and checks that every clearly lit hair pixel keeps the brown base colour (red at least green and blue), where the old layout, masks in COLOR_0, multiplied the roots to black and tinted strands green or magenta.
func TestHairCardCLIRenderNotTinted(t *testing.T) {
	dir := t.TempDir()
	fixed := filepath.Join(dir, "hair.glb")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"gen", "mesh", "haircard", "-o", fixed}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("haircard: exit=%d stderr=%s", code, stderr.String())
	}
	sc, _, err := scenespline.BuildHairCards(scenescatter.HairCardSpec{Strands: scenescatter.DefaultHairCardStrands, Segments: scenescatter.DefaultHairCardSegments, Seed: scenescatter.DefaultHairCardSeed})
	if err != nil {
		t.Fatal(err)
	}
	oldGLB, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dir, "old.glb")
	if err := os.WriteFile(old, oldGLB, 0o644); err != nil {
		t.Fatal(err)
	}

	tinted := func(glb string) (hair, off int) {
		t.Helper()
		png := strings.TrimSuffix(glb, ".glb") + ".png"
		var o, e bytes.Buffer
		if code := cliassetgraph.Run([]string{"render", "-device", "cpu", "-size", "64x36", "-o", png, glb}, nil, &o, &e); code != clicore.ExitOK {
			t.Fatalf("render %s: exit=%d stderr=%s", glb, code, e.String())
		}
		img := clitest1.ReadPNG(t, png)
		b := img.Bounds()
		br, bg, bb, _ := img.At(b.Min.X, b.Min.Y).RGBA()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, g, bl, _ := img.At(x, y).RGBA()
				if max(clitest2.AbsDiff(r, br), clitest2.AbsDiff(g, bg), clitest2.AbsDiff(bl, bb))>>8 <= 24 {
					continue
				}
				hair++
				// The cool softbox of the studio leaves a glossy strand grey, bluer than red by a step or two.
				if max(g, bl) > r+0x0300 {
					off++
				}
			}
		}
		return hair, off
	}
	if hair, off := tinted(old); hair == 0 || off == 0 {
		t.Fatalf("old COLOR_0 layout: %d hair pixels, %d tinted; the check no longer tells the layouts apart", hair, off)
	}
	hair, off := tinted(fixed)
	if hair < 40 || off != 0 {
		t.Fatalf("%d hair pixels, %d tinted green or magenta, want at least 40 and none", hair, off)
	}
}

func TestHairCardCLIGuides(t *testing.T) {
	dir := t.TempDir()
	guidesPath := filepath.Join(dir, "guides.yaml")
	guides := `guides:
  - points: [[0, 0.112, 0.01], [0, 0.2, -0.05], [0, 0.18, -0.15]]
  - spline: polyline
    points: [[0.05, 0.1, 0], [0.12, 0.12, -0.05]]
  - points: [[-0.05, 0.1, 0], [-0.12, 0.12, -0.05]]
`
	if err := os.WriteFile(guidesPath, []byte(guides), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(extra ...string) (climatops.HaircardResult, []byte) {
		t.Helper()
		outPath := filepath.Join(dir, "guides.glb")
		var stdout, stderr bytes.Buffer
		args := append([]string{"gen", "mesh", "haircard", "-guides", guidesPath, "-o", outPath, "-json"}, extra...)
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var doc climatops.HaircardResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("parse json: %v\n%s", err, stdout.String())
		}
		glb, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatal(err)
		}
		return doc, glb
	}

	doc, glb := run()
	if !bytes.Contains(glb, []byte(`"`+scenescatter.HairMaskAttribute+`"`)) || bytes.Contains(glb, []byte(`"COLOR_0"`)) {
		t.Fatalf("guide cards GLB must carry %s and no COLOR_0", scenescatter.HairMaskAttribute)
	}
	if doc.GuideStats == nil || doc.GuideStats.Guides != 3 || doc.CardStats.Strands != 3 {
		t.Fatalf("guide cards: %+v %+v", doc.CardStats, doc.GuideStats)
	}
	if doc.CardStats.HasVertexColors || doc.MaskAttribute != scenescatter.HairMaskAttribute {
		t.Fatalf("guide cards: want no vertex colors and %s masks: %+v %q", scenescatter.HairMaskAttribute, doc.CardStats, doc.MaskAttribute)
	}
	childArgs := []string{"-children", "60", "-clump", "0.5", "-roughness", "0.01", "-kink", "0.005", "-length-random", "0.3", "-seed", "4"}
	doc, a := run(childArgs...)
	if doc.CardStats.Strands != 60 || doc.GuideStats.ChildMode != scenescatter.HairChildModeInterpolated || doc.GuideStats.Clump != 0.5 {
		t.Fatalf("children: %+v %+v", doc.CardStats, doc.GuideStats)
	}
	if _, b := run(childArgs...); !bytes.Equal(a, b) {
		t.Fatal("same -seed produced different GLB bytes")
	}

	for _, bad := range [][]string{
		{"gen", "mesh", "haircard", "-guides", guidesPath, "-style", "long", "-o", filepath.Join(dir, "x.glb")},
		{"gen", "mesh", "haircard", "-guides", guidesPath, "-clump", "0.5", "-o", filepath.Join(dir, "x.glb")},
		{"gen", "mesh", "haircard", "-guides", guidesPath, "-atlas-tiles", "4", "-o", filepath.Join(dir, "x.glb")},
		{"gen", "mesh", "haircard", "-children", "8", "-o", filepath.Join(dir, "x.glb")},
		{"gen", "mesh", "haircard", "-mode", "fur-shells", "-guides", guidesPath, "-o", filepath.Join(dir, "x.glb"), "in.glb"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(bad, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit=%d, want usage error; stderr=%s", bad, code, stderr.String())
		}
	}
}
