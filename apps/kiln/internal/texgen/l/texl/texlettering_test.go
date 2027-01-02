package texl

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/draw/typeface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/draw/typeface/typefacetest"
)

func TestTexLettering(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, args ...string) tlltResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"gen", "tex", "lettering", "-em", "48", "-json", "-o", filepath.Join(dir, name)}, args...), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("exit %d: %s%s", code, stderr.String(), stdout.String())
		}
		var doc tlltResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	across := write("across.png", "-text", "Tea house", "-ink", "#a01020")
	down := write("down.png", "-text", "おちゃ", "-vertical", "-paper", "#f0e8d0")
	if across.Width <= 2*across.Height || down.Height <= 2*down.Width {
		t.Errorf("across is %dx%d, down %dx%d", across.Width, across.Height, down.Width, down.Height)
	}
	img := clikittest.ReadNRGBA(t, filepath.Join(dir, "across.png"))
	if img.Bounds().Dx() != across.Width || img.Bounds().Dy() != across.Height {
		t.Errorf("the file is %v, the report says %dx%d", img.Bounds(), across.Width, across.Height)
	}
	if c := img.NRGBAAt(0, 0); c.A != 0 || c.R != 0xa0 {
		t.Errorf("the ground is %v, want the see-through colour of the ink", c)
	}
	inked := 0
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] > 200 {
			inked++
		}
	}
	if share := float64(inked) / float64(len(img.Pix)/4); share < .05 || share > .5 {
		t.Errorf("ink covers %.3f of the picture", share)
	}
	if c := clikittest.ReadNRGBA(t, filepath.Join(dir, "down.png")).NRGBAAt(0, 0); c.A != 255 || c.R != 0xf0 {
		t.Errorf("the paper is %v", c)
	}
	write("again.png", "-text", "Tea house", "-ink", "#a01020")
	one, _ := os.ReadFile(filepath.Join(dir, "across.png"))
	two, _ := os.ReadFile(filepath.Join(dir, "again.png"))
	if !bytes.Equal(one, two) {
		t.Error("the same words gave different bytes")
	}
	font := filepath.Join(dir, "small.ttf")
	if err := os.WriteFile(font, typefacetest.Collect(typefacetest.Letters)[0], 0o644); err != nil {
		t.Fatal(err)
	}
	if clean := write("font.png", "-text", "口々", "-font", font, "-dry", "0"); clean.Width < clean.Height {
		t.Errorf("two letters of a font are %dx%d", clean.Width, clean.Height)
	}
	if dry := write("both.png", "-text", "お口", "-font", "brush:"+font); dry.Width < dry.Height {
		t.Errorf("a letter of the brush and one of a font are %dx%d", dry.Width, dry.Height)
	}
	was := typeface.Dirs
	typeface.Dirs = func() []string { return []string{dir} }
	defer func() { typeface.Dirs = was }()
	if found := write("none.png", "-text", "口 々", "-fonts").Fonts; len(found) != 1 || found[0].Ref != font {
		t.Errorf("found %+v", found)
	}
	if _, err := os.Stat(filepath.Join(dir, "none.png")); err == nil {
		t.Error("-fonts wrote a picture")
	}
	for _, c := range []struct{ want, flag, value string }{
		{"-font must be", "-font", "bold"},
		{"has no T", "-font", font},
		{"the brush has no strokes for 鬱", "-text", "鬱"},
		{"-ink must be #RRGGBB", "-ink", "red"},
		{"-align must be", "-align", "top"},
		{"break the line", "-text", strings.Repeat("Tea house ", 60)},
	} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"gen", "tex", "lettering", "-text", "Tea", "-o", filepath.Join(dir, "x.png"), c.flag, c.value}, nil, &stdout, &stderr)
		if code == ExitOK || !strings.Contains(stderr.String(), c.want) {
			t.Errorf("%s %.20s: exit %d, %s", c.flag, c.value, code, stderr.String())
		}
	}
}
