package mediasprite

import (
	"bytes"
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestParseSplatLayerRulesMapConditions(t *testing.T) {
	base := BiomeLayerRules(SplatBiomeAlpine)
	rules, err := ParseSplatLayerRules("wet=0-1:0-1:flow>0.3:deposit<0.5,0-1:0.2-1:-0.3:talus>0.25", base[:])
	if err != nil {
		t.Fatal(err)
	}
	want0 := []SplatMapCondition{{Map: SplatMapFlow, Above: true, Threshold: 0.3}, {Map: SplatMapDeposition, Threshold: 0.5}}
	if rules[0].Name != "wet" || len(rules[0].Conditions) != 2 || rules[0].Conditions[0] != want0[0] || rules[0].Conditions[1] != want0[1] {
		t.Fatalf("rule 0: %+v", rules[0])
	}
	if rules[1].ConcavityBias != -0.3 || len(rules[1].Conditions) != 1 || rules[1].Conditions[0] != (SplatMapCondition{Map: SplatMapTalus, Above: true, Threshold: 0.25}) {
		t.Fatalf("rule 1: %+v", rules[1])
	}
	if len(rules[2].Conditions) != 0 {
		t.Fatalf("rule 2 gained conditions: %+v", rules[2])
	}
	if got := SplatRulesMaps(rules); len(got) != 3 || got[0] != SplatMapFlow || got[1] != SplatMapDeposition || got[2] != SplatMapTalus {
		t.Fatalf("SplatRulesMaps = %v", got)
	}
	for _, bad := range []string{
		"0-1:0-1:flow>0.3:0.2", // positional field after a condition
		"0-1:flow>0.3",         // only one positional field
		"0-1:0-1:mud>0.3",      // unknown map
		"0-1:0-1:flow>1",       // threshold must exclude something
		"0-1:0-1:flow<0",
		"0-1:0-1:flow>x",
	} {
		if _, err := ParseSplatLayerRules(bad, base[:]); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}

// TestGenerateSplatmapMapConditions: on a flat heightmap whose flow map is 0 on the left and 1 on the right, a flow<0.5 layer takes the left and a flow>0.5 layer the right.
func TestGenerateSplatmapMapConditions(t *testing.T) {
	const w, h = 16, 8
	height := image.NewGray16(image.Rect(0, 0, w, h))
	flow := image.NewGray16(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			height.SetGray16(x, y, color.Gray16{Y: 30000})
			if x >= w/2 {
				flow.SetGray16(x, y, color.Gray16{Y: 65535})
			}
		}
	}
	rules, err := ParseSplatLayerRules("dry=0-1:0-1:flow<0.5,wet=0-1:0-1:flow>0.5", []SplatLayerRule{{Weight: 1}, {Weight: 1}})
	if err != nil {
		t.Fatal(err)
	}
	opts := SplatGenerateOptions{Heightmap: height, Rules: rules, Maps: map[SplatMap]image.Image{SplatMapFlow: flow}}
	res, err := GenerateSplatmap(opts)
	if err != nil {
		t.Fatal(err)
	}
	for y := range h {
		for x := range w {
			p := res.Splatmap.NRGBAAt(x, y)
			if x < w/2 && p.R != 255 || x >= w/2 && p.G != 255 {
				t.Fatalf("pixel (%d,%d) = %v", x, y, p)
			}
		}
	}

	// A map no rule tests changes nothing.
	plain := SplatGenerateOptions{Heightmap: height, Noise: DefaultSplatNoise}
	a, err := GenerateSplatmap(plain)
	if err != nil {
		t.Fatal(err)
	}
	plain.Maps = opts.Maps
	b, err := GenerateSplatmap(plain)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Splatmap.Pix, b.Splatmap.Pix) {
		t.Fatal("an untested map changed the splatmap")
	}

	opts.Maps = nil
	if _, err := GenerateSplatmap(opts); err == nil || !strings.Contains(err.Error(), "no flow map") {
		t.Fatalf("missing map: %v", err)
	}
	opts.Maps = map[SplatMap]image.Image{SplatMapFlow: image.NewGray16(image.Rect(0, 0, w, h+1))}
	if _, err := GenerateSplatmap(opts); err == nil || !strings.Contains(err.Error(), "16x9") {
		t.Fatalf("mismatched map: %v", err)
	}
}
