package authorbuild

import (
	"fmt"
	"image"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestSculptDraftAtlas checks that a draft doubles maps of 1024 texels that a stack of boards would share too thinly, and leaves those of a ball and every other size alone.
func TestSculptDraftAtlas(t *testing.T) {
	var boards strings.Builder
	boards.WriteString("version: 1\nname: boards\nresolution: 48\nsmoothness: 0.005\nprimitives:\n- {shape: sphere, pos: [0, 0.05, 0], radius: 0.1, color: '#d02010'}\n")
	for i := range 8 {
		fmt.Fprintf(&boards, "- {shape: box, pos: [0, %.2f, 0], size: [1, 0.05, 1]}\n", 0.12*float64(i))
	}
	ball := "version: 1\nname: ball\nresolution: 24\nprimitives:\n- {shape: sphere, radius: 0.5}\n- {shape: sphere, pos: [0, 0.5, 0], radius: 0.2, color: '#d02010'}\n"
	for _, c := range []struct {
		name, src, size string
		draft           bool
		want            int
	}{
		{"boards", boards.String(), "1024", true, 2048},
		{"boards in full", boards.String(), "1024", false, 1024},
		{"boards at 512", boards.String(), "512", true, 512},
		{"ball", ball, "1024", true, 1024},
	} {
		o := DefaultSculptOptions()
		o.Draft, o.ColorTexture, o.NormalMap = c.draft, c.size, "off"
		b, rep := buildGlow(t, c.src, o)
		if b.Process.UVAtlasSize != c.want {
			t.Errorf("%s: maps of %d texels, want %d; %d charts", c.name, b.Process.UVAtlasSize, c.want, b.Process.UVCharts)
		}
		for _, d := range rep.Diagnostics {
			if c.draft && strings.Contains(d.Message, "texel texture asked for") {
				t.Errorf("%s: a draft warns of its own map size: %s", c.name, d.Message)
			}
		}
	}
}

// TestSculptDraftDetail checks that a draft without a GPU takes the larger maps for a narrow coloured hem alone, and that it names the weave that its smaller maps leave out and a full build shows.
func TestSculptDraftDetail(t *testing.T) {
	shelf := func(boards int, trim string) string {
		var s strings.Builder
		fmt.Fprintf(&s, "version: 1\nname: shelf\nresolution: 48\nsmoothness: 0.005\nmaterials: [{name: shirt, surface: cloth, color: '#406080'}]\nprimitives:\n- {shape: panel, material: shirt, thickness: .02, wrap: [[.3, 1.2], [.3, .9]], outline: [[-.5,0],[.5,0],[.5,.25],[-.5,.25]]%s}\n", trim)
		for i := range boards {
			fmt.Fprintf(&s, "- {shape: box, material: shirt, pos: [0, %.2f, 0], size: [1, 0.05, 1]}\n", 0.12*float64(i))
		}
		return s.String()
	}
	hem := ", trim: {width: 0.006, color: '#d9a441'}"
	for _, c := range []struct {
		name, src string
		draft     bool
		size      int
		lost      string
	}{
		{"a wide hem", shelf(6, ", trim: {width: 0.06, color: '#d9a441'}"), true, 1024, "the weave of shirt"},
		{"a narrow hem", shelf(6, hem), true, 2048, ""},
		{"a weave", shelf(1, ""), true, 1024, "the weave of shirt"},
		{"a weave in full", shelf(1, ""), false, 1024, ""},
	} {
		o := DefaultSculptOptions()
		o.Draft, o.ColorTexture, o.NormalMap = c.draft, "1024", "1024"
		b, rep := buildGlow(t, c.src, o)
		if b.Process.UVAtlasSize != c.size {
			t.Errorf("%s: maps of %d texels, want %d", c.name, b.Process.UVAtlasSize, c.size)
		}
		said := ""
		for _, d := range rep.Diagnostics {
			if d.Code == diag.CodeSculptDraftDetail {
				said += d.Message
			}
		}
		if c.lost == "" && said != "" || !strings.Contains(said, c.lost) {
			t.Errorf("%s: says %q, want %q", c.name, said, c.lost)
		}
	}
}

// TestSculptStripeAtlas checks that maps of colour and shade alone grow for a hem too narrow for them, however few the charts, and not for a wide one.
func TestSculptStripeAtlas(t *testing.T) {
	for _, c := range []struct {
		width string
		want  int
	}{{"0.06", 512}, {"0.004", 1024}, {"0.002", 2048}} {
		src := "version: 1\nname: flag\nresolution: 32\nmaterials: [{name: cloth, color: '#406080', aoDarken: 0.2}]\nprimitives:\n- {shape: panel, material: cloth, thickness: .02, wrap: [[.3, 1.2], [.3, .9]], outline: [[-.5,0],[.5,0],[.5,.25],[-.5,.25]], trim: {width: " + c.width + ", color: '#d9a441'}}\n"
		b, _ := buildGlow(t, src, DefaultSculptOptions())
		if b.Process.UVAtlasSize != c.want {
			t.Errorf("a hem of %s: maps of %d texels, want %d", c.width, b.Process.UVAtlasSize, c.want)
		}
	}
}

// oneSlot keeps the last thing it is given, as the store of the command line does.
type oneSlot struct {
	name string
	data []byte
}

func (s *oneSlot) Kept(name string) ([]byte, bool) { return s.data, s.data != nil && s.name == name }
func (s *oneSlot) Keep(name string, data []byte)   { s.name, s.data = name, data }

// TestSculptDraftMapsStayDrafts checks that a draft whose narrow hem needs the larger colour map measures its other maps at half that, makes the normal map as large only for the relief of a weave, and that a full build after it, which finds what it kept, is one from an empty store.
func TestSculptDraftMapsStayDrafts(t *testing.T) {
	src := "version: 1\nname: shelf\nresolution: 48\nsmoothness: 0.005\nmaterials: [{name: shirt, surface: cloth, color: '#406080'}]\nprimitives:\n- {shape: panel, material: shirt, thickness: .03, wrap: [[.3, 1.2], [.3, .9]], outline: [[-.5,0],[.5,0],[.5,.25],[-.5,.25]], trim: {width: 0.006, color: '#d9a441'}}\n"
	for i := range 6 {
		src += fmt.Sprintf("- {shape: box, material: shirt, pos: [0, %.2f, 0], size: [1, 0.05, 1]}\n", 0.12*float64(i))
	}
	build := func(src string, draft bool, kept map[string]*oneSlot) []*image.NRGBA {
		o := DefaultSculptOptions()
		o.Draft, o.ColorTexture, o.NormalMap = draft, "1024", "1024"
		o.Kept = func(kind string) scenesculpt.SculptKept {
			if kept[kind] == nil {
				kept[kind] = &oneSlot{}
			}
			return kept[kind]
		}
		b, _ := buildGlow(t, src, o)
		m := &b.Scene.Built.Drawables[0].Parts[0].Material
		return []*image.NRGBA{m.BaseColorTexture.Image.(*image.NRGBA), m.NormalTexture.Image.(*image.NRGBA), m.MetallicRoughnessTexture.Image.(*image.NRGBA)}
	}
	store := map[string]*oneSlot{}
	draft := build(src, true, store)
	plain := build(strings.Replace(src, "surface: cloth, ", "roughness: 0.8, ", 1), true, map[string]*oneSlot{})
	for i, want := range [][2]int{{2048, 2048}, {2048, 1024}, {1024, 1024}} {
		if got := [2]int{draft[i].Rect.Dx(), plain[i].Rect.Dx()}; got != want {
			t.Errorf("map %d of the drafts of woven and of plain cloth are %d texels wide, want %d", i, got, want)
		}
	}
	full := build(src, false, store)
	if !reflect.DeepEqual(full, build(src, false, map[string]*oneSlot{})) {
		t.Error("a full build after a draft differs from one from an empty store")
	}
	if again := build(src, true, store); !reflect.DeepEqual(again, draft) {
		t.Error("a draft after a full build differs from the first")
	}
}
