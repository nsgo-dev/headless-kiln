package mediastoreart

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// Validate checks each laid-out asset against the rules of its store that an image can show: whether the logo is required, forbidden or the only content, transparency, the safe area and how much of it the logo fills. Each broken rule is a warning naming the asset's key in Field.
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
	}
	return ds
}

func storeTitle(store string) string {
	switch store {
	case Steam:
		return "Steam"
	case Itch:
		return "itch.io"
	case Play:
		return "Google Play"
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
