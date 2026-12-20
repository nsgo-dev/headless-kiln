// Package mediastoreart lays rendered key art and a logo out as the marketing images stores require: Steam's capsules, page background and library assets, Steam's Community items (trading cards, profile backgrounds, emoticons and badges) and client icons, itch.io's cover image and Google Play's feature graphic. It plans one key art render per aspect, reframes it for every asset, checks each asset against its store's rules and writes the files, a manifest and a preview sheet. It backs kiln storeart.
package mediastoreart

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
)

// Stores, as -stores names them.
const (
	Steam = "steam"
	Itch  = "itch"
	Play  = "play"
)

// StoreNames lists the stores in the order assets are written.
var StoreNames = []string{Steam, SteamCommunity, Itch, Play}

// DefaultStores is -stores' default: every store but Steam's Community items, which a release adds once it has trading cards.
const DefaultStores = Steam + "," + Itch + "," + Play

// File formats a spec is written in.
const (
	FormatPNG = "png"
	FormatJPG = "jpg"
	FormatICO = "ico"
)

// Aspect is the key art render an asset is cut from.
type Aspect string

// Aspects. An asset with no aspect shows no key art.
const (
	Wide   Aspect = "wide"
	Tall   Aspect = "tall"
	Square Aspect = "square"
)

// Aspects lists the key art renders in the order they are made.
var Aspects = []Aspect{Wide, Tall, Square}

// LogoRule is what a store allows of the logo on an asset.
type LogoRule string

// Logo rules.
const (
	// LogoRequired assets must show a readable logo or the game's name.
	LogoRequired LogoRule = "required"
	// LogoOptional assets may show the logo; Kiln draws it where the spec has a logo box.
	LogoOptional LogoRule = "optional"
	// LogoForbidden assets must contain no logo and no text at all.
	LogoForbidden LogoRule = "forbidden"
	// LogoOnly assets are the logo alone on a transparent background.
	LogoOnly LogoRule = "only"
)

// Rect is a rectangle in fractions of its canvas, from the top-left corner.
type Rect struct{ X0, Y0, X1, Y1 float64 }

// Empty reports whether r has no area.
func (r Rect) Empty() bool { return r.X1 <= r.X0 || r.Y1 <= r.Y0 }

// Px is r on a w×h canvas, rounded to whole pixels.
func (r Rect) Px(w, h int) image.Rectangle {
	if r.Empty() {
		return image.Rectangle{}
	}
	fw, fh := float64(w), float64(h)
	return image.Rect(int(math.Round(r.X0*fw)), int(math.Round(r.Y0*fh)), int(math.Round(r.X1*fw)), int(math.Round(r.Y1*fh)))
}

// inset shrinks r by f of its own width and height on each side.
func (r Rect) inset(f float64) Rect {
	dx, dy := (r.X1-r.X0)*f, (r.Y1-r.Y0)*f
	return Rect{r.X0 + dx, r.Y0 + dy, r.X1 - dx, r.Y1 - dy}
}

// pxRect is a pixel rectangle x, y, w, h as fractions of a cw×ch canvas.
func pxRect(x, y, w, h, cw, ch int) Rect {
	return Rect{float64(x) / float64(cw), float64(y) / float64(ch), float64(x+w) / float64(cw), float64(y+h) / float64(ch)}
}

// Spec is one asset a store asks for and how Kiln lays it out.
type Spec struct {
	// Key is the asset's stable id, <store>.<name>, and File its slash path under the output directory.
	Key, File string
	Store     string
	// Field is the asset's name in the store's upload form.
	Field string
	W, H  int
	// Aspect is the key art the asset is cut from; empty for an asset without key art.
	Aspect Aspect
	// Safe is where critical content must stay. SafeSource says whose rule it is: the store's, or Kiln's margin where the store gives none.
	Safe       Rect
	SafeSource string
	// Subject is the box the subject is fitted into, inside Safe; empty when the asset shows no key art.
	Subject Rect
	// Logo is the box the logo is fitted into, inside Safe; empty when Kiln draws no logo.
	Logo     Rect
	LogoRule LogoRule
	// Transparent assets must keep a transparent background; Opaque ones may have no alpha at all.
	Transparent, Opaque bool
	// Dim scales the key art's colour, below 1 to keep the logo readable over it or the art ambient.
	Dim float64
	// MinLogoFill is the fraction of the safe area's width or height the logo must reach, 0 for no minimum.
	MinLogoFill float64
	// View is the camera view the key art is rendered from: 0 is -yaw's, and further views turn evenly around the subject (ViewYaw).
	View int
	// Format is the file format, FormatPNG when empty; MaxBytes caps the encoded file, 0 for no cap.
	Format   string
	MaxBytes int
	// Fade darkens the sides and bottom to black, as Steam's profile backgrounds must.
	Fade bool
	// Badge draws the subject inside a badge frame: levels 1 to BadgeLevels, BadgeFoil for the foil badge; 0 for none.
	Badge int
	// Legible assets must read at their size on Steam's emoticon backdrop; LogoOnDarkAndLight logos must read on black and on white.
	Legible, LogoOnDarkAndLight bool
	// Doc is the store's documentation the size and rules come from.
	Doc string
}

// Documentation the specs follow.
const (
	DocSteamStore   = "https://partner.steamgames.com/doc/store/assets/standard"
	DocSteamLibrary = "https://partner.steamgames.com/doc/store/assets/libraryassets"
	DocSteamRules   = "https://partner.steamgames.com/doc/store/assets/rules"
	DocItch         = "https://itch.io/docs/creators/getting-started"
	DocPlay         = "https://support.google.com/googleplay/android-developer/answer/9866151"
)

// Safe area sources.
const (
	SafeStore = "store"
	SafeKiln  = "kiln"
)

// kilnSafe is Kiln's margin where a store names no safe area: 5% of each side.
var kilnSafe = Rect{0, 0, 1, 1}.inset(0.05)

// heroSafe is Steam's centred 860x380 safe area of the 3840x1240 library hero.
var heroSafe = pxRect((3840-860)/2, (1240-380)/2, 860, 380, 3840, 1240)

// Specs lists every asset of Steam's store pages, itch.io and Google Play in the order it is written; CommunitySpecs lists Steam's Community items.
var Specs = []Spec{
	{Key: "steam.header_capsule", File: "steam/header_capsule.png", Store: Steam, Field: "Header Capsule", W: 920, H: 430, Aspect: Wide,
		Safe: kilnSafe, SafeSource: SafeKiln, Logo: Rect{0.06, 0.18, 0.48, 0.82}, Subject: Rect{0.52, 0.07, 0.94, 0.93}, LogoRule: LogoRequired, Dim: 1, Doc: DocSteamStore},
	{Key: "steam.small_capsule", File: "steam/small_capsule.png", Store: Steam, Field: "Small Capsule", W: 462, H: 174, Aspect: Wide,
		Safe: kilnSafe, SafeSource: SafeKiln, Logo: Rect{0.07, 0.12, 0.93, 0.88}, Subject: Rect{0.06, 0.07, 0.94, 0.93}, LogoRule: LogoRequired, Dim: 0.55, MinLogoFill: 0.7, Doc: DocSteamStore},
	{Key: "steam.main_capsule", File: "steam/main_capsule.png", Store: Steam, Field: "Main Capsule", W: 1232, H: 706, Aspect: Wide,
		Safe: kilnSafe, SafeSource: SafeKiln, Logo: Rect{0.06, 0.58, 0.44, 0.92}, Subject: Rect{0.48, 0.07, 0.94, 0.93}, LogoRule: LogoRequired, Dim: 1, Doc: DocSteamStore},
	{Key: "steam.vertical_capsule", File: "steam/vertical_capsule.png", Store: Steam, Field: "Vertical Capsule", W: 748, H: 896, Aspect: Tall,
		Safe: kilnSafe, SafeSource: SafeKiln, Logo: Rect{0.08, 0.06, 0.92, 0.28}, Subject: Rect{0.07, 0.32, 0.93, 0.94}, LogoRule: LogoRequired, Dim: 1, Doc: DocSteamStore},
	{Key: "steam.page_background", File: "steam/page_background.png", Store: Steam, Field: "Page Background", W: 1438, H: 810, Aspect: Wide,
		Safe: kilnSafe, SafeSource: SafeKiln, Subject: Rect{0.3, 0.15, 0.7, 0.85}, LogoRule: LogoOptional, Dim: 0.6, Doc: DocSteamStore},
	{Key: "steam.library_capsule", File: "steam/library_capsule.png", Store: Steam, Field: "Library Capsule", W: 600, H: 900, Aspect: Tall,
		Safe: kilnSafe, SafeSource: SafeKiln, Logo: Rect{0.08, 0.72, 0.92, 0.93}, Subject: Rect{0.07, 0.06, 0.93, 0.68}, LogoRule: LogoRequired, Dim: 1, Doc: DocSteamLibrary},
	{Key: "steam.library_hero", File: "steam/library_hero.png", Store: Steam, Field: "Library Hero", W: 3840, H: 1240, Aspect: Wide,
		Safe: heroSafe, SafeSource: SafeStore, Subject: heroSafe.inset(0.04), LogoRule: LogoForbidden, Dim: 1, Doc: DocSteamLibrary},
	{Key: "steam.library_logo", File: "steam/library_logo.png", Store: Steam, Field: "Library Logo", W: 1280, H: 720,
		Safe: Rect{0, 0, 1, 1}, SafeSource: SafeStore, Logo: Rect{0, 0, 1, 1}, LogoRule: LogoOnly, Transparent: true, Dim: 1, Doc: DocSteamLibrary},
	{Key: "itch.cover", File: "itch/cover.png", Store: Itch, Field: "Cover image", W: 630, H: 500, Aspect: Square,
		Safe: kilnSafe, SafeSource: SafeKiln, Logo: Rect{0.08, 0.7, 0.92, 0.93}, Subject: Rect{0.07, 0.06, 0.93, 0.66}, LogoRule: LogoOptional, Dim: 1, Doc: DocItch},
	{Key: "play.feature_graphic", File: "play/feature_graphic.png", Store: Play, Field: "Feature graphic", W: 1024, H: 500, Aspect: Wide,
		Safe: Rect{0.1, 0.1, 0.9, 0.9}, SafeSource: SafeKiln, Logo: Rect{0.12, 0.3, 0.47, 0.7}, Subject: Rect{0.53, 0.12, 0.88, 0.88}, LogoRule: LogoOptional, Opaque: true, Dim: 1, Doc: DocPlay},
}

// ParseStores reads -stores, a comma-separated list of steam, steam-community, itch and play, and returns their specs in the order StoreNames lists the stores; steam-community has cards trading cards.
func ParseStores(spec string, cards int) ([]Spec, error) {
	want := map[string]bool{}
	for _, s := range strings.Split(spec, ",") {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" {
			continue
		}
		if !slices.Contains(StoreNames, s) {
			return nil, fmt.Errorf("unknown store %q: want %s", s, strings.Join(StoreNames, ", "))
		}
		want[s] = true
	}
	if len(want) == 0 {
		return nil, fmt.Errorf("no store named: want %s", strings.Join(StoreNames, ", "))
	}
	var out []Spec
	for _, store := range StoreNames {
		if !want[store] {
			continue
		}
		if store == SteamCommunity {
			cs, err := CommunitySpecs(cards)
			if err != nil {
				return nil, err
			}
			out = append(out, cs...)
			continue
		}
		for _, sp := range Specs {
			if sp.Store == store {
				out = append(out, sp)
			}
		}
	}
	return out, nil
}
