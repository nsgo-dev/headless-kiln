package blendshader

import (
	"math"
	"strings"
	"testing"
)

// TestRemainingNodes checks what the shaders of testdata/world_b52.blend reduce to, as Cycles sets their closures up, and what each reports.
func TestRemainingNodes(t *testing.T) {
	_, sc, _ := loadWorldFixture(t)
	type want struct {
		check func(r *Result) []float32
		vals  []float32
		warns []string
	}
	att := func(ext ...float64) []float32 {
		top := max(ext[0], ext[1], ext[2])
		return []float32{float32(math.Exp(-ext[0] / top)), float32(math.Exp(-ext[1] / top)), float32(math.Exp(-ext[2] / top)), float32(1 / top)}
	}
	vol := func(r *Result) []float32 {
		if r.Volume == nil {
			return nil
		}
		v := r.Volume
		return []float32{v.AttenuationColor[0], v.AttenuationColor[1], v.AttenuationColor[2], v.AttenuationDistance, r.Transmission, r.IOR}
	}
	cases := map[string]want{
		// Half a diffuse BSDF and half a sheen: the sheen layers half its colour over half the diffuse colour.
		"sheen_cloth": {func(r *Result) []float32 {
			return []float32{r.BaseColor[0], r.BaseColor[1], r.BaseColor[2], r.Sheen[0], r.Sheen[1], r.Sheen[2], r.SheenRoughness}
		}, []float32{0.1, 0.05, 0.2, 0.45, 0.2, 0.25, 0.3}, []string{"BsdfSheen: drawn as glTF's sheen layer"}},
		// Absorption of one less its colour times its density.
		"glass_absorption": {vol, append(att(0.4, 1.4, 1.6), 1, 1.5), nil},
		// The Principled Volume scatters its colour times its density and absorbs (1 - colour)(1 - sqrt(absorption colour)) times it; without a surface the object is clear glass of IOR 1.
		"smoke": {vol, append(att(0.4, 0.4, 0.4), 1, 1), []string{"scattering is drawn as absorption"}},
		"fog":   {vol, append(att(0.2, 0.32, 0.44), 1, 1), []string{"scattering is drawn as absorption"}},
		"translucent": {func(r *Result) []float32 {
			return []float32{r.BaseColor[0], r.BaseColor[1], r.BaseColor[2], r.Translucency, r.TranslucencyColor[0], r.TranslucencyColor[1], r.TranslucencyColor[2]}
		}, []float32{0.3, 0.8, 0.2, 0.4, 0.3, 0.8, 0.2}, nil},
		"subsurface": {func(r *Result) []float32 {
			return []float32{r.BaseColor[0], r.BaseColor[1], r.BaseColor[2], r.Subsurface, r.SubsurfaceRadius[0], r.SubsurfaceRadius[1], r.SubsurfaceRadius[2], r.IOR, r.Roughness}
		}, []float32{0.9, 0.6, 0.5, 1, 0.1, 0.04, 0.02, 1.4, 1}, nil},
		// A quarter of a white glossy toon of size 0.2 over a diffuse one.
		"toon": {func(r *Result) []float32 {
			return []float32{r.BaseColor[0], r.BaseColor[1], r.BaseColor[2], r.Metallic, r.Roughness}
		}, []float32{0.775, 0.4, 0.325, 0.25, 0.8}, []string{"smooth diffuse BSDF", "smooth metal as rough as its size"}},
		// The Principled Hair's default melanin 0.8, all of it red, gives the absorption (0.552, 1.180, 3.096), which at roughness 0.3 reflects (0.0126, 0.0017, 0.00003).
		"hair": {func(r *Result) []float32 {
			return []float32{r.BaseColor[0], r.BaseColor[1], r.BaseColor[2], r.Metallic, r.Roughness}
		}, []float32{0.2563, 0.1508, 0.0500, 0.5, 0.2}, []string{"BsdfHair: a hair BSDF on a surface is drawn as a metal", "BsdfHairPrincipled: drawn as a dielectric"}},
		// A colour given as the reflectance comes back as itself.
		"hair_reflectance": {func(r *Result) []float32 {
			return []float32{r.BaseColor[0], r.BaseColor[1], r.BaseColor[2], r.Roughness, r.IOR}
		}, []float32{0.4, 0.2, 0.1, 0.3, 1.55}, []string{"BsdfHairPrincipled"}},
		// The specular colour over 0.04 is glTF's specular colour.
		"eevee_specular": {func(r *Result) []float32 {
			return []float32{r.BaseColor[0], r.BaseColor[1], r.BaseColor[2], r.BaseColor[3], r.SpecularTint[0], r.SpecularTint[1], r.SpecularTint[2], r.Roughness, r.Coat}
		}, []float32{0.2, 0.4, 0.6, 0.75, 1, 0.75, 0.5, 0.35, 0.5}, []string{"Cycles does not render EEVEE's Specular BSDF"}},
		"holdout": {func(r *Result) []float32 {
			return []float32{r.BaseColor[0], r.BaseColor[3]}
		}, []float32{0.5, 0.7}, []string{"Holdout: drawn as transparent"}},
		"ray_portal": {func(r *Result) []float32 {
			return []float32{r.BaseColor[3]}
		}, []float32{0.4}, []string{"BsdfRayPortal: drawn as transparent"}},
		"shader_to_rgb": {func(r *Result) []float32 {
			return []float32{r.Emission[0], r.Emission[1], r.Emission[2]}
		}, []float32{0.3, 0.5, 0.7}, []string{"ShaderToRGB"}},
		// On a mesh Cycles reads zero from the Hair, Point and Volume Info nodes, and the Particle Info node's random number of its dummy particle.
		"info": {func(r *Result) []float32 {
			return []float32{r.Metallic, r.Roughness, r.Emission[0], r.BaseColor[3]}
		}, []float32{0, 0, 0, 0.8603128}, nil},
	}
	seen := 0
	for _, o := range sc.Objects {
		c, ok := cases[o.Name]
		if !ok {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			var warns []string
			sh := Compile(o.Materials[0], Options{Warn: func(kind, detail string) { warns = append(warns, detail) }})
			got := c.check(sh.Bake(nil))
			if len(got) != len(c.vals) {
				t.Fatalf("got %v, want %v", got, c.vals)
			}
			for i := range got {
				if math.Abs(float64(got[i]-c.vals[i])) > 2e-4 {
					t.Errorf("got %v, want %v", got, c.vals)
					break
				}
			}
			joined := strings.Join(warns, "\n")
			for _, w := range c.warns {
				if !strings.Contains(joined, w) {
					t.Errorf("no warning with %q in %q", w, joined)
				}
			}
		})
	}
	if seen != len(cases) {
		t.Fatalf("found %d of the %d materials", seen, len(cases))
	}
}
