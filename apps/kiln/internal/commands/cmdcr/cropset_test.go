package cmdcr

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/farming"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
	"github.com/nsgo-dev/nsgo/core"
)

func runCropset(t *testing.T, want int, args ...string) (CropsetResult, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"cropset"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
	if code != want {
		t.Fatalf("cropset %v exited %d, want %d: %s %s", args, code, want, errBuf.String(), out.String())
	}
	var doc CropsetResult
	if want == ExitOK {
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
	}
	return doc, out.String() + errBuf.String()
}

func TestCropsetEndToEnd(t *testing.T) {
	dir := t.TempDir()
	args := []string{"-crops", "tomato,strawberry", "-growing", "3", "-size", "16", "-scale", "2", "-days", "2", "-package", "farmart", "-o", dir}
	doc, raw := runCropset(t, ExitOK, args...)
	if !doc.OK || doc.Command != "cropset" || len(doc.Crops) != 2 || doc.Style != "pixel" || doc.Width != 7*34-2 || doc.Height != 3*34-2 {
		t.Fatalf("report %s", raw)
	}
	want := []string{"tomato_seed", "tomato_sprout", "tomato_growing1", "tomato_growing2", "tomato_growing3", "tomato_ripe", "tomato_withered"}
	if !slices.Equal(doc.Frames[:7], want) || doc.Frames[7] != "strawberry_seed" || !slices.Equal(doc.Frames[14:], []string{"soil_tilled", "soil_watered", "soil_untilled"}) {
		t.Errorf("frames %v", doc.Frames)
	}
	meta, err := os.ReadFile(doc.Atlas)
	if err != nil {
		t.Fatal(err)
	}
	atlas, err := sprite.LoadAtlas(core.ImageSource{URI: "asset:cropset.png"}, meta)
	if err != nil {
		t.Fatalf("NSGo Game cannot load the atlas: %v", err)
	}
	if len(atlas.Frames) != len(doc.Frames) {
		t.Errorf("atlas has %d frames, want %d", len(atlas.Frames), len(doc.Frames))
	}
	for _, name := range doc.Frames {
		if _, ok := atlas.Frames[name]; !ok {
			t.Errorf("atlas lacks %s", name)
		}
	}
	data, err := os.ReadFile(doc.Data)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Atlas string            `json:"atlas"`
		Crops []json.RawMessage `json:"crops"`
	}
	if err := json.Unmarshal(data, &file); err != nil || file.Atlas != FileAtlas || len(file.Crops) != 2 {
		t.Fatalf("%v %s", err, data)
	}
	for i, rawKind := range file.Crops {
		var k farming.CropKind
		if err := json.Unmarshal(rawKind, &k); err != nil {
			t.Fatal(err)
		}
		if err := k.Validate(); err != nil || k.Stages != 6 || k.DaysPerStage != 2 || k.Stages != len(doc.Crops[i].Frames) || k.ID != doc.Crops[i].ID {
			t.Errorf("crop %d: %+v, %v", i, k, err)
		}
	}
	if doc.CropsYAML != filepath.Join(dir, FileCrops) {
		t.Errorf("crops document %q", doc.CropsYAML)
	}
	book, err := farming.LoadCropsFS(os.DirFS(dir), FileCrops)
	if err != nil || len(book.Crops) != 2 || book.Crops[0].ID != "tomato" || len(book.Crops[0].Frames) != 6 || book.Crops[0].WitheredFrame != "tomato_withered" {
		t.Fatalf("NSGo Game reads the crops document as %+v: %v", book, err)
	}
	src, err := os.ReadFile(doc.Go)
	if err != nil || !bytes.Contains(src, []byte("package farmart")) || !bytes.Contains(src, []byte(`Tomato     = farming.CropKind{ID: "tomato", Stages: 6, DaysPerStage: 2}`)) {
		t.Errorf("Go file %v:\n%s", err, src)
	}
	sheet, _ := os.ReadFile(doc.Image)
	again := t.TempDir()
	runCropset(t, ExitOK, append(args[:len(args)-1], again)...)
	if second, _ := os.ReadFile(filepath.Join(again, FileImage)); !bytes.Equal(sheet, second) {
		t.Error("two runs wrote different sheets")
	}
}

func TestCropsetText(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := Run([]string{"cropset", "-crops", "corn", "-size", "16", "-style", "flat", "-o", t.TempDir()}, bytes.NewReader(nil), &out, &errBuf); code != ExitOK {
		t.Fatalf("exit %d: %s", code, errBuf.String())
	}
	if s := out.String(); !strings.Contains(s, "1 crops (corn 5 stages x 2 days), flat style, 16 pixels x1: 9 frames") {
		t.Errorf("summary %q", s)
	}
}

func TestCropsetUsage(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"extra"}, "takes no arguments"},
		{[]string{"-crops", "wheat,rice"}, `unknown crop "rice"`},
		{[]string{"-crops", ","}, "no crops"},
		{[]string{"-growing", "0"}, "growing stages must be 1 to 6"},
		{[]string{"-size", "18"}, "multiple of 4"},
		{[]string{"-scale", "0"}, "scale must be 1 to 8"},
		{[]string{"-style", "smooth"}, "style must be pixel or flat"},
		{[]string{"-days", "-1"}, "days per stage"},
		{[]string{"-cols", "-1"}, "-cols must be 0 or more"},
		{[]string{"-package", "func"}, "-package must be a Go package name"},
	} {
		var out, errBuf bytes.Buffer
		code := Run(append([]string{"cropset", "-o", t.TempDir()}, c.args...), bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage || !strings.Contains(out.String()+errBuf.String(), c.want) {
			t.Errorf("%v: exit %d, %q %q, want %q", c.args, code, out.String(), errBuf.String(), c.want)
		}
	}
}
