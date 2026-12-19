package layersprite_test

import (
	"image"
	"image/color"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/ora"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/ora/oratest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/psd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/psd/psdtest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/layersprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2d"
)

// box is a w x h image of one colour.
func box(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return img
}

// framed is a w x h image with a transparent border of pad pixels around a block of c.
func framed(w, h, pad int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := pad; y < h-pad; y++ {
		for x := pad; x < w-pad; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

var (
	red   = color.NRGBA{200, 20, 30, 255}
	green = color.NRGBA{10, 180, 40, 160}
	blue  = color.NRGBA{0, 0, 200, 255}
)

func decodePSD(t *testing.T, f psdtest.File) *layersprite.Document {
	t.Helper()
	p, err := psd.Decode(psdtest.Encode(f))
	if err != nil {
		t.Fatal(err)
	}
	return layersprite.FromPSD(p)
}

// character is a 12 x 10 document: a background, an arm group of a hand and a hidden sketch at group opacity 200, an RLE shade with fill opacity reaching off the canvas, and an [ignore] note.
func character() psdtest.File {
	f := psdtest.File{Width: 12, Height: 10}
	f.Layers = append(f.Layers, psdtest.Layer{Name: "body", Left: 2, Top: 1, Image: framed(6, 8, 1, red), Opacity: 255})
	f.Layers = append(f.Layers, psdtest.Group("arm", false, 200,
		psdtest.Layer{Name: "hand?", Unicode: "手", Left: 7, Top: 4, Image: box(3, 2, green), Opacity: 255, RLE: true},
		psdtest.Layer{Name: "sketch", Image: box(12, 10, blue), Opacity: 128, Hidden: true},
	)...)
	f.Layers = append(f.Layers, psdtest.Layer{Name: "shade", Left: 10, Top: -2, Image: box(4, 4, blue), Opacity: 255, Fill: 102, Blend: "mul ", RLE: true})
	f.Layers = append(f.Layers, psdtest.Layer{Name: "notes [ignore]", Image: box(2, 2, red), Opacity: 255})
	return f
}

func names(r *layersprite.Result) []string {
	var out []string
	for _, s := range r.Sprites {
		out = append(out, s.Name)
	}
	return out
}

func rect(s layersprite.Sprite) image.Rectangle { return image.Rect(s.X, s.Y, s.X+s.W, s.Y+s.H) }

func hasWarning(r *layersprite.Result, sub string) bool {
	return slices.ContainsFunc(r.Warnings, func(w string) bool { return strings.Contains(w, sub) })
}

func TestMapParts(t *testing.T) {
	doc := decodePSD(t, character())
	o := layersprite.DefaultOptions()
	r, err := layersprite.Map(doc, o)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(r); !reflect.DeepEqual(got, []string{"body", "arm", "shade"}) {
		t.Fatalf("sprites %v", got)
	}
	body, arm, shade := r.Sprites[0], r.Sprites[1], r.Sprites[2]
	// The body's transparent border is trimmed off; its place on the canvas is kept.
	if rect(body) != image.Rect(3, 2, 7, 8) || body.Image.Rect != rect(body) || body.Image.NRGBAAt(3, 2) != red {
		t.Errorf("body %v, image %v", rect(body), body.Image.Rect)
	}
	// The arm group merges its shown layer; the group's opacity scales the hand's alpha.
	wantA := uint8((160*200 + 127) / 255)
	if rect(arm) != image.Rect(7, 4, 10, 6) || arm.Merged != 1 || arm.Layer != "arm" || arm.Image.NRGBAAt(8, 5) != (color.NRGBA{10, 180, 40, wantA}) {
		t.Errorf("arm %+v pixel %v, want alpha %d", rect(arm), arm.Image.NRGBAAt(8, 5), wantA)
	}
	// Fill opacity 102 of 255 is 40%, and the canvas crops the shade.
	if rect(shade) != image.Rect(10, 0, 12, 2) || shade.Image.NRGBAAt(11, 1) != (color.NRGBA{0, 0, 200, 102}) {
		t.Errorf("shade %v pixel %v", rect(shade), shade.Image.NRGBAAt(11, 1))
	}
	wantSkipped := []layersprite.Skipped{{Layer: "arm/sketch", Reason: "hidden"}, {Layer: "notes", Reason: "[ignore]"}}
	if !reflect.DeepEqual(r.Skipped, wantSkipped) {
		t.Errorf("skipped %+v", r.Skipped)
	}
	if !hasWarning(r, `layer "shade": blend mode multiply`) || !hasWarning(r, `"shade": pixels outside`) {
		t.Errorf("warnings %q", r.Warnings)
	}
	if r.Layers != 6 {
		t.Errorf("read %d layers", r.Layers)
	}
}

func TestMapFlattenHidden(t *testing.T) {
	doc := decodePSD(t, character())
	r, err := layersprite.Map(doc, layersprite.Options{Groups: layersprite.GroupsFlatten, Hidden: layersprite.HiddenKeep})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(r); !reflect.DeepEqual(got, []string{"body", "手", "sketch", "shade"}) {
		t.Fatalf("sprites %v", got)
	}
	hand, sketch := r.Sprites[1], r.Sprites[2]
	if hand.Layer != "arm/手" || hand.Part != "手" || hand.Image.NRGBAAt(7, 4).A != uint8((160*200+127)/255) {
		t.Errorf("hand %+v", hand)
	}
	// The kept hidden sketch carries its opacity times its group's.
	op := (128*200 + 127) / 255
	if rect(sketch) != image.Rect(0, 0, 12, 10) || int(sketch.Image.NRGBAAt(0, 0).A) != (255*op+127)/255 {
		t.Errorf("sketch %v alpha %d", rect(sketch), sketch.Image.NRGBAAt(0, 0).A)
	}
}

func TestMapSkinsAndTags(t *testing.T) {
	px := func(c color.NRGBA) *image.NRGBA { return box(2, 2, c) }
	f := psdtest.File{Width: 8, Height: 8}
	f.Layers = append(f.Layers, psdtest.Layer{Name: "shadow", Top: 6, Image: box(8, 2, blue), Opacity: 255})
	f.Layers = append(f.Layers, psdtest.Group("red", false, 255,
		psdtest.Layer{Name: "body", Top: 2, Image: px(red), Opacity: 255},
		psdtest.Layer{Name: "head", Image: px(red), Opacity: 255},
	)...)
	f.Layers = append(f.Layers, psdtest.Group("blue", true, 255,
		psdtest.Layer{Name: "body", Top: 2, Left: 4, Image: px(blue), Opacity: 255},
		psdtest.Layer{Name: "head", Left: 4, Image: px(blue), Opacity: 255},
	)...)
	f.Layers = append(f.Layers, psdtest.Group("face [merge]", false, 255,
		psdtest.Layer{Name: "eye [bone]", Left: 1, Top: 1, Image: box(1, 1, green), Opacity: 255},
		psdtest.Layer{Name: "mouth", Left: 3, Top: 1, Image: box(1, 1, red), Opacity: 255},
	)...)
	doc := decodePSD(t, f)
	r, err := layersprite.Map(doc, layersprite.Options{Groups: layersprite.GroupsSkins, Hidden: layersprite.HiddenKeep})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(r); !reflect.DeepEqual(got, []string{"shadow", "red/body", "red/head", "blue/body", "blue/head", "face"}) {
		t.Fatalf("sprites %v", got)
	}
	if s := r.Sprites[3]; s.Skin != "blue" || s.Part != "body" || s.Layer != "blue/body" {
		t.Errorf("blue body %+v", s)
	}
	if face := r.Sprites[5]; face.Merged != 2 || rect(face) != image.Rect(1, 1, 4, 2) || face.Skin != "" {
		t.Errorf("face %+v", face)
	}
	if !hasWarning(r, "tag [bone] is not supported") {
		t.Errorf("warnings %q", r.Warnings)
	}
	// kiln rig2d takes the parts outside skins and the topmost skin's, named without the skin.
	var parts []string
	for _, p := range r.RigParts() {
		parts = append(parts, p.Name)
	}
	if !reflect.DeepEqual(parts, []string{"shadow", "body", "head", "face"}) || r.RigParts()[1].Skin != "blue" {
		t.Fatalf("rig parts %v", parts)
	}

	// [skin] makes a group a skin in parts mode too; hidden ones are skipped.
	f.Layers[4].Name = "red [skin]" // the red group's record, above its divider and two layers
	r, err = layersprite.Map(decodePSD(t, f), layersprite.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if got := names(r); !reflect.DeepEqual(got, []string{"shadow", "red/body", "red/head", "face"}) {
		t.Fatalf("parts with a [skin] group: %v", got)
	}
}

// TestMapDuplicateNames names a layer whose name is taken by its group path.
func TestMapDuplicateNames(t *testing.T) {
	f := psdtest.File{Width: 4, Height: 4}
	for _, g := range []string{"left", "right"} {
		f.Layers = append(f.Layers, psdtest.Group(g, false, 255, psdtest.Layer{Name: "eye", Image: box(1, 1, red), Opacity: 255})...)
	}
	f.Layers = append(f.Layers, psdtest.Layer{Name: "right_eye", Image: box(1, 1, red), Opacity: 255})
	r, err := layersprite.Map(decodePSD(t, f), layersprite.Options{Groups: layersprite.GroupsFlatten, Hidden: layersprite.HiddenSkip})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(r); !reflect.DeepEqual(got, []string{"eye", "right_eye", "right_eye_2"}) {
		t.Fatalf("sprites %v", got)
	}
}

func TestMapComposite(t *testing.T) {
	flat := box(3, 2, red)
	doc := decodePSD(t, psdtest.File{Width: 3, Height: 2, Composite: flat, NoLayerSection: true})
	r, err := layersprite.Map(doc, layersprite.Options{Groups: layersprite.GroupsParts, Hidden: layersprite.HiddenSkip, Name: "flat"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Sprites) != 1 || r.Sprites[0].Name != "flat" || rect(r.Sprites[0]) != image.Rect(0, 0, 3, 2) || r.Sprites[0].Image.NRGBAAt(2, 1) != red {
		t.Fatalf("sprites %+v", r.Sprites)
	}
}

func TestMapErrors(t *testing.T) {
	doc := decodePSD(t, psdtest.File{Width: 2, Height: 2, Layers: []psdtest.Layer{{Name: "off", Image: box(2, 2, red), Opacity: 255, Hidden: true}}})
	if _, err := layersprite.Map(doc, layersprite.DefaultOptions()); err == nil {
		t.Error("a document of hidden layers mapped")
	}
	if _, err := layersprite.Map(doc, layersprite.Options{Groups: "folders", Hidden: "skip"}); err == nil || !strings.Contains(err.Error(), "-groups") {
		t.Errorf("bad -groups: %v", err)
	}
}

// TestMapORA maps an OpenRaster stack: stacks are groups, listed top to bottom in the file and drawn bottom to top.
func TestMapORA(t *testing.T) {
	data, err := oratest.Encode(8, 6, []oratest.Node{
		{Name: "hat", X: 2, Image: framed(4, 3, 1, red)},
		{Name: "arm", Stack: true, X: 4, Y: 2, Opacity: 0.5, Children: []oratest.Node{
			{Name: "hand", Image: box(1, 1, blue)},
			{Name: "sleeve", Image: box(2, 2, red), Op: "svg:screen"},
		}},
		{Name: "ghost", Image: box(8, 6, blue), Hidden: true},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	f, err := ora.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	r, err := layersprite.Map(layersprite.FromORA(f), layersprite.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if got := names(r); !reflect.DeepEqual(got, []string{"arm", "hat"}) {
		t.Fatalf("sprites %v", got)
	}
	arm, hat := r.Sprites[0], r.Sprites[1]
	if rect(hat) != image.Rect(3, 1, 5, 2) || rect(arm) != image.Rect(4, 2, 6, 4) || arm.Merged != 2 {
		t.Errorf("hat %v arm %v merged %d", rect(hat), rect(arm), arm.Merged)
	}
	// The hand lies over the sleeve at (4, 2); the stack's half opacity applies to the merged pixels.
	if got := arm.Image.NRGBAAt(4, 2); got != (color.NRGBA{0, 0, 200, 128}) {
		t.Errorf("hand pixel %v", got)
	}
	if got := arm.Image.NRGBAAt(5, 3); got != (color.NRGBA{200, 20, 30, 128}) {
		t.Errorf("sleeve pixel %v", got)
	}
	if !hasWarning(r, `"arm/sleeve": blend mode screen`) || !reflect.DeepEqual(r.Skipped, []layersprite.Skipped{{Layer: "ghost", Reason: "hidden"}}) {
		t.Errorf("warnings %q skipped %+v", r.Warnings, r.Skipped)
	}
}

// TestMergeOver composites non-premultiplied pixels: half-transparent red over opaque blue mixes them evenly, and over nothing keeps its colour.
func TestMergeOver(t *testing.T) {
	f := psdtest.File{Width: 2, Height: 1}
	f.Layers = psdtest.Group("g", false, 255,
		psdtest.Layer{Name: "under", Image: box(1, 1, color.NRGBA{0, 0, 200, 255}), Opacity: 255},
		psdtest.Layer{Name: "over", Image: box(2, 1, color.NRGBA{200, 0, 0, 128}), Opacity: 255},
	)
	r, err := layersprite.Map(decodePSD(t, f), layersprite.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	g := r.Sprites[0].Image
	if got := g.NRGBAAt(0, 0); got != (color.NRGBA{100, 0, 100, 255}) {
		t.Errorf("over blue %v", got)
	}
	if got := g.NRGBAAt(1, 0); got != (color.NRGBA{200, 0, 0, 128}) {
		t.Errorf("over nothing %v", got)
	}
}

// TestSkeleton rigs a document's parts with the skeleton layout: a bone per part from its centre, which kiln rig2d builds.
func TestSkeleton(t *testing.T) {
	r, err := layersprite.Map(decodePSD(t, character()), layersprite.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	sk := r.Skeleton()
	var bones []string
	for _, b := range sk.Bones {
		bones = append(bones, b.Name)
	}
	if !reflect.DeepEqual(bones, []string{"root", "body", "arm", "shade"}) {
		t.Fatalf("bones %v", bones)
	}
	if b := sk.Bones[1]; b.Head != [2]float64{5, 5} || b.Tail != [2]float64{5, 2} || b.Parent != "root" {
		t.Errorf("body bone %+v", b)
	}
	if p := sk.Parts["arm"]; !reflect.DeepEqual(p.Bones, []string{"arm"}) || p.Bone != "arm" {
		t.Errorf("arm part %+v", p)
	}
	data, err := sk.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := rig2d.ParseSkeleton(data)
	if err != nil {
		t.Fatal(err)
	}
	rig, err := rig2d.Build(r.Parts(), parsed, rig2d.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if rig.Width != 12 || rig.Height != 10 || len(rig.Bones) != 4 {
		t.Fatalf("rig %dx%d, %d bones", rig.Width, rig.Height, len(rig.Bones))
	}
}
