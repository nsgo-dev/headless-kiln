package cmdf

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/worldmap"
)

func runFantasymap(t *testing.T, args ...string) (int, fantasymapResult, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"fantasymap", "-json"}, args...), bytes.NewReader(nil), &out, &errBuf)
	var doc fantasymapResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s\n%s", err, out.String(), errBuf.String())
	}
	return code, doc, errBuf.String()
}

func decodePNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// TestFantasymapCLI draws a map with its layers and worldmap file, reports its kingdoms, settlements and rivers, and writes the same bytes on a rerun.
func TestFantasymapCLI(t *testing.T) {
	dir := t.TempDir()
	run := func(name string) fantasymapResult {
		out := filepath.Join(dir, name+".png")
		code, doc, stderr := runFantasymap(t, "-seed", "5", "-size", "400x260", "-kingdoms", "4", "-towns", "12", "-style", "ink", "-o", out, "-layers", filepath.Join(dir, name+"-layers"), "-worldmap", filepath.Join(dir, name+".worldmap.yaml"))
		if code != ExitOK || !doc.OK {
			t.Fatalf("fantasymap exited %d: %+v\n%s", code, doc.Result, stderr)
		}
		return doc
	}
	doc := run("a")
	if doc.Width != 400 || doc.Height != 260 || doc.Style != "ink" || doc.Seed != 5 {
		t.Fatalf("unexpected envelope: %+v", doc)
	}
	if len(doc.Kingdoms) != 4 || len(doc.Settlements) != 16 || len(doc.Rivers) == 0 || len(doc.Biomes) == 0 {
		t.Fatalf("%d kingdoms, %d settlements, %d rivers, %d biomes", len(doc.Kingdoms), len(doc.Settlements), len(doc.Rivers), len(doc.Biomes))
	}
	if doc.LandShare < 0.3 || doc.LandShare > 0.6 {
		t.Fatalf("land covers %.2f of the map with -sea %.2f", doc.LandShare, 0.55)
	}
	for _, s := range doc.Settlements {
		if s.Name == "" || s.KingdomName != doc.Kingdoms[s.Kingdom].Name || s.X < 0 || s.Y < 0 || s.X >= 400 || s.Y >= 260 {
			t.Fatalf("bad settlement %+v", s)
		}
	}
	for _, k := range doc.Kingdoms {
		if doc.Settlements[k.Capital].Kind != "capital" || !strings.HasPrefix(k.Color, "#") {
			t.Fatalf("bad kingdom %+v", k)
		}
	}
	for _, r := range doc.Rivers {
		if len(r.Points) < 2 || (r.Mouth == "river") != (r.Joins != nil) {
			t.Fatalf("bad river %+v", r)
		}
	}
	img := decodePNG(t, doc.Output)
	if img.Bounds().Dx() != 400 || img.Bounds().Dy() != 260 {
		t.Fatalf("map is %v", img.Bounds())
	}
	for _, p := range doc.Layers {
		if l := decodePNG(t, p); l.Bounds() != img.Bounds() {
			t.Fatalf("layer %s is %v", p, l.Bounds())
		}
	}
	if len(doc.Layers) != 5 {
		t.Fatalf("layers %v", doc.Layers)
	}
	region := decodePNG(t, filepath.Join(dir, "a-layers", "region.png")).(*image.Gray16)
	land := decodePNG(t, filepath.Join(dir, "a-layers", "land.png")).(*image.Gray)
	for i, v := range land.Pix {
		reg := int(region.Pix[2*i])<<8 | int(region.Pix[2*i+1])
		if (v >= 128) != (reg > 0) {
			t.Fatalf("pixel %d: land %d, region %d", i, v, reg)
		}
	}
	data, err := os.ReadFile(doc.WorldMap)
	if err != nil {
		t.Fatal(err)
	}
	wd, err := worldmap.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(wd.Rooms) != len(doc.Settlements) || wd.Rooms[0].Name != doc.Settlements[0].Name {
		t.Fatalf("worldmap rooms %+v", wd.Rooms)
	}

	again := run("b")
	for _, pair := range [][2]string{{"a.png", "b.png"}, {"a.worldmap.yaml", "b.worldmap.yaml"}, {"a-layers/biome.png", "b-layers/biome.png"}, {"a-layers/labels.png", "b-layers/labels.png"}} {
		x, _ := os.ReadFile(filepath.Join(dir, pair[0]))
		y, _ := os.ReadFile(filepath.Join(dir, pair[1]))
		if len(x) == 0 || !bytes.Equal(x, y) {
			t.Fatalf("%s and %s differ", pair[0], pair[1])
		}
	}
	a, _ := json.Marshal(doc.Settlements)
	b, _ := json.Marshal(again.Settlements)
	if !bytes.Equal(a, b) {
		t.Fatal("a rerun placed other settlements")
	}
}

// TestFantasymapFromHeightmap draws a heightmap PNG at its own aspect when -size is not given.
func TestFantasymapFromHeightmap(t *testing.T) {
	dir := t.TempDir()
	hm := image.NewGray16(image.Rect(0, 0, 120, 60))
	for y := range 60 {
		for x := range 120 {
			u, v := float64(x)/119*2-1, float64(y)/59*2-1
			h := math.Max(0, 1-math.Hypot(u, v)) * (0.6 + 0.4*math.Abs(math.Sin(3*math.Atan2(v, u))))
			g := uint16(h * 65535)
			hm.Pix[2*(y*120+x)], hm.Pix[2*(y*120+x)+1] = byte(g>>8), byte(g)
		}
	}
	src := filepath.Join(dir, "height.png")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, hm); err != nil {
		t.Fatal(err)
	}
	f.Close()
	code, doc, stderr := runFantasymap(t, "-from", src, "-sea", "0.6", "-kingdoms", "2", "-towns", "6", "-o", filepath.Join(dir, "map.png"))
	if code != ExitOK || !doc.OK {
		t.Fatalf("fantasymap exited %d: %+v\n%s", code, doc.Result, stderr)
	}
	if doc.Width != 1536 || doc.Height != 768 || doc.From != src {
		t.Fatalf("drew %dx%d from %q", doc.Width, doc.Height, doc.From)
	}
	if math.Abs(doc.LandShare-0.4) > 0.03 || len(doc.Kingdoms) != 2 {
		t.Fatalf("land %.3f, %d kingdoms", doc.LandShare, len(doc.Kingdoms))
	}
	cx, cy := doc.Settlements[0].X, doc.Settlements[0].Y
	if math.Hypot((cx-768)/768, (cy-384)/384) > 0.9 {
		t.Fatalf("capital at %.0f,%.0f is off the island", cx, cy)
	}
}

// TestFantasymapFlagErrors refuses bad flags with a usage error and a JSON failure document.
func TestFantasymapFlagErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "m.png")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-size", "big"}, "-size"},
		{[]string{"-size", "10x10"}, "size"},
		{[]string{"-sea", "1.5"}, "sea"},
		{[]string{"-kingdoms", "0"}, "kingdoms"},
		{[]string{"-towns", "-3"}, "towns"},
		{[]string{"-style", "crayon"}, "style"},
		{[]string{"-o", filepath.Join(dir, "m.jpg")}, ".png"},
		{[]string{"extra"}, "no arguments"},
	} {
		args := c.args
		if args[0] != "-o" {
			args = append(args, "-o", out)
		}
		code, doc, _ := runFantasymap(t, args...)
		if code != ExitUsage || doc.OK || !strings.Contains(doc.Error, c.want) {
			t.Errorf("%v: exit %d, error %q, want usage error naming %q", c.args, code, doc.Error, c.want)
		}
	}
	if code, doc, _ := runFantasymap(t, "-from", filepath.Join(dir, "missing.png"), "-o", out); code != ExitFailed || doc.OK || !strings.Contains(doc.Error, "-from: ") {
		t.Errorf("missing -from file: exit %d, error %q, want exit %d", code, doc.Error, ExitFailed)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("a refused run wrote the map")
	}
}
