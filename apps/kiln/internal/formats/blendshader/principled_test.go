package blendshader

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// principledGolden is the part of package blend's testdata/golden.json, which Blender's Python API writes, that records each material's Principled BSDF.
type principledGolden struct {
	Materials []struct {
		Name       string
		Principled *struct {
			BaseColor        []float64
			Metallic         float64
			Roughness        float64
			Alpha            float64
			Emission         []float64
			EmissionStrength float64
			BaseColorImage   *struct {
				Name   string
				Packed bool
			}
		}
	}
}

// TestPrincipledFactors compiles the plain Principled BSDF materials of package blend's fixtures, saved by Blender 2.93, 4.2 and 5.2, and checks the factors and base colour image they convert to against what Blender reports.
func TestPrincipledFactors(t *testing.T) {
	dir := filepath.Join("..", "blend", "testdata")
	data, err := os.ReadFile(filepath.Join(dir, "golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	var golden map[string]principledGolden
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	checked := 0
	for fixture, g := range golden {
		if len(g.Materials) == 0 {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, fixture+".blend"))
		if err != nil {
			t.Fatal(err)
		}
		sc, err := blend.Read(raw)
		if err != nil {
			t.Fatalf("%s: %v", fixture, err)
		}
		mats := map[string]*blend.Material{}
		for _, o := range sc.Objects {
			for _, m := range o.Materials {
				if m != nil {
					mats[m.Name] = m
				}
			}
		}
		for _, w := range g.Materials {
			p := w.Principled
			if p == nil {
				continue
			}
			m := mats[w.Name]
			if m == nil {
				t.Errorf("%s: material %s not found", fixture, w.Name)
				continue
			}
			checked++
			name := fixture + " " + w.Name
			r := Compile(m, Options{Image: decodePacked, Warn: func(kind, detail string) { t.Errorf("%s: %s: %s", name, kind, detail) }}).Bake(nil)
			near := func(what string, got float32, want float64) {
				if math.Abs(float64(got)-want) > 1e-5 {
					t.Errorf("%s: %s %v, want %v", name, what, got, want)
				}
			}
			near("metallic", r.Metallic, p.Metallic)
			near("roughness", r.Roughness, p.Roughness)
			near("alpha", r.BaseColor[3], p.Alpha)
			for i := range 3 {
				near("emission", r.Emission[i], p.Emission[i]*p.EmissionStrength)
			}
			if img := p.BaseColorImage; img != nil {
				if r.BaseColorMap == nil || r.BaseColorMap.Source == nil {
					t.Errorf("%s: base colour image %s not passed through", name, img.Name)
				} else if s := r.BaseColorMap.Source; s.Name != img.Name || (s.Packed != nil) != img.Packed {
					t.Errorf("%s: base colour image %s (packed %v), want %s (packed %v)", name, s.Name, s.Packed != nil, img.Name, img.Packed)
				}
				continue
			}
			for i := range 3 {
				near("base colour", r.BaseColor[i], p.BaseColor[i])
			}
		}
	}
	if checked == 0 {
		t.Fatal("no Principled BSDF material checked")
	}
}
