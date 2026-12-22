package blendsky

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

// skyGolden is testdata/blender_sky.json: Blender 5.2's Cycles render of each sky through a 16x8 equirectangular camera, with the ray direction of every pixel (rendered from the world's Generated coordinate) and the node's colour there. testdata/gen/gen_golden.sh makes it again.
type skyGolden struct {
	Width, Height int
	Dirs          [][3]float32
	Cases         []struct {
		Name   string
		Params struct {
			Type           int
			SunDirection   [3]float32 `json:"sun_direction"`
			Turbidity      float32
			GroundAlbedo   float32 `json:"ground_albedo"`
			SunDisc        bool    `json:"sun_disc"`
			SunSize        float32 `json:"sun_size"`
			SunIntensity   float32 `json:"sun_intensity"`
			SunElevation   float32 `json:"sun_elevation"`
			SunRotation    float32 `json:"sun_rotation"`
			Altitude       float32
			AirDensity     float32 `json:"air_density"`
			AerosolDensity float32 `json:"aerosol_density"`
			OzoneDensity   float32 `json:"ozone_density"`
		}
		RGB [][3]float32
	}
}

func TestMatchesBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/blender_sky.json")
	if err != nil {
		t.Fatal(err)
	}
	var g skyGolden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Cases) == 0 || len(g.Dirs) != g.Width*g.Height {
		t.Fatalf("golden has %d cases and %d directions for %dx%d", len(g.Cases), len(g.Dirs), g.Width, g.Height)
	}
	for _, c := range g.Cases {
		t.Run(c.Name, func(t *testing.T) {
			p := c.Params
			s := New(Params{Type: p.Type, SunDirection: p.SunDirection, Turbidity: p.Turbidity, GroundAlbedo: p.GroundAlbedo, SunDisc: p.SunDisc, SunSize: p.SunSize, SunIntensity: p.SunIntensity, SunElevation: p.SunElevation, SunRotation: p.SunRotation, Altitude: p.Altitude, AirDensity: p.AirDensity, AerosolDensity: p.AerosolDensity, OzoneDensity: p.OzoneDensity})
			for i, d := range g.Dirs {
				got, want := s.Eval(d), c.RGB[i]
				peak := max(want[0], want[1], want[2])
				for ch := range 3 {
					// Blender measured within 3e-5 relative; the floor keeps channels far below the pixel's brightest from dominating.
					tol := 2e-4 * max(math.Abs(float64(want[ch])), 1e-3*float64(peak), 1e-7)
					if diff := math.Abs(float64(got[ch] - want[ch])); diff > tol {
						t.Fatalf("pixel %d dir %v: got %v, Blender %v", i, d, got, want)
					}
				}
			}
		})
	}
}

func TestSimplifySun(t *testing.T) {
	deg := float32(math.Pi / 180)
	for _, tc := range []struct{ elev, rot, wantElev, wantRot float32 }{
		{15 * deg, 0, 15 * deg, twoPiF},
		{15 * deg, 30 * deg, 15 * deg, 330 * deg},
		{-10 * deg, -30 * deg, -10 * deg, 30 * deg},
		{100 * deg, 10 * deg, 80 * deg, 170 * deg},  // past the zenith the sun turns around
		{-100 * deg, 0, -80 * deg, 180 * deg},       // and past the nadir
		{370 * deg, 400 * deg, 10 * deg, 320 * deg}, // full turns wrap
	} {
		e, r := simplifySun(tc.elev, tc.rot)
		if math.Abs(float64(e-tc.wantElev)) > 1e-5 || math.Abs(float64(r-tc.wantRot)) > 1e-5 {
			t.Errorf("simplifySun(%v, %v) = %v, %v; want %v, %v", tc.elev/deg, tc.rot/deg, e/deg, r/deg, tc.wantElev/deg, tc.wantRot/deg)
		}
	}
}

// sunDirection is where the kernel places the sun of a Nishita sky with the given node elevation and rotation.
func sunDirection(elevation, rotation float32) [3]float32 {
	e, r := simplifySun(elevation, rotation)
	return sphericalToDirection(e-pi2F, r-pi2F)
}

func TestNishitaSunDisc(t *testing.T) {
	for _, typ := range []int{SingleScattering, MultipleScattering} {
		size := float32(0.05)
		p := Params{Type: typ, SunDisc: true, SunSize: size, SunIntensity: 1, SunElevation: 0.3, SunRotation: 0.7, Altitude: 100, AirDensity: 1, AerosolDensity: 1, OzoneDensity: 1}
		s := New(p)
		centre := sunDirection(p.SunElevation, p.SunRotation)
		inside := s.Eval(centre)
		outside := s.Eval(sunDirection(p.SunElevation+size, p.SunRotation))
		if inside[1] < 100*outside[1] {
			t.Errorf("type %d: sun centre %v is not far brighter than the sky beside it %v", typ, inside, outside)
		}
		p.SunDisc = false
		noDisc := New(p).Eval(centre)
		if noDisc[1] > 2*outside[1] {
			t.Errorf("type %d: without a disc the sun's direction is %v, the sky beside it %v", typ, noDisc, outside)
		}
	}
}

func TestNishitaSymmetricAboutSun(t *testing.T) {
	s := New(Params{Type: MultipleScattering, SunElevation: 0.2, SunRotation: 1.1, Altitude: 100, AirDensity: 1, AerosolDensity: 1, OzoneDensity: 1})
	for _, elev := range []float32{-0.3, 0.05, 0.4, 1.2} {
		for _, off := range []float32{0.3, 1, 2.5} {
			a := s.Eval(sunDirection(elev, 1.1+off))
			b := s.Eval(sunDirection(elev, 1.1-off))
			for ch := range 3 {
				if math.Abs(float64(a[ch]-b[ch])) > 1e-3*float64(max(a[ch], 1e-6)) {
					t.Fatalf("elevation %v, %v either side of the sun: %v and %v", elev, off, a, b)
				}
			}
		}
	}
}

func TestLUTDeterministic(t *testing.T) {
	p := Params{Type: MultipleScattering, SunElevation: 0.1, Altitude: 500, AirDensity: 1, AerosolDensity: 1, OzoneDensity: 1}
	a, b := New(p), New(p)
	for i := range a.lut {
		if math.Float32bits(a.lut[i]) != math.Float32bits(b.lut[i]) {
			t.Fatalf("texel value %d differs between runs: %v and %v", i, a.lut[i], b.lut[i])
		}
	}
}

func BenchmarkNewMultipleScattering(b *testing.B) {
	p := Params{Type: MultipleScattering, SunElevation: 0.26, Altitude: 100, AirDensity: 1, AerosolDensity: 1, OzoneDensity: 1}
	for b.Loop() {
		New(p)
	}
}

func BenchmarkNewSingleScattering(b *testing.B) {
	p := Params{Type: SingleScattering, SunElevation: 0.26, Altitude: 100, AirDensity: 1, AerosolDensity: 1, OzoneDensity: 1}
	for b.Loop() {
		New(p)
	}
}
