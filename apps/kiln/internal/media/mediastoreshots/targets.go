// Package mediastoreshots lays captured game frames out as the screenshot sets the App Store and Google Play require: each frame under a caption, optionally inside a plain device bezel Kiln draws, at every display size the stores ask for, with a manifest per store and device class and diagnostics for the stores' count and size limits. It reuses kiln storeart's encoder, writer and preview sheet, and kiln localize's string tables and text layout. It backs kiln storeshots.
package mediastoreshots

import (
	"fmt"
	"slices"
	"strings"
)

// Stores, as the manifest names them.
const (
	AppStore = "appstore"
	Play     = "play"
)

// Orientations.
const (
	Portrait  = "portrait"
	Landscape = "landscape"
)

// Bezel shapes Kiln draws around a frame.
const (
	BezelPhone  = "phone"
	BezelTablet = "tablet"
)

// Documentation the sizes and limits follow.
const (
	DocAppStore = "https://developer.apple.com/help/app-store-connect/reference/screenshot-specifications"
	DocPlay     = "https://support.google.com/googleplay/android-developer/answer/9866151"
)

// Class is one device class a store takes a screenshot set for, with its portrait size; landscape swaps the two.
type Class struct {
	// Name is the class's -targets name and Field its name in the store's upload form.
	Name, Field string
	Store       string
	W, H        int
	Bezel       string
	Doc         string
}

// Classes is the one table of screenshot sizes, in the order sets are written. The App Store sizes are the first portrait size App Store Connect lists for each display in its screenshot specifications (DocAppStore, checked December 2026): 6.9" 1320x2868 (it also accepts 1290x2796 and 1260x2736), 6.5" 1242x2688 (or 1284x2778) and 13" iPad 2064x2752 (or 2048x2732). Google Play's preview assets page (DocPlay) takes PNG or JPEG screenshots from 320 to 3840 px a side, no more than twice as long as wide, and 16:9 or 9:16 for tablets with 10-inch tablet sides from 1080 to 7680 px; Kiln writes 9:16 at the sizes Play recommends for phones (1080x1920) and the same aspect larger for tablets.
var Classes = []Class{
	{Name: "iphone-6.9", Field: "iPhone 6.9-inch Display", Store: AppStore, W: 1320, H: 2868, Bezel: BezelPhone, Doc: DocAppStore},
	{Name: "iphone-6.5", Field: "iPhone 6.5-inch Display", Store: AppStore, W: 1242, H: 2688, Bezel: BezelPhone, Doc: DocAppStore},
	{Name: "ipad-13", Field: "iPad 13-inch Display", Store: AppStore, W: 2064, H: 2752, Bezel: BezelTablet, Doc: DocAppStore},
	{Name: "play-phone", Field: "Phone screenshots", Store: Play, W: 1080, H: 1920, Bezel: BezelPhone, Doc: DocPlay},
	{Name: "play-tablet-7", Field: "7-inch tablet screenshots", Store: Play, W: 1440, H: 2560, Bezel: BezelTablet, Doc: DocPlay},
	{Name: "play-tablet-10", Field: "10-inch tablet screenshots", Store: Play, W: 1800, H: 3200, Bezel: BezelTablet, Doc: DocPlay},
}

// Limits is what a store accepts of one set: one device class in one locale.
type Limits struct {
	// MinShots and MaxShots bound the screenshots of a set.
	MinShots, MaxShots int
	// MinSide and MaxSide bound each side in pixels, and MaxRatio the long side over the short one; 0 for no bound.
	MinSide, MaxSide int
	MaxRatio         float64
	// MaxBytes caps each file, 0 for no cap.
	MaxBytes int
}

// StoreLimits holds each store's limits. App Store Connect takes 1 to 10 screenshots per display size and localization (DocAppStore). Google Play takes up to 8 per device type and needs at least 2 for phones, each file at most 8 MB, sides 320 to 3840 px and at most 2:1 (DocPlay); Kiln holds tablet sets to the phones' minimum of 2.
var StoreLimits = map[string]Limits{
	AppStore: {MinShots: 1, MaxShots: 10},
	Play:     {MinShots: 2, MaxShots: 8, MinSide: 320, MaxSide: 3840, MaxRatio: 2, MaxBytes: 8 << 20},
}

// classSide is the 10-inch tablet's own side range, which Play sets apart from the other classes'.
var classSide = map[string][2]int{"play-tablet-10": {1080, 7680}}

// SideRange is the least and greatest side in pixels c's store accepts for it, 0 for no bound.
func (c Class) SideRange() (int, int) {
	if r, ok := classSide[c.Name]; ok {
		return r[0], r[1]
	}
	l := StoreLimits[c.Store]
	return l.MinSide, l.MaxSide
}

// Target is one class in one orientation: the size every screenshot of its set has.
type Target struct {
	Class
	Orientation string
}

// Size is t's width and height.
func (t Target) Size() (int, int) {
	if t.Orientation == Landscape {
		return t.H, t.W
	}
	return t.W, t.H
}

// Key is t's stable id, <store>.<class>.<orientation>.
func (t Target) Key() string { return t.Store + "." + t.Name + "." + t.Orientation }

// Dir is t's slash directory under a locale's output directory.
func (t Target) Dir() string { return t.Store + "/" + t.Name + "-" + t.Orientation }

// ClassNames lists the -targets names in table order.
func ClassNames() []string {
	var out []string
	for _, c := range Classes {
		out = append(out, c.Name)
	}
	return out
}

// ParseTargets reads -targets, a comma-separated list of class names or the store names appstore and play for all of a store's classes, and returns the classes in table order.
func ParseTargets(spec string) ([]Class, error) {
	want := map[string]bool{}
	for _, s := range strings.Split(spec, ",") {
		s = strings.ToLower(strings.TrimSpace(s))
		switch {
		case s == "":
		case s == AppStore || s == Play:
			for _, c := range Classes {
				if c.Store == s {
					want[c.Name] = true
				}
			}
		case slices.Contains(ClassNames(), s):
			want[s] = true
		default:
			return nil, fmt.Errorf("unknown target %q: want appstore, play or %s", s, strings.Join(ClassNames(), ", "))
		}
	}
	if len(want) == 0 {
		return nil, fmt.Errorf("no target named: want appstore, play or %s", strings.Join(ClassNames(), ", "))
	}
	var out []Class
	for _, c := range Classes {
		if want[c.Name] {
			out = append(out, c)
		}
	}
	return out, nil
}

// Orientation choices of -orientation.
const (
	OrientAuto = "auto"
	OrientBoth = "both"
)

// Orientations resolves -orientation for frames whose first is fw×fh: auto is the first frame's orientation, portrait when it is at least as tall as wide.
func Orientations(spec string, fw, fh int) ([]string, error) {
	switch strings.ToLower(strings.TrimSpace(spec)) {
	case OrientAuto, "":
		if fw > fh {
			return []string{Landscape}, nil
		}
		return []string{Portrait}, nil
	case Portrait:
		return []string{Portrait}, nil
	case Landscape:
		return []string{Landscape}, nil
	case OrientBoth:
		return []string{Portrait, Landscape}, nil
	}
	return nil, fmt.Errorf("%q: want auto, portrait, landscape or both", spec)
}

// Targets crosses classes with orientations, class by class.
func Targets(classes []Class, orientations []string) []Target {
	var out []Target
	for _, c := range classes {
		for _, o := range orientations {
			out = append(out, Target{Class: c, Orientation: o})
		}
	}
	return out
}
