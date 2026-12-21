package lightcookie

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// iesFile builds an LM-63-2002 file with TILT=NONE from its angle tables and one candela row per horizontal angle.
func iesFile(vert, horiz []float64, rows [][]float64) string {
	var b strings.Builder
	b.WriteString("IESNA:LM-63-2002\n[TEST] kiln\n[MANUFAC] Kiln test\n[MORE] second line\nTILT=NONE\n")
	b.WriteString("1 1000 1 " + itoa(len(vert)) + " " + itoa(len(horiz)) + " 1 2 0.1 0.1 0\n1.0 1.0 50\n")
	b.WriteString(join(vert) + "\n" + join(horiz) + "\n")
	for _, r := range rows {
		b.WriteString(join(r) + "\n")
	}
	return b.String()
}

func itoa(n int) string { return strconv.Itoa(n) }

func join(a []float64) string {
	parts := make([]string, len(a))
	for i, v := range a {
		parts[i] = strconv.FormatFloat(v, 'g', -1, 64)
	}
	return strings.Join(parts, " ")
}

func mustParse(t *testing.T, src string) *Photometry {
	t.Helper()
	p, err := ParseIES(strings.NewReader(src))
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, src)
	}
	return p
}

func near(a, b float64) bool { return math.Abs(a-b) <= 1e-9*math.Max(1, math.Abs(b)) }

var vert5 = []float64{0, 22.5, 45, 67.5, 90}

func TestParseRotational(t *testing.T) {
	p := mustParse(t, iesFile(vert5, []float64{0}, [][]float64{{1000, 800, 400, 100, 0}}))
	if p.Format != "LM-63-2002" || p.Tilt != "NONE" || p.Symmetry != SymmetryRotational || p.Keywords["MANUFAC"] != "Kiln test\nsecond line" {
		t.Fatalf("header: %+v", p)
	}
	for _, c := range []struct{ v, h, want float64 }{
		{0, 0, 1000}, {22.5, 123, 800}, {11.25, 300, 900}, {90, 45, 0}, {120, 0, 0},
	} {
		if got := p.Intensity(c.v, c.h); !near(got, c.want) {
			t.Errorf("Intensity(%g, %g) = %g, want %g", c.v, c.h, got, c.want)
		}
	}
}

func TestParseSymmetries(t *testing.T) {
	rowsFor := func(n int) [][]float64 {
		rows := make([][]float64, n)
		for h := range rows {
			rows[h] = []float64{float64(100 * (h + 1)), float64(50 * (h + 1)), 10, 5, 0}
		}
		return rows
	}
	cases := []struct {
		name  string
		horiz []float64
		sym   string
		same  [][2]float64 // pairs of horizontal angles that must give the same intensity
		exact map[float64]float64
	}{
		{"quadrant", []float64{0, 45, 90}, SymmetryQuadrant, [][2]float64{{135, 45}, {270, 90}, {315, 45}, {180, 0}, {200, 20}}, map[float64]float64{45: 200, 90: 300}},
		{"bilateral", []float64{0, 90, 180}, SymmetryBilateral, [][2]float64{{270, 90}, {200, 160}, {359, 1}}, map[float64]float64{180: 300}},
		{"bilateral-90", []float64{90, 180, 270}, SymmetryBilateral, [][2]float64{{0, 180}, {45, 135}, {300, 240}}, map[float64]float64{90: 100, 270: 300, 0: 200}},
		{"full", []float64{0, 90, 180, 270, 360}, SymmetryFull, [][2]float64{{360, 0}, {-90, 270}}, map[float64]float64{45: 150, 270: 400}},
		{"full-open", []float64{0, 90, 180, 270}, SymmetryFull, [][2]float64{{-90, 270}}, map[float64]float64{315: 250, 0: 100}},
	}
	for _, c := range cases {
		p := mustParse(t, iesFile(vert5, c.horiz, rowsFor(len(c.horiz))))
		if p.Symmetry != c.sym {
			t.Errorf("%s: symmetry %s, want %s", c.name, p.Symmetry, c.sym)
		}
		for _, s := range c.same {
			if a, b := p.Intensity(0, s[0]), p.Intensity(0, s[1]); !near(a, b) {
				t.Errorf("%s: Intensity(0, %g) = %g, Intensity(0, %g) = %g", c.name, s[0], a, s[1], b)
			}
		}
		for h, want := range c.exact {
			if got := p.Intensity(0, h); !near(got, want) {
				t.Errorf("%s: Intensity(0, %g) = %g, want %g", c.name, h, got, want)
			}
		}
	}
}

func TestParse1995IncludeAndMultipliers(t *testing.T) {
	src := "IESNA:LM-63-1995\r\n[TEST] x\r\nTILT=INCLUDE\r\n1\r\n3\r\n0,45,90\r\n1,0.9,0.8\r\n" +
		"2 -1 2 3 1 1 1 0 0 0\r\n0.5 1.0 20\r\n0 45 90\r\n0\r\n10, 20, 30\r\n"
	p := mustParse(t, src)
	if p.Format != "LM-63-1995" || p.Tilt != "INCLUDE" || p.Lamps != 2 || p.LumensPerLamp != -1 || p.UnitsType != 1 {
		t.Fatalf("header %+v", p)
	}
	if got := p.Intensity(45, 0); !near(got, 20) {
		t.Fatalf("multiplier 2 x ballast 0.5 gave %g, want 20", got)
	}
}

func TestProfileTextures(t *testing.T) {
	p := mustParse(t, iesFile(vert5, []float64{0, 45, 90}, [][]float64{{1000, 800, 400, 100, 0}, {900, 600, 300, 50, 0}, {800, 500, 200, 0, 0}}))
	peak := p.Peak()
	if peak != 1000 {
		t.Fatalf("peak %g", peak)
	}
	prof := p.Profile1D(8, peak)
	for x, got := range prof {
		v := 180 * (float64(x) + 0.5) / 8
		if want := p.meanAt(v) / peak; !near(got, want) {
			t.Errorf("profile[%d] = %g, want %g", x, got, want)
		}
	}
	if prof[7] != 0 {
		t.Errorf("profile above the horizon = %g, want 0", prof[7])
	}
	const w, h = 16, 8
	ll := p.LatLong(w, h, peak)
	for _, s := range [][2]int{{0, 0}, {3, 1}, {7, 2}, {12, 3}, {15, 7}} {
		hAng := 360 * (float64(s[0]) + 0.5) / w
		vAng := 180 * (float64(s[1]) + 0.5) / h
		if got, want := ll[s[1]*w+s[0]], p.Intensity(vAng, hAng)/peak; !near(got, want) {
			t.Errorf("latlong(%d,%d) = %g, want %g", s[0], s[1], got, want)
		}
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "lamp.ies")
	if err := os.WriteFile(path, []byte(iesFile(vert5, []float64{0, 45, 90}, [][]float64{{1000, 800, 400, 100, 0}, {900, 600, 300, 50, 0}, {800, 500, 200, 0, 0}})), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := WriteIES(path, IESOptions{OutDir: dir, Name: "lamp", Outputs: IESOutputs, ProfileWidth: 8, LatLongWidth: w, LatLongHeight: h,
		SpotSize: 32, Border: 2, CubeSize: 16, Layout: "hcross", PreviewWidth: 64, PreviewHeight: 32})
	if err != nil {
		t.Fatal(err)
	}
	if rep.PeakCandela != 1000 || rep.Symmetry != SymmetryQuadrant || len(rep.Outputs) != len(IESOutputs) || rep.SpotAngle < 5 || len(rep.Engines) == 0 {
		t.Fatalf("report %+v", rep)
	}
	f, err := os.Open(filepath.Join(dir, "lamp_latlong.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	r, _, _, _ := img.At(3, 1).RGBA()
	if got, want := float64(r)/65535, ll[1*w+3]; math.Abs(got-want) > 1.0/65535 {
		t.Fatalf("latlong PNG texel %g, want %g", got, want)
	}
}

func TestAnalyzeLambertian(t *testing.T) {
	var vert, row []float64
	for v := 0.0; v <= 90; v += 2.5 {
		vert = append(vert, v)
		row = append(row, 1000*math.Cos(v*math.Pi/180))
	}
	p := mustParse(t, iesFile(vert, []float64{0}, [][]float64{row}))
	a, err := p.Analyze()
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(a.Lumens-math.Pi*1000)/(math.Pi*1000) > 0.005 {
		t.Errorf("lumens %g, want %g", a.Lumens, math.Pi*1000)
	}
	if math.Abs(a.BeamAngle-120) > 0.5 || math.Abs(a.FieldAngle-2*math.Acos(0.1)*180/math.Pi) > 0.5 {
		t.Errorf("beam %g field %g", a.BeamAngle, a.FieldAngle)
	}
	if a.RatedLumens != 1000 || math.Abs(a.Efficiency-math.Pi) > 0.02 {
		t.Errorf("rated %g efficiency %g", a.RatedLumens, a.Efficiency)
	}
	if a.CutoffAngle < 89 || a.CutoffAngle > 90.5 {
		t.Errorf("cutoff %g", a.CutoffAngle)
	}
}

func TestIESCookies(t *testing.T) {
	p := mustParse(t, iesFile(vert5, []float64{0}, [][]float64{{1000, 800, 400, 100, 0}}))
	spot := p.SpotCookie(32, 2, 45, 0, 1000, true)
	if o := spot.PixOffset(0, 0); spot.Pix[o] != 0 || spot.Pix[o+3] != 255 {
		t.Fatal("spot cookie corner is not black")
	}
	if o := spot.PixOffset(16, 16); spot.Pix[o] < 240 {
		t.Fatalf("spot cookie centre %d, want the nadir intensity", spot.Pix[o])
	}
	faces := p.CubeCookie(16, 1000, true)
	if o := faces["ny"].PixOffset(8, 8); faces["ny"].Pix[o] < 235 {
		t.Fatalf("cube cookie straight down %d, want the nadir intensity", faces["ny"].Pix[o])
	}
	if o := faces["py"].PixOffset(8, 8); faces["py"].Pix[o] != 0 {
		t.Fatalf("cube cookie straight up %d, want 0", faces["py"].Pix[o])
	}
	edge, inner := seamDiffs(faces, 16)
	if edge > 1.5*inner+2.0/255 {
		t.Errorf("IES cube cookie seams: %.4f across edges, %.4f inside faces", edge, inner)
	}
	prev := p.Preview(64, 32, 90)
	centre := prev.Pix[prev.PixOffset(16, 16)]
	corner := prev.Pix[prev.PixOffset(0, 0)]
	if centre <= corner {
		t.Fatalf("floor under the light %d not brighter than its corner %d", centre, corner)
	}
}

func TestParseMalformed(t *testing.T) {
	good := iesFile(vert5, []float64{0}, [][]float64{{1000, 800, 400, 100, 0}})
	cases := map[string]string{
		"empty":           "",
		"no tilt":         "IESNA:LM-63-2002\n[TEST] x\n",
		"tilt nothing":    "IESNA:LM-63-2002\nTILT=\n",
		"truncated":       good[:len(good)-12],
		"not a number":    strings.Replace(good, "1000 800", "1000 abc", 1),
		"nan":             strings.Replace(good, "1000 800", "NaN 800", 1),
		"negative count":  strings.Replace(good, "1 1000 1 5 1", "1 1000 1 -5 1", 1),
		"fractional":      strings.Replace(good, "1 1000 1 5 1", "1 1000 1 5.5 1", 1),
		"huge":            strings.Replace(good, "1 1000 1 5 1", "1 1000 1 9999 9999", 1),
		"type":            strings.Replace(good, "1 1000 1 5 1 1 2", "1 1000 1 5 1 4 2", 1),
		"descending":      strings.Replace(good, "0 22.5 45", "0 45 22.5", 1),
		"vertical range":  strings.Replace(good, "67.5 90", "67.5 190", 1),
		"negative value":  strings.Replace(good, "1000 800", "1000 -800", 1),
		"bad symmetry":    iesFile(vert5, []float64{0, 45}, [][]float64{{1, 1, 1, 1, 1}, {1, 1, 1, 1, 1}}),
		"tilt short":      "IESNA:LM-63-2002\nTILT=INCLUDE\n1 5 0 10\n",
		"negative mult":   strings.Replace(good, "1 1000 1 5", "1 1000 -1 5", 1),
		"zero units type": strings.Replace(good, "1 1000 1 5 1 1 2", "1 1000 1 5 1 1 0", 1),
	}
	for name, src := range cases {
		if _, err := ParseIES(strings.NewReader(src)); err == nil {
			t.Errorf("%s: parsed without error", name)
		}
	}
	zero := mustParse(t, iesFile(vert5, []float64{0}, [][]float64{{0, 0, 0, 0, 0}}))
	if _, err := zero.Analyze(); err == nil {
		t.Error("all-zero profile analysed")
	}
	typeB := mustParse(t, strings.Replace(good, "1 1000 1 5 1 1 2", "1 1000 1 5 1 2 2", 1))
	if _, err := typeB.Analyze(); err == nil {
		t.Error("type B analysed")
	}
}
