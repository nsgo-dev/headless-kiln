package mediastoreart

import (
	"bytes"
	"fmt"
	"image"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// Validate checks each laid-out asset against the rules of its store that an image can show: whether the logo is required, forbidden or the only content, transparency, the safe area and how much of it the logo fills, and for Steam's Community items the file size, black edges and dim art of profile backgrounds, emoticons that read at 18 px, a card logo that reads on dark and light, and badge levels that differ. Each broken rule is a warning naming the asset's key in Field.
func Validate(assets []Asset) []diag.Diagnostic {
	var ds []diag.Diagnostic
	warn := func(sp Spec, code, msg, fix string) {
		ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: code, Stage: diag.StageExport, File: sp.File, Field: sp.Key, Message: msg, Fix: fix})
	}
	for _, as := range assets {
		sp := as.Spec
		name := storeTitle(sp.Store) + " " + sp.Field
		hasLogo := !as.LogoRect.Empty()
		switch sp.LogoRule {
		case LogoRequired:
			if !hasLogo {
				warn(sp, diag.CodeStoreArtRule, fmt.Sprintf("a logo layer is required on the %s: it must show a readable logo or the game's name (%s)", name, DocSteamRules), "pass -logo logo.png or -title \"Game Name\"")
			}
		case LogoForbidden:
			if hasLogo {
				warn(sp, diag.CodeStoreArtRule, fmt.Sprintf("the %s must not contain the logo or any text: the store lays its own logo over it (%s)", name, sp.Doc), "leave the logo box of this asset empty")
			}
		case LogoOnly:
			if !hasLogo {
				warn(sp, diag.CodeStoreArtRule, fmt.Sprintf("the %s is the logo alone, and there is no logo (%s)", name, sp.Doc), "pass -logo logo.png or -title \"Game Name\"")
			}
		}
		if sp.Transparent && hasLogo && opaqueCorners(as) {
			warn(sp, diag.CodeStoreArtRule, fmt.Sprintf("the %s must have a transparent background, and the logo image fills its box opaquely (%s)", name, sp.Doc), "export the logo as a PNG with a transparent background")
		}
		if sp.Opaque && hasAlpha(as) {
			warn(sp, diag.CodeStoreArtRule, fmt.Sprintf("the %s must have no alpha channel (%s)", name, sp.Doc), "flatten the image onto an opaque background")
		}
		safe := sp.Safe.Px(sp.W, sp.H)
		if !as.SubjectRect.Empty() && !as.SubjectRect.In(safe) {
			warn(sp, diag.CodeStoreArtSafeArea, fmt.Sprintf("the subject at %v leaves the %s's safe area %v", as.SubjectRect, name, safe), "frame a smaller part of the scene with -target")
		}
		if hasLogo && !as.LogoRect.In(safe) {
			warn(sp, diag.CodeStoreArtSafeArea, fmt.Sprintf("the logo at %v leaves the %s's safe area %v", as.LogoRect, name, safe), "keep the logo inside the safe area")
		}
		if hasLogo && sp.MinLogoFill > 0 && float64(as.LogoRect.Dx()) < sp.MinLogoFill*float64(safe.Dx()) && float64(as.LogoRect.Dy()) < sp.MinLogoFill*float64(safe.Dy()) {
			warn(sp, diag.CodeStoreArtSafeArea, fmt.Sprintf("the logo fills %dx%d of the %s's %dx%d safe area: it should nearly fill it to stay readable at the smallest size the store shows (%s)", as.LogoRect.Dx(), as.LogoRect.Dy(), name, safe.Dx(), safe.Dy(), sp.Doc), "use a logo closer to the capsule's shape")
		}
		if sp.LogoRule == LogoOnly && hasLogo && as.LogoRect.Dx() < sp.W && as.LogoRect.Dy() < sp.H {
			warn(sp, diag.CodeStoreArtSafeArea, fmt.Sprintf("the %s's logo is %dx%d: it should be %d px wide or %d px tall (%s)", name, as.LogoRect.Dx(), as.LogoRect.Dy(), sp.W, sp.H, sp.Doc), "trim the logo image's empty margin")
		}
		if sp.Transparent && sp.Aspect != "" && !hasTransparent(as) {
			warn(sp, diag.CodeStoreArtRule, fmt.Sprintf("the %s must have a transparent background, and the subject covers every pixel (%s)", name, sp.Doc), "frame a smaller part of the scene with -target")
		}
		if sp.MaxBytes > 0 && len(as.Data) > sp.MaxBytes {
			warn(sp, diag.CodeStoreArtRule, fmt.Sprintf("the %s is %d bytes even at the lowest JPEG quality Kiln tries: it must be smaller than %d (%s)", name, len(as.Data), sp.MaxBytes, sp.Doc), "use a calmer -bg or a simpler scene behind the subject")
		}
		if sp.Fade {
			if v := edgeMax(as.Img); v > fadeEdgeMax {
				warn(sp, diag.CodeStoreArtRule, fmt.Sprintf("the %s's sides and bottom must fade to black so it has no visible edge, and an edge pixel reaches %d of 255 (%s)", name, v, sp.Doc), "keep the profile background's fade")
			}
			if l := meanLuma(as.Img); l > maxBackgroundLuma {
				warn(sp, diag.CodeStoreArtRule, fmt.Sprintf("the %s has a mean luminance of %.2f: Steam asks for no bright imagery, so the background does not distract from the profile (%s)", name, l, sp.Doc), "use a darker -bg or scene")
			}
		}
		if sp.Legible && !as.SubjectRect.Empty() {
			if cov := coverage(as.Img); cov < minEmoticonCoverage {
				warn(sp, diag.CodeStoreArtRule, fmt.Sprintf("the %s's subject covers %.0f%% of its %dx%d pixels: Steam shows emoticons at this size most often, and a subject this thin does not read (%s)", name, 100*cov, sp.W, sp.H, sp.Doc), "frame a chunkier part of the scene with -target")
			} else if c := contrastOn(as.Img, EmoticonBackdrop/255.0); c < minEmoticonContrast {
				warn(sp, diag.CodeStoreArtRule, fmt.Sprintf("the %s's subject differs from Steam's #1B1B1B emoticon backdrop by %.2f in luminance: it does not read at %d px (%s)", name, c, sp.W, sp.Doc), "light the subject brighter with -studio-preset or give it lighter materials")
			}
		}
		if sp.LogoOnDarkAndLight && hasLogo {
			for _, bg := range []struct {
				name string
				l    float64
			}{{"black", 0}, {"white", 1}} {
				if c := contrastOn(as.Img, bg.l); c < minLogoContrast {
					warn(sp, diag.CodeStoreArtRule, fmt.Sprintf("the %s must be legible on dark and light backgrounds, and on %s it differs by only %.2f in luminance (%s)", name, bg.name, c, sp.Doc), "give the logo an outline with -title-outline, or a logo with a dark edge around light letters")
				}
			}
		}
	}
	for i, a := range assets {
		if a.Spec.Badge == 0 {
			continue
		}
		for _, b := range assets[:i] {
			if b.Spec.Badge != 0 && b.Spec.Store == a.Spec.Store && bytes.Equal(a.Img.Pix, b.Img.Pix) {
				warn(a.Spec, diag.CodeStoreArtRule, fmt.Sprintf("the %s looks the same as the %s: each badge level should look more valuable than the last (%s)", storeTitle(a.Spec.Store)+" "+a.Spec.Field, b.Spec.Field, a.Spec.Doc), "keep Kiln's badge frames")
			}
		}
	}
	return ds
}

// Thresholds of the Steam Community checks.
const (
	// fadeEdgeMax is the brightest channel allowed on a faded edge, leaving room for JPEG ringing.
	fadeEdgeMax = 8
	// maxBackgroundLuma is the brightest mean luminance of a profile background.
	maxBackgroundLuma = 0.4
	// minEmoticonCoverage is the least share of an 18 px emoticon's pixels the subject must cover.
	minEmoticonCoverage = 0.2
	// minEmoticonContrast is the least alpha-weighted mean luminance difference between an emoticon and Steam's backdrop.
	minEmoticonContrast = 0.12
	// minLogoContrast is the least alpha-weighted mean luminance difference between the card logo and black or white.
	minLogoContrast = 0.15
)

// luma is the Rec. 709 luminance of straight sRGB channels in 0..1.
func luma(r, g, b float64) float64 { return 0.2126*r + 0.7152*g + 0.0722*b }

// contrastOn is the alpha-weighted mean of |luminance - bg| over img's visible pixels.
func contrastOn(img *image.RGBA, bg float64) float64 {
	var sum, wsum float64
	for i := 0; i < len(img.Pix); i += 4 {
		a := float64(img.Pix[i+3]) / 255
		if a == 0 {
			continue
		}
		l := luma(float64(img.Pix[i])/255/a, float64(img.Pix[i+1])/255/a, float64(img.Pix[i+2])/255/a)
		sum += a * math.Abs(l-bg)
		wsum += a
	}
	if wsum == 0 {
		return 0
	}
	return sum / wsum
}

// coverage is the share of img's pixels at least half opaque.
func coverage(img *image.RGBA) float64 {
	n := 0
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] >= 128 {
			n++
		}
	}
	return float64(n) / float64(len(img.Pix)/4)
}

// edgeMax is the brightest channel on img's left and right columns and bottom row.
func edgeMax(img *image.RGBA) uint8 {
	var v uint8
	px := func(x, y int) {
		o := img.PixOffset(x, y)
		v = max(v, img.Pix[o], img.Pix[o+1], img.Pix[o+2])
	}
	b := img.Rect
	for y := b.Min.Y; y < b.Max.Y; y++ {
		px(b.Min.X, y)
		px(b.Max.X-1, y)
	}
	for x := b.Min.X; x < b.Max.X; x++ {
		px(x, b.Max.Y-1)
	}
	return v
}

// meanLuma is img's mean luminance, taking it as opaque.
func meanLuma(img *image.RGBA) float64 {
	var sum float64
	for i := 0; i < len(img.Pix); i += 4 {
		sum += luma(float64(img.Pix[i])/255, float64(img.Pix[i+1])/255, float64(img.Pix[i+2])/255)
	}
	return sum / float64(len(img.Pix)/4)
}

func hasTransparent(as Asset) bool {
	for i := 3; i < len(as.Img.Pix); i += 4 {
		if as.Img.Pix[i] == 0 {
			return true
		}
	}
	return false
}

func storeTitle(store string) string {
	switch store {
	case Steam:
		return "Steam"
	case SteamCommunity:
		return "Steam Community"
	case Itch:
		return "itch.io"
	case Play:
		return "Google Play"
	case "appstore":
		return "App Store"
	}
	return store
}

// opaqueCorners reports whether the four corners of the logo's bounds are fully opaque: a logo drawn on a box rather than cut out.
func opaqueCorners(as Asset) bool {
	r := as.LogoRect
	for _, p := range [][2]int{{r.Min.X, r.Min.Y}, {r.Max.X - 1, r.Min.Y}, {r.Min.X, r.Max.Y - 1}, {r.Max.X - 1, r.Max.Y - 1}} {
		if as.Img.Pix[as.Img.PixOffset(p[0], p[1])+3] != 255 {
			return false
		}
	}
	return true
}

func hasAlpha(as Asset) bool {
	for i := 3; i < len(as.Img.Pix); i += 4 {
		if as.Img.Pix[i] != 255 {
			return true
		}
	}
	return false
}
