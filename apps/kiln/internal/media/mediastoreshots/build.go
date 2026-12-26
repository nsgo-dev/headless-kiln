package mediastoreshots

import (
	"encoding/json"
	"fmt"
	"image"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/localize"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediastoreart"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

// ManifestFile is the manifest's name inside the output directory.
const ManifestFile = "storeshots.json"

// ManifestVersion is the manifest's format version.
const ManifestVersion = 1

// File is one written screenshot in the manifest. Rectangles are [x, y, width, height] in its pixels.
type File struct {
	Shot     string `json:"shot"`
	Path     string `json:"path"`
	Caption  string `json:"caption,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
	// CaptionSize and SubtitleSize are the fitted em sizes in pixels.
	CaptionSize  float64 `json:"captionSize,omitempty"`
	SubtitleSize float64 `json:"subtitleSize,omitempty"`
	CaptionRect  *[4]int `json:"captionRect,omitempty"`
	SubtitleRect *[4]int `json:"subtitleRect,omitempty"`
	// FrameRect bounds the device, bezel included, or the bare frame; ScreenRect is where the frame is drawn.
	FrameRect  [4]int `json:"frameRect"`
	ScreenRect [4]int `json:"screenRect"`
	Device     bool   `json:"device"`
	Bytes      int    `json:"bytes"`
	PixelHash  string `json:"pixelHash,omitempty"`
}

// Set is one store's screenshots for one device class, orientation and locale.
type Set struct {
	Key         string `json:"key"`
	Locale      string `json:"locale,omitempty"`
	Store       string `json:"store"`
	Class       string `json:"class"`
	Field       string `json:"field"`
	Orientation string `json:"orientation"`
	Dir         string `json:"dir"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	// SafeArea is where the caption stays: Kiln's text margin.
	SafeArea [4]int `json:"safeArea"`
	MinShots int    `json:"minShots"`
	MaxShots int    `json:"maxShots"`
	Files    []File `json:"files"`
	Doc      string `json:"doc"`
}

// Manifest is storeshots.json: every set with its files, and the warnings.
type Manifest struct {
	Version  int               `json:"version"`
	Inputs   []string          `json:"inputs"`
	Locales  []string          `json:"locales,omitempty"`
	Sets     []Set             `json:"sets"`
	Warnings []diag.Diagnostic `json:"warnings"`
}

// Options is what Build lays out.
type Options struct {
	Targets []Target
	Shots   []Shot
	// Frames holds one opaque premultiplied frame per shot.
	Frames []*image.RGBA
	Chain  *localize.Chain
	// Table holds the per-locale captions, nil to write one set per target from the shots' own text; Locales are the locales of it to write.
	Table   *localize.Table
	Locales []string
	// PreviewHeight, above 0, keeps a copy of every screenshot this tall in Result.Preview.
	PreviewHeight int
}

// Result is what Build wrote.
type Result struct {
	Sets        []Set
	Diagnostics []diag.Diagnostic
	// Preview holds the screenshots scaled to PreviewHeight, with their full-size specs, for mediastoreart.PreviewSheet.
	Preview []mediastoreart.Asset
}

// CheckCounts reports each target whose store does not take n screenshots in a set as an error: App Store Connect takes 1 to 10 per display size, Google Play 2 to 8 per device type.
func CheckCounts(targets []Target, n int) []diag.Diagnostic {
	var ds []diag.Diagnostic
	done := map[string]bool{}
	for _, t := range targets {
		l := StoreLimits[t.Store]
		if done[t.Name] || (n >= l.MinShots && n <= l.MaxShots) {
			continue
		}
		done[t.Name] = true
		ds = append(ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeStoreShotsRule, Stage: diag.StageExport, Field: t.Name,
			Message: fmt.Sprintf("%s takes %d to %d %s per set, and there are %d shots (%s)", storeTitle(t.Store), l.MinShots, l.MaxShots, t.Field, n, t.Doc),
			Fix:     fmt.Sprintf("pass %d to %d frames, or a scene with as many -cameras, or leave %s out of -targets", l.MinShots, l.MaxShots, t.Name)})
	}
	return ds
}

func storeTitle(store string) string {
	if store == AppStore {
		return "App Store Connect"
	}
	return "Google Play"
}

// Build lays out every shot for every target and locale, encodes each screenshot as an opaque PNG and hands it to write with its manifest entry, which write may complete; each image is dropped once written. A caption that does not fit even at the smallest size is an error, a string a locale lacks or a glyph no font has a warning, and a file over its store's byte cap an error.
func Build(o Options, write func(as *mediastoreart.Asset, f *File) error) (Result, error) {
	if len(o.Frames) != len(o.Shots) {
		return Result{}, fmt.Errorf("storeshots: %d frames for %d shots", len(o.Frames), len(o.Shots))
	}
	var res Result
	locales := o.Locales
	if o.Table == nil {
		locales = []string{""}
	}
	for _, loc := range locales {
		texts := make([][2]string, len(o.Shots))
		for i, sh := range o.Shots {
			texts[i] = [2]string{sh.Caption, sh.Subtitle}
			if o.Table == nil {
				continue
			}
			ck, sk := StringKeys(sh.ID)
			for j, key := range [2]string{ck, sk} {
				if s, ok := o.Table.Lookup(loc, key); ok {
					texts[i][j] = strings.TrimSpace(s)
				} else if texts[i][j] != "" {
					res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeLocalizeMissingString, Stage: diag.StageBuild, Field: key,
						Message: fmt.Sprintf("locale %s has no string %q: its screenshots show the captions file's text", loc, key), Fix: "add the string to the -strings table"})
				}
			}
		}
		missing := map[string]bool{}
		for _, t := range o.Targets {
			w, h := t.Size()
			l := StoreLimits[t.Store]
			set := Set{Key: t.Key(), Locale: loc, Store: t.Store, Class: t.Name, Field: t.Field, Orientation: t.Orientation, Dir: path.Join(loc, t.Dir()),
				Width: w, Height: h, MinShots: l.MinShots, MaxShots: l.MaxShots, Doc: t.Doc}
			for i, sh := range o.Shots {
				c, err := Compose(t, o.Frames[i], sh, texts[i][0], texts[i][1], o.Chain)
				if err != nil {
					return Result{}, fmt.Errorf("shot %s: %w", sh.ID, err)
				}
				set.SafeArea = rect4(c.Layout.Safe)
				num := fmt.Sprintf("%02d", i+1)
				f := File{Shot: sh.ID, Path: path.Join(set.Dir, num+".png"), Caption: texts[i][0], Subtitle: texts[i][1], Device: sh.Device,
					CaptionSize: c.Caption.Fit.Size, SubtitleSize: c.Subtitle.Fit.Size, CaptionRect: rectPtr(c.Caption.Bounds), SubtitleRect: rectPtr(c.Subtitle.Bounds),
					FrameRect: rect4(c.Body), ScreenRect: rect4(c.Screen)}
				for j, tx := range [2]Text{c.Caption, c.Subtitle} {
					what := [2]string{"caption", "subtitle"}[j]
					if tx.Fit.Overflow {
						res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeLocalizeOverflow, Stage: diag.StageBuild, File: f.Path, Field: sh.ID + "." + what,
							Message: fmt.Sprintf("the %s of shot %s does not fit the %dx%d %s screenshot even at %g px: %s", what, sh.ID, w, h, t.Field, tx.Fit.Size, tx.Fit.Reason),
							Fix:     "shorten the text or break it with a newline"})
					}
					if len(tx.Fit.Missing) > 0 && !missing[sh.ID+"."+what] {
						missing[sh.ID+"."+what] = true
						res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeLocalizeMissingGlyph, Stage: diag.StageBuild, Field: sh.ID + "." + what,
							Message: fmt.Sprintf("no font has %s, which the %s of shot %s uses%s", runeList(tx.Fit.Missing), what, sh.ID, localeSuffix(loc)),
							Fix:     "pass a -font-fallback that covers the script"})
					}
				}
				sp := mediastoreart.Spec{Key: set.Key + "." + num, File: f.Path, Store: t.Store, Field: strings.TrimSpace(t.Name + " " + t.Orientation + " " + num + " " + loc), W: w, H: h,
					Safe: fracRect(c.Layout.Safe, w, h), SafeSource: mediastoreart.SafeKiln, Opaque: true, Format: mediastoreart.FormatPNG, MaxBytes: l.MaxBytes, Doc: t.Doc}
				one := []mediastoreart.Asset{{Spec: sp, Img: c.Img}}
				if err := mediastoreart.Encode(one); err != nil {
					return Result{}, err
				}
				as := one[0]
				f.Bytes = len(as.Data)
				if l.MaxBytes > 0 && f.Bytes > l.MaxBytes {
					res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeStoreShotsRule, Stage: diag.StageExport, File: f.Path, Field: sp.Key,
						Message: fmt.Sprintf("%s is %d bytes, over %s's %d byte limit (%s)", f.Path, f.Bytes, storeTitle(t.Store), l.MaxBytes, t.Doc),
						Fix:     "use a solid or gradient background, or calmer frames"})
				}
				if write != nil {
					if err := write(&as, &f); err != nil {
						return Result{}, err
					}
				}
				if o.PreviewHeight > 0 {
					ph := min(h, o.PreviewHeight)
					res.Preview = append(res.Preview, mediastoreart.Asset{Spec: sp, Img: mediatexdelight.Resize(c.Img, max(1, w*ph/h), ph)})
				}
				set.Files = append(set.Files, f)
			}
			res.Sets = append(res.Sets, set)
		}
	}
	return res, nil
}

func localeSuffix(loc string) string {
	if loc == "" {
		return ""
	}
	return " in locale " + loc
}

func runeList(rs []rune) string {
	var parts []string
	for _, r := range rs {
		parts = append(parts, fmt.Sprintf("%q (U+%04X)", r, r))
	}
	return strings.Join(parts, ", ")
}

func rect4(r image.Rectangle) [4]int { return [4]int{r.Min.X, r.Min.Y, r.Dx(), r.Dy()} }

func rectPtr(r image.Rectangle) *[4]int {
	if r.Empty() {
		return nil
	}
	v := rect4(r)
	return &v
}

// fracRect is r on a w×h canvas as fractions of it.
func fracRect(r image.Rectangle, w, h int) mediastoreart.Rect {
	fw, fh := float64(w), float64(h)
	return mediastoreart.Rect{X0: float64(r.Min.X) / fw, Y0: float64(r.Min.Y) / fh, X1: float64(r.Max.X) / fw, Y1: float64(r.Max.Y) / fh}
}

// Locales resolves -locales against a table: every locale of it in its order when want is empty, else the named ones, each of which it must have.
func Locales(t *localize.Table, want []string) ([]string, error) {
	if len(want) == 0 {
		if len(t.Locales) == 0 {
			return nil, fmt.Errorf("the string tables have no locale")
		}
		return slices.Clone(t.Locales), nil
	}
	for _, l := range want {
		if !slices.Contains(t.Locales, l) {
			return nil, fmt.Errorf("no string table has locale %q: they have %s", l, strings.Join(t.Locales, ", "))
		}
	}
	return want, nil
}

// WriteManifest writes m as indented JSON to path.
func WriteManifest(p string, m Manifest) error {
	if m.Warnings == nil {
		m.Warnings = []diag.Diagnostic{}
	}
	if m.Sets == nil {
		m.Sets = []Set{}
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return mediaexr.WriteFileAtomic(p, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}
