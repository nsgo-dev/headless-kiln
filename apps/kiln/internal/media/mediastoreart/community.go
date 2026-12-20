package mediastoreart

import (
	"fmt"
)

// SteamCommunity is the -stores name of Steam's Community items and client icons.
const SteamCommunity = "steam-community"

// Documentation the Steam Community specs follow.
const (
	// DocSteamCommunityItems lists the trading card, card logo, profile background, emoticon and badge sizes and rules.
	DocSteamCommunityItems = "https://partner.steamgames.com/doc/marketing/tradingcards"
	// DocSteamIcons lists the app icon and the shortcut icon.
	DocSteamIcons = "https://partner.steamgames.com/doc/store/assets/community"
)

// Counts Steam asks for (DocSteamCommunityItems): "The amount of trading cards must be between 5 and 15 cards", "You must provide 5 emoticons", "3 Profile backgrounds" and badge levels 1 to 5 plus a foil badge.
const (
	MinCards           = 5
	MaxCards           = 15
	DefaultCards       = MinCards
	Emoticons          = 5
	ProfileBackgrounds = 3
	BadgeLevels        = 5
	// BadgeFoil is the Badge of the foil badge, one past the last level.
	BadgeFoil = BadgeLevels + 1
)

// MaxJPEGBytes is the limit Steam sets on the large card images and profile backgrounds: "JPG format smaller than 350kb", read as decimal kilobytes so either reading of the unit passes.
const MaxJPEGBytes = 350_000

// EmoticonBackdrop is the grey Steam shows emoticons on: "Emoticon are typically seen on #1B1B1B backgrounds" (DocSteamCommunityItems).
const EmoticonBackdrop = 0x1b

// cardSafe keeps a small card's subject clear of the title and frame Steam overlays on it ("will have the card title and frame overlaid onto it automatically"). Steam publishes no geometry for them, so this is Kiln's: the top 20% for the title, the bottom 16% and 6% of each side for the frame.
var cardSafe = Rect{0.06, 0.2, 0.94, 0.84}

// full is the whole canvas.
var full = Rect{0, 0, 1, 1}

// badgeSubject is where a badge's subject sits: the square inside the frame's inner disc.
var badgeSubject = Rect{0.25, 0.25, 0.75, 0.75}

// CommunitySpecs lists Steam's Community items for a set of cards trading cards, in the order they are written: the app and shortcut icons, the card logo, each card's small and large image, the profile backgrounds, each emoticon's small and large image, and the badges. Card n, emoticon n and profile background n share view n-1, so each card shows another side of the subject; the icons and badges use view 0, the store capsules' camera.
func CommunitySpecs(cards int) ([]Spec, error) {
	if cards < MinCards || cards > MaxCards {
		return nil, fmt.Errorf("steam wants %d to %d trading cards, got %d", MinCards, MaxCards, cards)
	}
	sc := SteamCommunity
	out := []Spec{
		{Key: sc + ".app_icon", File: sc + "/app_icon.jpg", Store: sc, Field: "App Icon", W: 184, H: 184, Aspect: Square, Format: FormatJPG,
			Safe: kilnSafe, SafeSource: SafeKiln, Subject: Rect{0.1, 0.1, 0.9, 0.9}, LogoRule: LogoOptional, Opaque: true, Dim: 1, Doc: DocSteamIcons},
		{Key: sc + ".shortcut_icon", File: sc + "/shortcut_icon.ico", Store: sc, Field: "Shortcut Icon", W: 256, H: 256, Aspect: Square, Format: FormatICO,
			Safe: kilnSafe, SafeSource: SafeKiln, Subject: kilnSafe.inset(0.01), LogoRule: LogoOptional, Transparent: true, Dim: 1, Doc: DocSteamIcons},
		{Key: sc + ".card_logo", File: sc + "/card_logo.png", Store: sc, Field: "Trading Card Game Logo", W: 206, H: 44,
			Safe: full, SafeSource: SafeStore, Logo: full, LogoRule: LogoOnly, Transparent: true, LogoOnDarkAndLight: true, Dim: 1, Doc: DocSteamCommunityItems},
	}
	for n := 1; n <= cards; n++ {
		out = append(out,
			Spec{Key: fmt.Sprintf("%s.card_%02d_small", sc, n), File: fmt.Sprintf("%s/card_%02d_small.png", sc, n), Store: sc, Field: fmt.Sprintf("Trading Card %d Small Image", n), W: 206, H: 184, Aspect: Square, View: n - 1,
				Safe: cardSafe, SafeSource: SafeKiln, Subject: cardSafe.inset(0.03), LogoRule: LogoForbidden, Opaque: true, Dim: 1, Doc: DocSteamCommunityItems},
			Spec{Key: fmt.Sprintf("%s.card_%02d_large", sc, n), File: fmt.Sprintf("%s/card_%02d_large.jpg", sc, n), Store: sc, Field: fmt.Sprintf("Trading Card %d Large Image", n), W: 1920, H: 1080, Aspect: Wide, View: n - 1, Format: FormatJPG, MaxBytes: MaxJPEGBytes,
				Safe: kilnSafe, SafeSource: SafeKiln, Subject: Rect{0.3, 0.1, 0.7, 0.9}, LogoRule: LogoOptional, Opaque: true, Dim: 1, Doc: DocSteamCommunityItems},
		)
	}
	for n := 1; n <= ProfileBackgrounds; n++ {
		out = append(out, Spec{Key: fmt.Sprintf("%s.profile_background_%d", sc, n), File: fmt.Sprintf("%s/profile_background_%d.jpg", sc, n), Store: sc, Field: fmt.Sprintf("Profile Background %d", n), W: 1920, H: 1080, Aspect: Wide, View: n - 1, Format: FormatJPG, MaxBytes: MaxJPEGBytes,
			Safe: kilnSafe, SafeSource: SafeKiln, Subject: Rect{0.32, 0.12, 0.68, 0.8}, LogoRule: LogoForbidden, Opaque: true, Dim: 0.6, Fade: true, Doc: DocSteamCommunityItems})
	}
	for n := 1; n <= Emoticons; n++ {
		for _, sz := range []struct {
			name string
			px   int
		}{{"small", 18}, {"large", 54}} {
			out = append(out, Spec{Key: fmt.Sprintf("%s.emoticon_%d_%s", sc, n, sz.name), File: fmt.Sprintf("%s/emoticon_%d_%s.png", sc, n, sz.name), Store: sc, Field: fmt.Sprintf("Emoticon %d %s", n, sz.name), W: sz.px, H: sz.px, Aspect: Square, View: n - 1,
				Safe: full, SafeSource: SafeKiln, Subject: full, LogoRule: LogoForbidden, Transparent: true, Legible: sz.px == 18, Dim: 1, Doc: DocSteamCommunityItems})
		}
	}
	for lv := 1; lv <= BadgeFoil; lv++ {
		key, field := fmt.Sprintf("badge_level_%d", lv), fmt.Sprintf("Badge Level %d", lv)
		if lv == BadgeFoil {
			key, field = "badge_foil", "Foil Badge"
		}
		out = append(out, Spec{Key: sc + "." + key, File: sc + "/" + key + ".png", Store: sc, Field: field, W: 80, H: 80, Aspect: Square, Badge: lv,
			Safe: full, SafeSource: SafeKiln, Subject: badgeSubject, LogoRule: LogoForbidden, Transparent: true, Dim: 1, Doc: DocSteamCommunityItems})
	}
	return out, nil
}

// Views is how many camera views specs use: one past the highest View.
func Views(specs []Spec) int {
	n := 1
	for _, sp := range specs {
		n = max(n, sp.View+1)
	}
	return n
}

// ViewYaw is view's camera azimuth: views spaced evenly around the subject from yaw, as kiln turntable spaces its frames.
func ViewYaw(yaw float64, view, views int) float64 {
	if views <= 1 {
		return yaw
	}
	return yaw + 360*float64(view)/float64(views)
}
