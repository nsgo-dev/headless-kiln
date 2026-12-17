package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

func TestHairCardCLICards(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "ponytail.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"haircard",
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
	if code != ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc haircardResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("parse json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "haircard" || doc.Mode != scene.HairCardModeCards {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.CardStats == nil {
		t.Fatal("expected cardStats in JSON output")
	}
	if doc.CardStats.Style != scene.HairStylePonytail || doc.CardStats.Strands != 24 || doc.CardStats.Segments != 6 {
		t.Fatalf("unexpected cardStats: %+v", doc.CardStats)
	}
	if !doc.CardStats.HasTangents || doc.CardStats.HasVertexColors || !doc.CardStats.DoubleSided || doc.MaskAttribute != scene.HairMaskAttribute {
		t.Fatalf("expected tangents, no vertex colors, double-sided, %s masks: %+v %q", scene.HairMaskAttribute, doc.CardStats, doc.MaskAttribute)
	}
	if doc.Bytes <= 0 {
		t.Fatalf("expected positive GLB bytes, got %d", doc.Bytes)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output file missing: %v", err)
	}
}

func TestHairCardCLICustomHeadAndFurShells(t *testing.T) {
	dir := t.TempDir()
	// Generate a closed cylindrical/capsule mesh via `kiln curve` to use as custom head & fur-shell input.
	headPath := filepath.Join(dir, "head.glb")
	var out1, err1 bytes.Buffer
	code := Run([]string{
		"curve", "-points", "0,0,0;0,0.24,0", "-radius", "0.12", "-segments", "6", "-o", headPath,
	}, nil, &out1, &err1)
	if code != ExitOK {
		t.Fatalf("create test head mesh: exit=%d stderr=%s", code, err1.String())
	}

	// 1. Hair cards conformed to custom head.
	cardsOut := filepath.Join(dir, "custom_bob.glb")
	var out2, err2 bytes.Buffer
	code = Run([]string{
		"haircard", "-mode", "cards", "-style", "bob", "-head", headPath,
		"-strands", "16", "-segments", "6", "-o", cardsOut, "-json",
	}, nil, &out2, &err2)
	if code != ExitOK {
		t.Fatalf("haircard custom head: exit=%d stderr=%s", code, err2.String())
	}
	var cardsDoc haircardResult
	if err := json.Unmarshal(out2.Bytes(), &cardsDoc); err != nil {
		t.Fatalf("parse cards json: %v", err)
	}
	if cardsDoc.CardStats == nil || !cardsDoc.CardStats.CustomHead {
		t.Fatalf("expected customHead=true, got %+v", cardsDoc.CardStats)
	}

	// 2. Fur-shell layers over the same sphere.
	furOut := filepath.Join(dir, "sphere_fur.glb")
	var out3, err3 bytes.Buffer
	code = Run([]string{
		"haircard", "-mode", "fur-shells", headPath,
		"-layers", "6", "-length", "0.04", "-gravity-droop", "0.01",
		"-o", furOut, "-json",
	}, nil, &out3, &err3)
	if code != ExitOK {
		t.Fatalf("haircard fur-shells: exit=%d stderr=%s", code, err3.String())
	}
	var furDoc haircardResult
	if err := json.Unmarshal(out3.Bytes(), &furDoc); err != nil {
		t.Fatalf("parse fur json: %v", err)
	}
	if !furDoc.OK || furDoc.Mode != scene.HairCardModeFurShells || furDoc.FurShellStat == nil {
		t.Fatalf("unexpected fur doc: %+v", furDoc)
	}
	if furDoc.FurShellStat.Layers != 6 || furDoc.FurShellStat.Vertices != furDoc.FurShellStat.SourceVertices*6 {
		t.Fatalf("unexpected furShellStats: %+v", furDoc.FurShellStat)
	}
	if !furDoc.FurShellStat.HasTangents || furDoc.FurShellStat.HasVertexColors || !furDoc.FurShellStat.DoubleSided || furDoc.MaskAttribute != scene.HairMaskAttribute {
		t.Fatalf("expected tangents, no vertex colors, double-sided, %s masks: %+v %q", scene.HairMaskAttribute, furDoc.FurShellStat, furDoc.MaskAttribute)
	}
}

func TestHairCardCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"haircard", "-mode", "cards"}},
		{"bad ext", []string{"haircard", "-mode", "cards", "-o", filepath.Join(dir, "out.obj")}},
		{"bad mode", []string{"haircard", "-mode", "braids", "-o", outPath}},
		{"pos arg in cards", []string{"haircard", "-mode", "cards", "extra.glb", "-o", outPath}},
		{"layers in cards", []string{"haircard", "-mode", "cards", "-layers", "4", "-o", outPath}},
		{"missing input in fur-shells", []string{"haircard", "-mode", "fur-shells", "-o", outPath}},
		{"style in fur-shells", []string{"haircard", "-mode", "fur-shells", "in.glb", "-style", "bob", "-o", outPath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("args=%v got exit=%d, want ExitUsage (%d); stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}

// TestHairCardCLIRenderNotTinted renders the written hair cards with -device cpu and checks that every clearly lit hair pixel keeps the brown base colour (red at least green and blue), where the old layout, masks in COLOR_0, multiplied the roots to black and tinted strands green or magenta.
func TestHairCardCLIRenderNotTinted(t *testing.T) {
	dir := t.TempDir()
	fixed := filepath.Join(dir, "hair.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"haircard", "-o", fixed}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("haircard: exit=%d stderr=%s", code, stderr.String())
	}
	sc, _, err := scene.BuildHairCards(scene.HairCardSpec{Strands: scene.DefaultHairCardStrands, Segments: scene.DefaultHairCardSegments, Seed: scene.DefaultHairCardSeed})
	if err != nil {
		t.Fatal(err)
	}
	oldGLB, _, err := scene.ExportGLB(sc.Built, nil)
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
		if code := Run([]string{"render", "-device", "cpu", "-size", "64x36", "-o", png, glb}, nil, &o, &e); code != ExitOK {
			t.Fatalf("render %s: exit=%d stderr=%s", glb, code, e.String())
		}
		img := readPNG(t, png)
		b := img.Bounds()
		br, bg, bb, _ := img.At(b.Min.X, b.Min.Y).RGBA()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, g, bl, _ := img.At(x, y).RGBA()
				if max(absDiff(r, br), absDiff(g, bg), absDiff(bl, bb))>>8 <= 24 {
					continue
				}
				hair++
				if g > r || bl > r {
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

func absDiff(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}
