package mediastoreart

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/cursorset"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaappicon"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// communityWant is the Steamworks table each Community spec is held to: size, format, transparency and the page it comes from.
type communityWant struct {
	w, h        int
	format      string
	transparent bool
	doc         string
}

func wantCommunity(key string) (communityWant, bool) {
	name := strings.TrimPrefix(key, SteamCommunity+".")
	switch {
	case name == "app_icon":
		return communityWant{184, 184, FormatJPG, false, DocSteamIcons}, true
	case name == "shortcut_icon":
		return communityWant{256, 256, FormatICO, true, DocSteamIcons}, true
	case name == "card_logo":
		return communityWant{206, 44, FormatPNG, true, DocSteamCommunityItems}, true
	case strings.HasPrefix(name, "card_") && strings.HasSuffix(name, "_small"):
		return communityWant{206, 184, FormatPNG, false, DocSteamCommunityItems}, true
	case strings.HasPrefix(name, "card_") && strings.HasSuffix(name, "_large"), strings.HasPrefix(name, "profile_background_"):
		return communityWant{1920, 1080, FormatJPG, false, DocSteamCommunityItems}, true
	case strings.HasPrefix(name, "emoticon_") && strings.HasSuffix(name, "_small"):
		return communityWant{18, 18, FormatPNG, true, DocSteamCommunityItems}, true
	case strings.HasPrefix(name, "emoticon_") && strings.HasSuffix(name, "_large"):
		return communityWant{54, 54, FormatPNG, true, DocSteamCommunityItems}, true
	case strings.HasPrefix(name, "badge_"):
		return communityWant{80, 80, FormatPNG, true, DocSteamCommunityItems}, true
	}
	return communityWant{}, false
}

// TestCommunitySpecs holds every Steam Community spec to Steamworks' size, format and transparency, counts its cards, emoticons, backgrounds and badges, and keeps its boxes inside its safe area.
func TestCommunitySpecs(t *testing.T) {
	for _, bad := range []int{MinCards - 1, MaxCards + 1, 0} {
		if _, err := CommunitySpecs(bad); err == nil {
			t.Errorf("%d cards accepted", bad)
		}
	}
	for _, cards := range []int{MinCards, 9, MaxCards} {
		specs, err := CommunitySpecs(cards)
		if err != nil {
			t.Fatal(err)
		}
		count := map[string]int{}
		keys := map[string]bool{}
		for _, sp := range specs {
			w, ok := wantCommunity(sp.Key)
			if !ok {
				t.Fatalf("unexpected spec %s", sp.Key)
			}
			if sp.W != w.w || sp.H != w.h || sp.format() != w.format || sp.Transparent != w.transparent || sp.Doc != w.doc {
				t.Errorf("%s: %dx%d %s transparent=%v %s, want %+v", sp.Key, sp.W, sp.H, sp.format(), sp.Transparent, sp.Doc, w)
			}
			if sp.Store != SteamCommunity || !strings.HasPrefix(sp.File, SteamCommunity+"/") || path.Ext(sp.File) != "."+w.format || keys[sp.Key] {
				t.Errorf("%s: store %q file %q", sp.Key, sp.Store, sp.File)
			}
			keys[sp.Key] = true
			if sp.format() == FormatJPG && (!sp.Opaque || (sp.W == 1920 && sp.MaxBytes != 350_000)) {
				t.Errorf("%s: a JPEG must be opaque, and Steam caps 1920x1080 ones at 350 KB: %d", sp.Key, sp.MaxBytes)
			}
			safe := sp.Safe.Px(sp.W, sp.H)
			for name, r := range map[string]Rect{"subject": sp.Subject, "logo": sp.Logo} {
				if !r.Empty() && !r.Px(sp.W, sp.H).In(safe) {
					t.Errorf("%s: %s box leaves the safe area", sp.Key, name)
				}
			}
			name := strings.TrimPrefix(sp.Key, SteamCommunity+".")
			kind := strings.TrimRight(strings.SplitN(name, "_", 2)[0], "0123456789")
			count[kind+"/"+path.Ext(sp.File)]++
			var n int
			if _, err := fmt.Sscanf(strings.TrimLeft(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(name, "card_"), "emoticon_"), "profile_background_"), "0"), "%d", &n); err == nil && n > 0 && sp.View != n-1 {
				t.Errorf("%s is from view %d, want %d", sp.Key, sp.View, n-1)
			}
		}
		want := map[string]int{"app/.jpg": 1, "shortcut/.ico": 1, "card/.png": 1 + cards, "card/.jpg": cards, "profile/.jpg": ProfileBackgrounds, "emoticon/.png": 2 * Emoticons, "badge/.png": BadgeFoil}
		for k, n := range want {
			if count[k] != n {
				t.Errorf("%d cards: %d %s, want %d (%v)", cards, count[k], k, n, count)
			}
		}
		if Views(specs) != cards {
			t.Errorf("%d cards use %d views", cards, Views(specs))
		}
		if plans := PlanRenders(specs, 0.1, DefaultMaxPixels); len(plans) != 2*cards || plans[len(plans)-1].View != cards-1 {
			t.Errorf("%d cards: plans %+v", cards, plans)
		}
	}
	if ViewYaw(30, 0, 5) != 30 || ViewYaw(30, 2, 5) != 30+144 || ViewYaw(30, 3, 1) != 30 {
		t.Error("views do not turn evenly from -yaw")
	}
}

func buildCommunity(t *testing.T, cards int) []Asset {
	t.Helper()
	specs, err := CommunitySpecs(cards)
	if err != nil {
		t.Fatal(err)
	}
	bg := mediaappicon.Background{Kind: mediaappicon.Gradient, Top: color.RGBA{40, 50, 70, 255}, Bottom: color.RGBA{10, 12, 20, 255}}
	assets, err := Build(Inputs{Art: testArt(specs, false), Background: bg, Logo: testLogo(t), LogoShadow: true}, specs)
	if err != nil {
		t.Fatal(err)
	}
	if err := Encode(assets); err != nil {
		t.Fatal(err)
	}
	return assets
}

// TestCommunityBuild lays Steam's Community items out and encodes them: each file decodes at its spec's size and format, JPEGs stay under Steam's cap, the shortcut icon holds 256 down to 16, emoticons and badges are transparent around an opaque subject, profile backgrounds fade to black, badges differ level by level, cards differ view by view, and nothing warns.
func TestCommunityBuild(t *testing.T) {
	assets := buildCommunity(t, 6)
	byKey := map[string]Asset{}
	for _, as := range assets {
		sp := as.Spec
		byKey[strings.TrimPrefix(sp.Key, SteamCommunity+".")] = as
		var b image.Rectangle
		switch sp.format() {
		case FormatPNG:
			img, err := png.Decode(bytes.NewReader(as.Data))
			if err != nil {
				t.Fatalf("%s: %v", sp.Key, err)
			}
			b = img.Bounds()
		case FormatJPG:
			img, err := jpeg.Decode(bytes.NewReader(as.Data))
			if err != nil {
				t.Fatalf("%s: %v", sp.Key, err)
			}
			b = img.Bounds()
			if sp.MaxBytes > 0 && len(as.Data) > sp.MaxBytes {
				t.Errorf("%s is %d bytes", sp.Key, len(as.Data))
			}
		case FormatICO:
			entries, err := cursorset.ParseICO(as.Data)
			if err != nil {
				t.Fatalf("%s: %v", sp.Key, err)
			}
			for i, e := range entries {
				if e.Width != ICOSizes[i] || e.Height != ICOSizes[i] || e.Hotspot != image.Pt(1, 32) || !e.MaskOK {
					t.Errorf("%s entry %d: %dx%d planes/bits %v mask %v", sp.Key, i, e.Width, e.Height, e.Hotspot, e.MaskOK)
				}
			}
			if len(entries) != len(ICOSizes) || entries[0].Image.NRGBAAt(0, 0).A != 0 {
				t.Errorf("%s: %d entries, corner %v", sp.Key, len(entries), entries[0].Image.NRGBAAt(0, 0))
			}
			b = image.Rect(0, 0, entries[0].Width, entries[0].Height)
		}
		if b != image.Rect(0, 0, sp.W, sp.H) {
			t.Errorf("%s decodes at %v, want %dx%d", sp.Key, b, sp.W, sp.H)
		}
		if sp.Transparent && sp.Aspect != "" {
			if as.Img.Pix[3] != 0 || as.SubjectRect.Empty() || as.Img.Pix[as.Img.PixOffset(sp.W/2, sp.H/2)+3] != 255 {
				t.Errorf("%s: corner alpha %d, centre alpha %d, subject %v", sp.Key, as.Img.Pix[3], as.Img.Pix[as.Img.PixOffset(sp.W/2, sp.H/2)+3], as.SubjectRect)
			}
		}
		if sp.Fade && edgeMax(as.Img) != 0 {
			t.Errorf("%s: an edge pixel reaches %d", sp.Key, edgeMax(as.Img))
		}
	}
	if e := byKey["emoticon_1_small"]; e.SubjectRect.Dx() < 14 && e.SubjectRect.Dy() < 14 {
		t.Errorf("the small emoticon's subject %v is not cropped tight", e.SubjectRect)
	}
	transparentOutside(t, byKey["card_logo"])
	var badges []Asset
	for lv := 1; lv <= BadgeLevels; lv++ {
		badges = append(badges, byKey[fmt.Sprintf("badge_level_%d", lv)])
	}
	badges = append(badges, byKey["badge_foil"])
	for i, a := range badges {
		if a.Spec.Badge != i+1 {
			t.Fatalf("badge %d is level %d", i, a.Spec.Badge)
		}
		for _, b := range badges[:i] {
			if differ := pixelsDiffer(a.Img, b.Img); differ < 200 {
				t.Errorf("%s and %s differ in %d pixels", a.Spec.Field, b.Spec.Field, differ)
			}
		}
	}
	if bytes.Equal(byKey["card_01_small"].Img.Pix, byKey["card_02_small"].Img.Pix) {
		t.Error("cards 1 and 2 are the same picture")
	}
	if ds := Validate(assets); len(ds) != 0 {
		t.Errorf("warnings %v", ds)
	}
}

func pixelsDiffer(a, b *image.RGBA) int {
	n := 0
	for i := 0; i < len(a.Pix); i += 4 {
		if !bytes.Equal(a.Pix[i:i+4], b.Pix[i:i+4]) {
			n++
		}
	}
	return n
}

// TestCommunityWarnings fires each Steam Community rule on an asset that breaks it.
func TestCommunityWarnings(t *testing.T) {
	assets := buildCommunity(t, MinCards)
	byKey := func(name string) Asset {
		for _, as := range assets {
			if as.Spec.Key == SteamCommunity+"."+name {
				as.Img = image.NewRGBA(as.Img.Rect)
				return as
			}
		}
		t.Fatalf("no %s", name)
		return Asset{}
	}
	fill := func(img *image.RGBA, r image.Rectangle, c color.RGBA) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				img.SetRGBA(x, y, c)
			}
		}
	}
	thin := byKey("emoticon_1_small")
	fill(thin.Img, image.Rect(8, 2, 10, 16), color.RGBA{230, 230, 230, 255})
	thin.SubjectRect = image.Rect(8, 2, 10, 16)
	dark := byKey("emoticon_2_small")
	fill(dark.Img, image.Rect(2, 2, 16, 16), color.RGBA{30, 28, 30, 255})
	dark.SubjectRect = image.Rect(2, 2, 16, 16)
	solid := byKey("emoticon_3_large")
	fill(solid.Img, solid.Img.Rect, color.RGBA{200, 100, 50, 255})
	solid.SubjectRect = solid.Img.Rect
	white := byKey("card_logo")
	fill(white.Img, image.Rect(0, 10, 206, 34), color.RGBA{255, 255, 255, 255})
	white.LogoRect = image.Rect(0, 10, 206, 34)
	bright := byKey("profile_background_1")
	fill(bright.Img, bright.Img.Rect, color.RGBA{240, 240, 230, 255})
	big := byKey("card_02_large")
	big.Data = make([]byte, MaxJPEGBytes+1)
	b1, b2 := byKey("badge_level_1"), byKey("badge_level_2")

	for _, w := range []struct {
		as   []Asset
		key  string
		text string
	}{
		{[]Asset{thin}, "emoticon_1_small", "a subject this thin does not read"},
		{[]Asset{dark}, "emoticon_2_small", "differs from Steam's #1B1B1B emoticon backdrop"},
		{[]Asset{solid}, "emoticon_3_large", "must have a transparent background"},
		{[]Asset{white}, "card_logo", "on white it differs by only"},
		{[]Asset{bright}, "profile_background_1", "must fade to black"},
		{[]Asset{bright}, "profile_background_1", "no bright imagery"},
		{[]Asset{big}, "card_02_large", "it must be smaller than 350000"},
		{[]Asset{b1, b2}, "badge_level_2", "looks the same as the Badge Level 1"},
	} {
		found := false
		for _, m := range codes(Validate(w.as))[SteamCommunity+"."+w.key] {
			found = found || (strings.HasPrefix(m, diag.CodeStoreArtRule+": ") && strings.Contains(m, w.text))
		}
		if !found {
			t.Errorf("%s: no warning %q in %v", w.key, w.text, Validate(w.as))
		}
	}
}

// TestCommunityDeterministic lays out and encodes the same inputs to the same bytes.
func TestCommunityDeterministic(t *testing.T) {
	a, b := buildCommunity(t, MinCards), buildCommunity(t, MinCards)
	for i := range a {
		if !bytes.Equal(a[i].Data, b[i].Data) {
			t.Errorf("%s differs between runs", a[i].Spec.Key)
		}
	}
	if !bytes.Equal(PreviewSheet(a).Pix, PreviewSheet(b).Pix) {
		t.Error("the preview sheet differs between runs")
	}
}

// TestBadgesGolden holds the look of the five badge levels and the foil badge, three to a row, at 54x36.
func TestBadgesGolden(t *testing.T) {
	sheet := image.NewRGBA(image.Rect(0, 0, 240, 160))
	for _, as := range buildCommunity(t, MinCards) {
		if lv := as.Spec.Badge; lv > 0 {
			at := image.Pt(80*((lv-1)%3), 80*((lv-1)/3))
			mediatexdelight.CompositeOver(sheet, translate(as.Img, at, sheet.Rect))
		}
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "badges.png"), mediatexdelight.Resize(sheet, 54, 36), gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.01})
}

// translate places img at at on a transparent canvas the size of r.
func translate(img *image.RGBA, at image.Point, r image.Rectangle) *image.RGBA {
	out := image.NewRGBA(r)
	for y := range img.Rect.Dy() {
		copy(out.Pix[out.PixOffset(at.X, at.Y+y):out.PixOffset(at.X+img.Rect.Dx(), at.Y+y)], img.Pix[img.PixOffset(0, y):img.PixOffset(img.Rect.Dx(), y)])
	}
	return out
}
