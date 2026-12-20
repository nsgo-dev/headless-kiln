package mediastoreart

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaappicon"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"golang.org/x/image/font/gofont/gobold"
)

// TestSpecSizes holds every asset to the size its store documents and keeps each layout box inside its safe area.
func TestSpecSizes(t *testing.T) {
	want := map[string][2]int{
		"steam.header_capsule":   {920, 430},
		"steam.small_capsule":    {462, 174},
		"steam.main_capsule":     {1232, 706},
		"steam.vertical_capsule": {748, 896},
		"steam.page_background":  {1438, 810},
		"steam.library_capsule":  {600, 900},
		"steam.library_hero":     {3840, 1240},
		"steam.library_logo":     {1280, 720},
		"itch.cover":             {630, 500},
		"play.feature_graphic":   {1024, 500},
	}
	if len(Specs) != len(want) {
		t.Fatalf("%d specs, want %d", len(Specs), len(want))
	}
	for _, sp := range Specs {
		if got := [2]int{sp.W, sp.H}; got != want[sp.Key] {
			t.Errorf("%s is %v, want %v", sp.Key, got, want[sp.Key])
		}
		if !strings.HasPrefix(sp.Key, sp.Store+".") || !strings.HasPrefix(sp.File, sp.Store+"/") {
			t.Errorf("%s: key %q and file %q must start with the store", sp.Key, sp.Key, sp.File)
		}
		safe := sp.Safe.Px(sp.W, sp.H)
		for name, r := range map[string]Rect{"subject": sp.Subject, "logo": sp.Logo} {
			if !r.Empty() && !r.Px(sp.W, sp.H).In(safe) {
				t.Errorf("%s: %s box %v leaves the safe area %v", sp.Key, name, r.Px(sp.W, sp.H), safe)
			}
		}
		if sp.Aspect == "" != sp.Subject.Empty() {
			t.Errorf("%s: aspect %q with subject box %v", sp.Key, sp.Aspect, sp.Subject)
		}
	}
	hero := Specs[6]
	if got := hero.Safe.Px(hero.W, hero.H); got != image.Rect(1490, 430, 2350, 810) {
		t.Errorf("library hero safe area is %v, want Steam's centred 860x380", got)
	}
}

func TestParseStores(t *testing.T) {
	specs, err := ParseStores(" play , steam", DefaultCards)
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 9 || specs[0].Key != "steam.header_capsule" || specs[8].Key != "play.feature_graphic" {
		t.Errorf("got %d specs from %q to %q", len(specs), specs[0].Key, specs[len(specs)-1].Key)
	}
	for _, bad := range []string{"", "steam,epic", ","} {
		if _, err := ParseStores(bad, DefaultCards); err == nil {
			t.Errorf("ParseStores(%q) accepted", bad)
		}
	}
	all, err := ParseStores("play,itch,steam-community,steam", 7)
	if err != nil {
		t.Fatal(err)
	}
	cs, _ := CommunitySpecs(7)
	if len(all) != len(Specs)+len(cs) || all[8].Store != SteamCommunity || all[len(all)-1].Key != "play.feature_graphic" {
		t.Errorf("all stores: %d specs, the ninth from %q", len(all), all[8].Store)
	}
	if _, err := ParseStores("steam-community", MaxCards+1); err == nil {
		t.Error("16 cards accepted")
	}
	if _, err := ParseStores("steam", MaxCards+1); err != nil {
		t.Errorf("the card count matters only with steam-community: %v", err)
	}
}

// TestPlanRenders sizes one render per aspect, shaped like its widest-reaching asset and within the pixel budget.
func TestPlanRenders(t *testing.T) {
	plans := PlanRenders(Specs, 1, DefaultMaxPixels)
	if len(plans) != 3 || plans[0].View != 0 || plans[0].Aspect != Wide || plans[1].Aspect != Tall || plans[2].Aspect != Square {
		t.Fatalf("plans %+v", plans)
	}
	for _, p := range plans {
		if p.W*p.H > DefaultMaxPixels+p.W+p.H || p.Diameter <= 0 || p.Diameter > float64(min(p.W, p.H)) {
			t.Errorf("plan %+v", p)
		}
	}
	if plans[0].W <= 2*plans[0].H || plans[1].W >= plans[1].H {
		t.Errorf("wide %dx%d and tall %dx%d renders have the wrong shape", plans[0].W, plans[0].H, plans[1].W, plans[1].H)
	}
	small := PlanRenders(Specs[8:9], 0.1, DefaultMaxPixels)
	if len(small) != 1 || small[0].Aspect != Square || small[0].W > 120 {
		t.Errorf("itch plan at 0.1: %+v", small)
	}
}

// testArt is key art of a disc the size of the plan's bounding sphere's inscribed square, over a gradient scene when scene is set; each view shades the disc a little differently.
func testArt(specs []Spec, scene bool) map[ArtKey]*KeyArt {
	art := map[ArtKey]*KeyArt{}
	for _, p := range PlanRenders(specs, 0.25, DefaultMaxPixels) {
		ka := &KeyArt{Plan: p, Subject: image.NewRGBA(image.Rect(0, 0, p.W, p.H))}
		if scene {
			ka.Scene = image.NewRGBA(ka.Subject.Rect)
		}
		cx, cy, r := float64(p.W)/2, float64(p.H)/2, p.Diameter*0.35
		for y := range p.H {
			for x := range p.W {
				o := ka.Subject.PixOffset(x, y)
				if scene {
					v := uint8(40 + 150*y/p.H)
					copy(ka.Scene.Pix[o:o+4], []uint8{v / 2, v, 255 - v, 255})
				}
				dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
				if math.Abs(dx) <= r*0.6 && math.Abs(dy) <= r {
					c := []uint8{220, uint8(80 + int(60*dy/r)), uint8(40 + 20*p.View), 255}
					copy(ka.Subject.Pix[o:o+4], c)
					if scene {
						copy(ka.Scene.Pix[o:o+4], c)
					}
				}
			}
		}
		art[p.Key()] = ka
	}
	return art
}

func testLogo(t *testing.T) *image.RGBA {
	t.Helper()
	logo, err := TitleLogo("Kiln Quest", gobold.TTF, color.RGBA{255, 255, 255, 255}, color.RGBA{20, 24, 31, 255})
	if err != nil {
		t.Fatal(err)
	}
	return logo
}

// TestBuildLayout lays every asset out at its exact size with the logo and subject inside each safe area, no logo on the library hero, a transparent library logo spanning its width or height, an opaque feature graphic, and no warning.
func TestBuildLayout(t *testing.T) {
	logo := testLogo(t)
	for _, scene := range []bool{false, true} {
		assets, err := Build(Inputs{Art: testArt(Specs, scene), Background: mediaappicon.Background{Kind: mediaappicon.Solid, Top: color.RGBA{30, 60, 90, 255}, Bottom: color.RGBA{30, 60, 90, 255}}, Logo: logo, LogoShadow: true}, Specs)
		if err != nil {
			t.Fatal(err)
		}
		if len(assets) != len(Specs) {
			t.Fatalf("%d assets", len(assets))
		}
		for _, as := range assets {
			sp := as.Spec
			if as.Img.Rect != image.Rect(0, 0, sp.W, sp.H) {
				t.Errorf("%s is %v, want %dx%d", sp.Key, as.Img.Rect, sp.W, sp.H)
			}
			safe := sp.Safe.Px(sp.W, sp.H)
			if !as.LogoRect.In(safe) || !as.SubjectRect.In(safe) {
				t.Errorf("%s: logo %v or subject %v leaves the safe area %v", sp.Key, as.LogoRect, as.SubjectRect, safe)
			}
			if sp.Aspect != "" {
				if as.SubjectRect.Empty() {
					t.Errorf("%s shows no subject", sp.Key)
				}
				box := sp.Subject.Px(sp.W, sp.H)
				if !as.SubjectRect.In(box) || (as.SubjectRect.Dx() < box.Dx()*9/10 && as.SubjectRect.Dy() < box.Dy()*9/10) {
					t.Errorf("%s: subject %v does not fill its box %v", sp.Key, as.SubjectRect, box)
				}
			}
			switch sp.LogoRule {
			case LogoForbidden:
				if !as.LogoRect.Empty() {
					t.Errorf("%s has a logo at %v", sp.Key, as.LogoRect)
				}
			case LogoRequired, LogoOnly:
				if as.LogoRect.Empty() {
					t.Errorf("%s has no logo", sp.Key)
				}
			}
			if sp.Opaque && hasAlpha(as) {
				t.Errorf("%s has alpha", sp.Key)
			}
			if sp.Transparent {
				transparentOutside(t, as)
			}
		}
		if ds := Validate(assets); len(ds) != 0 {
			t.Errorf("scene=%v: warnings %v", scene, ds)
		}
	}
}

// transparentOutside checks that the library logo is fully transparent outside the logo and spans the canvas's width or height.
func transparentOutside(t *testing.T, as Asset) {
	t.Helper()
	r := as.LogoRect
	if r.Dx() != as.Spec.W && r.Dy() != as.Spec.H {
		t.Errorf("%s: logo %v spans neither the width nor the height", as.Spec.Key, r)
	}
	for y := range as.Spec.H {
		for x := range as.Spec.W {
			if !image.Pt(x, y).In(r) && as.Img.Pix[as.Img.PixOffset(x, y)+3] != 0 {
				t.Fatalf("%s: pixel (%d,%d) outside the logo has alpha %d", as.Spec.Key, x, y, as.Img.Pix[as.Img.PixOffset(x, y)+3])
			}
		}
	}
	if opaqueCorners(as) {
		t.Errorf("%s: a text logo has opaque corners", as.Spec.Key)
	}
}

func codes(ds []diag.Diagnostic) map[string][]string {
	out := map[string][]string{}
	for _, d := range ds {
		if d.Severity != diag.Warning || d.Stage != diag.StageExport {
			panic(d.String())
		}
		out[d.Field] = append(out[d.Field], d.Code+": "+d.Message)
	}
	return out
}

// TestValidateWarnings fires each store rule warning on an asset that breaks it.
func TestValidateWarnings(t *testing.T) {
	assets, err := Build(Inputs{Art: testArt(Specs, true)}, Specs)
	if err != nil {
		t.Fatal(err)
	}
	got := codes(Validate(assets))
	for _, key := range []string{"steam.header_capsule", "steam.small_capsule", "steam.main_capsule", "steam.vertical_capsule", "steam.library_capsule", "steam.library_logo"} {
		if len(got[key]) != 1 || !strings.HasPrefix(got[key][0], diag.CodeStoreArtRule+": ") {
			t.Errorf("without a logo, %s warns %v", key, got[key])
		}
	}
	if len(got) != 6 {
		t.Errorf("without a logo: %v", got)
	}
	if !strings.Contains(got["steam.header_capsule"][0], "a logo layer is required on the Steam Header Capsule") {
		t.Errorf("message %q", got["steam.header_capsule"][0])
	}

	byKey := func(key string) Asset {
		for _, as := range assets {
			if as.Spec.Key == key {
				return as
			}
		}
		t.Fatalf("no %s", key)
		return Asset{}
	}
	hero := byKey("steam.library_hero")
	hero.LogoRect = image.Rect(100, 100, 400, 200)
	hero.SubjectRect = image.Rect(1400, 400, 2000, 700)
	opaqueLogo := byKey("steam.library_logo")
	opaqueLogo.Img = image.NewRGBA(opaqueLogo.Img.Rect)
	opaqueLogo.LogoRect = image.Rect(0, 100, 1280, 600)
	for i := range opaqueLogo.Img.Pix {
		opaqueLogo.Img.Pix[i] = 255
	}
	short := byKey("steam.library_logo")
	short.Img = image.NewRGBA(short.Img.Rect)
	short.LogoRect = image.Rect(100, 100, 1100, 600)
	play := byKey("play.feature_graphic")
	play.Img = image.NewRGBA(play.Img.Rect)
	small := byKey("steam.small_capsule")
	small.LogoRect = image.Rect(150, 60, 300, 100)

	want := []struct {
		as   Asset
		code string
		text string
	}{
		{hero, diag.CodeStoreArtRule, "the Steam Library Hero must not contain the logo or any text"},
		{hero, diag.CodeStoreArtSafeArea, "the subject at (1400,400)-(2000,700) leaves the Steam Library Hero's safe area"},
		{opaqueLogo, diag.CodeStoreArtRule, "must have a transparent background"},
		{short, diag.CodeStoreArtSafeArea, "it should be 1280 px wide or 720 px tall"},
		{play, diag.CodeStoreArtRule, "the Google Play Feature graphic must have no alpha channel"},
		{small, diag.CodeStoreArtSafeArea, "it should nearly fill it"},
	}
	for _, w := range want {
		found := false
		for _, m := range codes(Validate([]Asset{w.as}))[w.as.Spec.Key] {
			found = found || (strings.HasPrefix(m, w.code+": ") && strings.Contains(m, w.text))
		}
		if !found {
			t.Errorf("%s: no %s warning %q in %v", w.as.Spec.Key, w.code, w.text, Validate([]Asset{w.as}))
		}
	}
	outside := byKey("itch.cover")
	outside.LogoRect = image.Rect(0, 0, 50, 50)
	if m := codes(Validate([]Asset{outside}))["itch.cover"]; len(m) != 1 || !strings.Contains(m[0], "the logo at (0,0)-(50,50) leaves") {
		t.Errorf("logo outside the safe area: %v", m)
	}
}

// TestBuildDeterministic lays the same inputs out to the same pixels, and the same preview sheet.
func TestBuildDeterministic(t *testing.T) {
	logo := testLogo(t)
	run := func() ([]Asset, *image.RGBA) {
		assets, err := Build(Inputs{Art: testArt(Specs, true), Logo: logo, LogoShadow: true}, Specs)
		if err != nil {
			t.Fatal(err)
		}
		return assets, PreviewSheet(assets)
	}
	a, sa := run()
	b, sb := run()
	for i := range a {
		if !bytes.Equal(a[i].Img.Pix, b[i].Img.Pix) {
			t.Errorf("%s differs between runs", a[i].Spec.Key)
		}
	}
	if !bytes.Equal(sa.Pix, sb.Pix) || sa.Rect.Dx() != sheetWidth {
		t.Errorf("preview sheet differs or is %v", sa.Rect)
	}
}

// TestLogoInputs trims a logo's transparent margin and keeps an opaque image whole.
func TestLogoInputs(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 40, 30))
	for y := 10; y < 20; y++ {
		for x := 5; x < 35; x++ {
			src.SetNRGBA(x, y, color.NRGBA{200, 10, 10, 255})
		}
	}
	logo, err := PrepareLogo(src)
	if err != nil || logo.Rect != image.Rect(0, 0, 30, 10) {
		t.Fatalf("trimmed to %v, %v", logo.Rect, err)
	}
	opaqueSrc := image.NewRGBA(image.Rect(0, 0, 12, 8))
	for i := range opaqueSrc.Pix {
		opaqueSrc.Pix[i] = 255
	}
	if logo, err := PrepareLogo(opaqueSrc); err != nil || logo.Rect != opaqueSrc.Rect {
		t.Errorf("opaque logo became %v, %v", logo.Rect, err)
	}
	if _, err := PrepareLogo(image.NewRGBA(image.Rect(0, 0, 4, 4))); err == nil {
		t.Error("an empty logo was accepted")
	}
	title := testLogo(t)
	if title.Rect.Dx() < 4*title.Rect.Dy() || opaque(title) {
		t.Errorf("title logo is %v, opaque %v", title.Rect, opaque(title))
	}
	if _, err := TitleLogo("  ", gobold.TTF, color.RGBA{}, color.RGBA{}); err == nil {
		t.Error("an empty title was accepted")
	}
}

// TestHeaderCapsuleGolden holds the look of a header capsule, scene key art with a title logo, at 64x30.
func TestHeaderCapsuleGolden(t *testing.T) {
	assets, err := Build(Inputs{Art: testArt(Specs[:1], true), Logo: testLogo(t), LogoShadow: true}, Specs[:1])
	if err != nil {
		t.Fatal(err)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "header-capsule.png"), mediatexdelight.Resize(assets[0].Img, 64, 30), gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}
