package cropart

import (
	"bytes"
	"encoding/json"
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/farming"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

func mustBuild(t *testing.T, o Options) *Set {
	t.Helper()
	s, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func all(style Style, growing int) Options {
	return Options{Crops: CropIDs(), Growing: growing, Size: 32, Scale: 1, Style: style, Seed: 1}
}

// area is the sum of a frame's alpha, in pixels.
func area(img *image.NRGBA) float64 {
	var a float64
	for i := 3; i < len(img.Pix); i += 4 {
		a += float64(img.Pix[i]) / 255
	}
	return a
}

// saturation is a frame's alpha-weighted mean HSV saturation.
func saturation(img *image.NRGBA) float64 {
	var s, w float64
	for i := 0; i < len(img.Pix); i += 4 {
		p := img.Pix[i : i+4]
		hi := float64(max(p[0], p[1], p[2]))
		lo := float64(min(p[0], p[1], p[2]))
		if p[3] == 0 || hi == 0 {
			continue
		}
		a := float64(p[3]) / 255
		s, w = s+a*(hi-lo)/hi, w+a
	}
	return s / w
}

// near counts a frame's opaque pixels within dist of colour c (0 to 441).
func near(img *image.NRGBA, c rgb, dist float64) int {
	n := 0
	want := c.nrgba()
	for i := 0; i < len(img.Pix); i += 4 {
		p := img.Pix[i : i+4]
		if p[3] < 200 {
			continue
		}
		if math.Sqrt(sq(float64(p[0])-float64(want.R))+sq(float64(p[1])-float64(want.G))+sq(float64(p[2])-float64(want.B))) <= dist {
			n++
		}
	}
	return n
}

func sq(v float64) float64 { return v * v }

func TestStagesGrowRipenAndWither(t *testing.T) {
	for _, style := range Styles {
		for _, growing := range []int{1, 2, 4} {
			s := mustBuild(t, all(style, growing))
			names := StageNames(growing)
			if want := len(Crops)*(len(names)+1) + len(SoilStates); len(s.Frames) != want {
				t.Fatalf("%s/%d: %d frames, want %d", style, growing, len(s.Frames), want)
			}
			for _, c := range Crops {
				prev := -1.0
				for _, st := range names {
					img, ok := s.Image(c.ID + "_" + st)
					if !ok {
						t.Fatalf("no frame %s_%s", c.ID, st)
					}
					a := area(img)
					if a <= prev {
						t.Errorf("%s/%d: %s_%s covers %.1f pixels, no more than the stage before's %.1f", style, growing, c.ID, st, a, prev)
					}
					prev = a
				}
				ripe, _ := s.Image(c.ID + "_ripe")
				before, _ := s.Image(c.ID + "_" + names[len(names)-2])
				dead, _ := s.Image(c.ID + "_withered")
				if n := near(ripe, c.produce, 40); n < 4 || near(before, c.produce, 40) >= n {
					t.Errorf("%s/%d: ripe %s shows %d produce pixels, the stage before %d", style, growing, c.ID, n, near(before, c.produce, 40))
				}
				if sr, sw := saturation(ripe), saturation(dead); sw >= sr*0.8 {
					t.Errorf("%s/%d: withered %s saturation %.3f is not well below ripe's %.3f", style, growing, c.ID, sw, sr)
				}
			}
			for _, st := range SoilStates {
				img, _ := s.Image("soil_" + st)
				if area(img) != 32*32 {
					t.Errorf("soil_%s is not opaque", st)
				}
			}
		}
	}
}

func TestDeterministicAndSeeded(t *testing.T) {
	o := all(StylePixel, 2)
	o.Scale = 2
	a, b := mustBuild(t, o), mustBuild(t, o)
	o.Seed = 2
	c := mustBuild(t, o)
	sa, ma, err := a.Sheet("cropset.png", 0)
	if err != nil {
		t.Fatal(err)
	}
	sb, mb, _ := b.Sheet("cropset.png", 0)
	sc, _, _ := c.Sheet("cropset.png", 0)
	if !bytes.Equal(sa.Pix, sb.Pix) || !bytes.Equal(ma, mb) {
		t.Error("the same options drew different sheets")
	}
	if bytes.Equal(sa.Pix, sc.Pix) {
		t.Error("another seed drew the same sheet")
	}
	if sa.Rect.Dx() != 6*66-2 || sa.Rect.Dy() != 7*66-2 {
		t.Errorf("sheet %v, want a crop a row of 64-pixel cells", sa.Rect)
	}
}

// TestCropsFileLoads checks NSGo Game parses the crops document as the set's kinds with their frames, and that each stage's frame is the one farming.Crop.Frame draws.
func TestCropsFileLoads(t *testing.T) {
	s := mustBuild(t, Options{Crops: []string{"corn", "carrot"}, Growing: 3, Size: 16, Scale: 1, Style: StylePixel, Days: 4})
	data, err := s.CropsFile()
	if err != nil {
		t.Fatal(err)
	}
	b, err := farming.ParseCrops(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if len(b.Crops) != len(s.Kinds) {
		t.Fatalf("%d crops, want %d", len(b.Crops), len(s.Kinds))
	}
	for i, k := range b.Crops {
		want := s.Kinds[i]
		if k.ID != want.ID || k.Stages != want.Stages || k.DaysPerStage != 4 || k.WitheredFrame != want.Withered || strings.Join(k.Frames, ",") != strings.Join(want.Frames, ",") {
			t.Errorf("crop %d: %+v, want %+v", i, k, want)
		}
		for stage, f := range want.Frames {
			c := &farming.Crop{Kind: k.ID, Stage: stage}
			if got, ok := c.Frame(k); !ok || got != f {
				t.Errorf("%s stage %d draws %q, want %q", k.ID, stage, got, f)
			}
		}
	}
}

func TestDataFileDecodesAsCropKinds(t *testing.T) {
	s := mustBuild(t, Options{Crops: []string{"corn", "carrot"}, Growing: 3, Size: 16, Scale: 1, Style: StylePixel, Days: 4})
	data, err := s.DataFile("cropset.json", "cropset.png")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Crops []json.RawMessage `json:"crops"`
		Soil  map[string]string `json:"soil"`
	}
	if err := json.Unmarshal(data, &doc); err != nil || len(doc.Crops) != 2 || doc.Soil["watered"] != "soil_watered" {
		t.Fatalf("%v %s", err, data)
	}
	for i, raw := range doc.Crops {
		var k farming.CropKind
		if err := json.Unmarshal(raw, &k); err != nil {
			t.Fatal(err)
		}
		if err := k.Validate(); err != nil || k.ID != s.Kinds[i].ID || k.Stages != 6 || k.DaysPerStage != 4 || len(s.Kinds[i].Frames) != k.Stages {
			t.Errorf("crop %d: %+v %v", i, k, err)
		}
		for _, f := range s.Kinds[i].Frames {
			if _, ok := s.Image(f); !ok {
				t.Errorf("no frame %s", f)
			}
		}
	}
}

func TestValidate(t *testing.T) {
	ok := Options{Crops: []string{"wheat"}, Growing: 2, Size: 32, Scale: 1, Style: StylePixel}
	for want, o := range map[string]Options{
		"unknown crop":  {Crops: []string{"rice"}, Growing: 2, Size: 32, Scale: 1, Style: StylePixel},
		"listed twice":  {Crops: []string{"wheat", "wheat"}, Growing: 2, Size: 32, Scale: 1, Style: StylePixel},
		"growing":       {Crops: ok.Crops, Growing: 7, Size: 32, Scale: 1, Style: StylePixel},
		"multiple of 4": {Crops: ok.Crops, Growing: 2, Size: 30, Scale: 1, Style: StylePixel},
		"scale":         {Crops: ok.Crops, Growing: 2, Size: 32, Scale: 9, Style: StylePixel},
		"style":         {Crops: ok.Crops, Growing: 2, Size: 32, Scale: 1, Style: "smooth"},
		"no crops":      {Growing: 2, Size: 32, Scale: 1, Style: StylePixel},
	} {
		if err := o.Validate(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: %v, want %q", o, err, want)
		}
	}
	if err := ok.Validate(); err != nil {
		t.Error(err)
	}
}

// snippetDir holds a generated Go file, renamed to a test file so only go test compiles it: package nsgocheck's own test then runs it against NSGo Game's real farming package.
var snippetDir = filepath.Join("nsgocheck")

// TestGoFileMatchesNSGoCheck regenerates nsgocheck's crops and holds the Go file to the copy there byte for byte; with -update it rewrites it.
func TestGoFileMatchesNSGoCheck(t *testing.T) {
	s := mustBuild(t, Options{Crops: []string{"wheat", "pumpkin"}, Growing: 2, Size: 16, Scale: 1, Style: StylePixel})
	src, err := s.GoFile("nsgocheck")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(snippetDir, "crops_test.go")
	if gametest.ShouldUpdateGolden() {
		if err := os.WriteFile(path, src, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(src, want) {
		t.Fatalf("nsgocheck/crops_test.go is stale (%v); rerun with -update:\n%s", err, src)
	}
}

// TestGolden holds ripe wheat, ripe tomato, ripe pumpkin and watered soil at 16 pixels side by side.
func TestGolden(t *testing.T) {
	s := mustBuild(t, Options{Crops: []string{"wheat", "tomato", "pumpkin"}, Growing: 2, Size: 16, Scale: 1, Style: StylePixel})
	strip := image.NewNRGBA(image.Rect(0, 0, 64, 16))
	for i, name := range []string{"wheat_ripe", "tomato_ripe", "pumpkin_ripe", "soil_watered"} {
		img, _ := s.Image(name)
		draw.Draw(strip, img.Rect.Add(image.Pt(16*i, 0)), img, image.Point{}, draw.Src)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "ripe-strip.png"), strip, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.02})
}
