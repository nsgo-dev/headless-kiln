package clidraw

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/localize"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaflash"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediastoreart"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediastoreshots"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
)

// StoreshotsCommand lays captured game frames out as App Store and Google Play screenshot sets.
var StoreshotsCommand = &cliassemble2.Command{
	Name:    "storeshots",
	Args:    "<frame.png | dir>... | <scene.yaml | model" + clicore.ModelArgExts + ">",
	Summary: "Lay game frames, or a scene's cameras rendered by Kiln, out as App Store and Google Play screenshot sets: each frame under an auto-fitted caption, optionally in a plain device bezel, at the exact sizes of every iPhone, iPad, phone and tablet class, per locale, with a manifest and store count and size diagnostics",
	Define:  defineStoreshots,
}

// StoreshotsResult is kiln storeshots' -json document.
type StoreshotsResult struct {
	clicore.JSONResult
	Inputs   []string              `json:"inputs"`
	OutDir   string                `json:"outDir,omitempty"`
	Manifest string                `json:"manifest,omitempty"`
	Preview  string                `json:"preview,omitempty"`
	Locales  []string              `json:"locales,omitempty"`
	Sets     []mediastoreshots.Set `json:"sets,omitempty"`
	clicore.DeviceDoc
	GOARCH string `json:"goarch"`
}

// storeshotsPreviewHeight is how tall each screenshot is kept for -preview, twice the sheet's row so thumbnails downscale.
const storeshotsPreviewHeight = 560

// storeshotsLocale is what a locale may be called, since it names a directory.
var storeshotsLocale = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_@.-]*$`)

func defineStoreshots(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir      string
		captions    string
		targets     string
		orientation string
		tables      clicore.MultiFlag
		locales     string
		fontArg     string
		fallbacks   clicore.MultiFlag
		cameras     string
		frameSize   = clicore.Size{W: 1080, H: 1920}
		device      string
		assetRoot   string
		preview     string
		jsonOut     bool
	)
	fs.StringVar(&outDir, "o", "", "output `directory` (default out/storeshots)")
	fs.StringVar(&captions, "captions", "", "captions `file`: YAML with background, device, color and subtitleColor defaults and a shots list, one entry per frame in order, each with an optional id, caption, subtitle and its own background, device and colours (default no captions, the default background and a device bezel)")
	fs.StringVar(&targets, "targets", mediastoreshots.AppStore+","+mediastoreshots.Play, "comma-separated device `classes`: "+strings.Join(mediastoreshots.ClassNames(), ", ")+", or appstore or play for all of a store's; without the flag, a store that does not take this many shots is left out with a warning")
	fs.StringVar(&orientation, "orientation", mediastoreshots.OrientAuto, "screenshot `orientation`: auto (the first frame's), portrait, landscape or both")
	fs.Var(&tables, "strings", "string table `file` (.csv, .po, .xlf or .xliff, as kiln localize reads) with <id>.caption and <id>.subtitle per shot, writing one set per locale; repeatable")
	fs.StringVar(&locales, "locales", "", "comma-separated `locales` of -strings to write (default every locale of the tables)")
	fs.StringVar(&fontArg, "font", "bold", "caption font `file`, or an embedded Go font ("+strings.Join(cadcore.TextFontNames(), ", ")+")")
	fs.Var(&fallbacks, "font-fallback", "fallback font `file` for runes the fonts before it lack; repeatable")
	fs.StringVar(&cameras, "cameras", "", "with a scene, comma-separated camera object `ids` to render, one frame each (default the scene's current camera)")
	fs.Var(&frameSize, "frame-size", "with a scene, the `N|WxH` each camera renders at")
	clicore.AddAssetDeviceFlag(fs, &device)
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.StringVar(&preview, "preview", "", "also write a PNG contact `sheet` of every screenshot with its text margin outlined")
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) == 0 {
			return clicore.Usagef("storeshots takes frame images, directories of them, or one scene file")
		}
		classes, err := mediastoreshots.ParseTargets(targets)
		if err != nil {
			return clicore.Usagef("-targets: %v", err)
		}
		if locales != "" && len(tables) == 0 {
			return clicore.Usagef("-locales needs -strings")
		}
		wantLocales, err := climesh.ParseListFlag("-locales", locales)
		if err != nil {
			return err
		}
		for _, l := range wantLocales {
			if !storeshotsLocale.MatchString(l) {
				return clicore.Usagef("-locales: %q is not a locale name: it names a directory, so use letters, digits, '_', '@', '.' and '-'", l)
			}
		}
		camIDs, err := climesh.ParseListFlag("-cameras", cameras)
		if err != nil {
			return err
		}
		parsedDevice, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}
		frameFiles, scenePath, err := storeshotsInputs(args)
		if err != nil {
			return err
		}
		if scenePath == "" && (len(camIDs) > 0 || clicore.FlagSet(fs, "frame-size") || assetRoot != "") {
			return clicore.Usagef("-cameras, -frame-size and -asset-root need a scene file, not frame images")
		}
		if frameSize.W < 1 || frameSize.H < 1 || frameSize.W > clicore.MaxEdge || frameSize.H > clicore.MaxEdge {
			return clicore.Usagef("-frame-size must be between 1x1 and %dx%d, got %dx%d", clicore.MaxEdge, clicore.MaxEdge, frameSize.W, frameSize.H)
		}
		chain, err := storeshotsFonts(fontArg, fallbacks)
		if err != nil {
			return err
		}
		var table *localize.Table
		var locs []string
		if len(tables) > 0 {
			table = localize.NewTable()
			for _, p := range tables {
				data, err := os.ReadFile(p)
				if err != nil {
					return clicore.Usagef("-strings: %v", err)
				}
				t, err := localize.ParseTable(p, data)
				if err != nil {
					return clicore.Usagef("-strings %s: %v", p, err)
				}
				table.Merge(t)
			}
			if locs, err = mediastoreshots.Locales(table, wantLocales); err != nil {
				return clicore.Usagef("-locales: %v", err)
			}
			for _, l := range locs {
				if !storeshotsLocale.MatchString(l) {
					return clicore.Usagef("-strings: locale %q names a directory, so use letters, digits, '_', '@', '.' and '-'", l)
				}
			}
		}
		if outDir == "" {
			outDir = filepath.Join("out", "storeshots")
		}

		doc := StoreshotsResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "storeshots", Diagnostics: []diag.Diagnostic{}},
			GOARCH:     runtime.GOARCH,
			Locales:    locs,
		}
		var pinned *rendercore.DeviceInfo
		finish := func() error {
			diag.Sort(doc.Diagnostics)
			if pinned != nil {
				doc.DeviceDoc = clicore.DeviceDocOf(*pinned)
			}
			return a.Finish(jsonOut, &doc, &doc.JSONResult)
		}

		// Everything that can refuse the set is checked before a scene's cameras render.
		var frames []*image.RGBA
		n, frameW, frameH := max(len(camIDs), 1), frameSize.W, frameSize.H
		if scenePath != "" {
			doc.Inputs = []string{filepath.ToSlash(scenePath)}
		} else {
			for _, p := range frameFiles {
				img, err := storeshotsFrame(p)
				if err != nil {
					return err
				}
				frames = append(frames, img)
				doc.Inputs = append(doc.Inputs, filepath.ToSlash(p))
			}
			n, frameW, frameH = len(frames), frames[0].Rect.Dx(), frames[0].Rect.Dy()
		}
		shots, err := storeshotsCaptions(captions, n)
		if err != nil {
			return err
		}
		orients, err := mediastoreshots.Orientations(orientation, frameW, frameH)
		if err != nil {
			return clicore.Usagef("-orientation: %v", err)
		}
		tgs := mediastoreshots.Targets(classes, orients)
		if ds := mediastoreshots.CheckCounts(tgs, n); len(ds) > 0 {
			kept := tgs
			if !clicore.FlagSet(fs, "targets") {
				kept = slices.DeleteFunc(slices.Clone(tgs), func(t mediastoreshots.Target) bool {
					return slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.Field == t.Name })
				})
			}
			if len(kept) == 0 || len(kept) == len(tgs) {
				doc.Diagnostics = append(doc.Diagnostics, ds...)
				return finish()
			}
			// The default targets are every store's, so one that does not take this many shots is left out instead of failing the others.
			for _, d := range ds {
				d.Severity = diag.Warning
				d.Message += "; its set was not written"
				doc.Diagnostics = append(doc.Diagnostics, d)
			}
			tgs = kept
		}

		if scenePath != "" {
			c := &clicore.Common{AssetRoot: assetRoot, Size: frameSize, Ss: 1, Fxaa: "auto", FxaaMode: rendercore.FXAAAuto, Device: parsedDevice, Json: jsonOut, Renders: true}
			var ds []diag.Diagnostic
			frames, ds, err = renderStoreshots(a, scenePath, c, camIDs)
			if err != nil {
				return err
			}
			pinned = c.Pinned
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(ds) {
				return finish()
			}
		}

		opts := mediastoreshots.Options{Targets: tgs, Shots: shots, Frames: frames, Chain: chain, Table: table, Locales: locs}
		if preview != "" {
			opts.PreviewHeight = storeshotsPreviewHeight
		}
		res, err := mediastoreshots.Build(opts, func(as *mediastoreart.Asset, f *mediastoreshots.File) error {
			f.PixelHash = renderanime.PixelHash(as.Img)
			return mediastoreart.WriteAssets(outDir, []mediastoreart.Asset{*as})
		})
		if err != nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, res.Diagnostics...)
		doc.OutDir = outDir
		doc.Sets = res.Sets
		doc.Manifest = filepath.Join(outDir, mediastoreshots.ManifestFile)
		warnings := slices.Clone(doc.Diagnostics)
		diag.Sort(warnings)
		if err := mediastoreshots.WriteManifest(doc.Manifest, mediastoreshots.Manifest{
			Version: mediastoreshots.ManifestVersion, Inputs: doc.Inputs, Locales: locs, Sets: res.Sets, Warnings: warnings,
		}); err != nil {
			return err
		}
		if preview != "" {
			if err := climesh.WritePNGFile(preview, mediastoreart.PreviewSheet(res.Preview)); err != nil {
				return err
			}
			doc.Preview = preview
		}
		if !jsonOut {
			fmt.Fprintln(a.Stdout, doc.Manifest)
		}
		return finish()
	}
}

// storeshotsImage reports whether p names a frame image by its extension.
func storeshotsImage(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".png", ".jpg", ".jpeg":
		return true
	}
	return false
}

// storeshotsInputs sorts the arguments into frame images, a directory's in name order, or one scene file.
func storeshotsInputs(args []string) ([]string, string, error) {
	var frames []string
	scene := ""
	for _, p := range args {
		st, err := os.Stat(p)
		if err != nil {
			return nil, "", clicore.Usagef("%v", err)
		}
		switch {
		case st.IsDir():
			ents, err := os.ReadDir(p)
			if err != nil {
				return nil, "", clicore.Usagef("%v", err)
			}
			n := len(frames)
			// A kiln frames directory's contact sheet and passes are no screenshots.
			skip := mediaflash.NotFrames(p)
			for _, e := range ents {
				if !e.IsDir() && storeshotsImage(e.Name()) && !skip[e.Name()] {
					frames = append(frames, filepath.Join(p, e.Name()))
				}
			}
			if len(frames) == n {
				return nil, "", clicore.Usagef("directory %s holds no PNG or JPEG frame", p)
			}
		case storeshotsImage(p):
			frames = append(frames, p)
		default:
			scene = p
		}
	}
	if scene != "" && len(args) != 1 {
		return nil, "", clicore.Usagef("pass frame images and directories, or one scene file alone, not both: %s is not a PNG or JPEG", scene)
	}
	return frames, scene, nil
}

// storeshotsFrame reads a frame image, flattened over black, since store screenshots are opaque.
func storeshotsFrame(p string) (*image.RGBA, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, clicore.Usagef("%v", err)
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return nil, clicore.Usagef("frame %s: %v", p, err)
	}
	b := src.Bounds()
	if b.Empty() {
		return nil, clicore.Usagef("frame %s is empty", p)
	}
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Rect, image.NewUniform(color.Black), image.Point{}, draw.Src)
	draw.Draw(out, out.Rect, src, b.Min, draw.Over)
	return out, nil
}

// storeshotsCaptions reads -captions, which must list one shot per frame, or lays n frames out without captions.
func storeshotsCaptions(p string, n int) ([]mediastoreshots.Shot, error) {
	if p == "" {
		return mediastoreshots.DefaultShots(n)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, clicore.Usagef("-captions: %v", err)
	}
	shots, err := mediastoreshots.ParseCaptions(data, filepath.Dir(p))
	if err != nil {
		return nil, clicore.Usagef("-captions %s: %v", p, err)
	}
	if len(shots) != n {
		return nil, clicore.Usagef("-captions %s lists %d shots for %d frames: list one per frame, in order", p, len(shots), n)
	}
	return shots, nil
}

// storeshotsFonts builds the caption font chain: -font, then each -font-fallback.
func storeshotsFonts(primary string, fallbacks []string) (*localize.Chain, error) {
	var fonts []*localize.Font
	for _, p := range append([]string{primary}, fallbacks...) {
		data, ok := cadcore.TextFont(p)
		name := "go:" + p
		if !ok {
			var err error
			if data, err = os.ReadFile(p); err != nil {
				return nil, clicore.Usagef("font: %v", err)
			}
			name = filepath.Base(p)
		}
		f, err := localize.ParseFont(name, data)
		if err != nil {
			return nil, clicore.Usagef("font %s: %v", p, err)
		}
		fonts = append(fonts, f)
	}
	return localize.NewChain(fonts...)
}

// renderStoreshots renders one frame through each camera in ids, or the scene's current camera when there are none.
func renderStoreshots(a *cliassemble2.App, srcPath string, c *clicore.Common, ids []string) ([]*image.RGBA, []diag.Diagnostic, error) {
	in, err := cliassemble2.LoadRenderInputs(srcPath, c)
	if err != nil {
		return nil, nil, err
	}
	if diag.HasErrors(in.Ds) {
		return nil, in.Ds, nil
	}
	b := in.Sc.Built
	aspect := float32(c.Size.W) / float32(c.Size.H)
	if len(ids) == 0 {
		if _, ok := b.ActiveCamera(aspect); !ok {
			return nil, append(in.Ds, climesh.NoCameraDiag(srcPath)), nil
		}
		ids = []string{""}
	}
	opts := c.RenderOptions()
	opts.Shading = rendercore.ShadingLit
	sess, err := renderanime.NewSession(b, opts)
	if err != nil {
		return nil, nil, err
	}
	defer sess.Close()
	c.PinDevice(sess.DeviceInfo())
	a.WarnDevice(*c.Pinned)
	var frames []*image.RGBA
	ds := in.Ds
	for _, id := range ids {
		restore := func() {}
		if id != "" {
			var ok bool
			if restore, ok = scenecore5.SetActiveCamera(b, id); !ok {
				return nil, nil, clicore.Usagef("-cameras: the scene has no camera object %q", id)
			}
		}
		cam, _ := b.ActiveCamera(aspect)
		img, st, ferr := sess.Frame(cam)
		restore()
		if ferr != nil && !errors.Is(ferr, rendercore.ErrEmptyRender) {
			return nil, nil, fmt.Errorf("storeshots render %s: %w", srcPath, ferr)
		}
		if errors.Is(ferr, rendercore.ErrEmptyRender) || img == nil {
			ds = append(ds, climesh.EmptyRenderDiag(srcPath, nil, st))
			img = image.NewRGBA(image.Rect(0, 0, c.Size.W, c.Size.H))
		}
		frames = append(frames, opaqueFrame(img))
	}
	return frames, ds, nil
}

// opaqueFrame flattens a premultiplied render over black.
func opaqueFrame(img *image.RGBA) *image.RGBA {
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	return img
}
