package cli

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
)

// iconCommand bakes crisp, tightly-framed 2D RPG/inventory item icons from 3D models or a directory of .glb files.
var iconCommand = &command{
	name:    "icon",
	args:    "<file.glb | scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | dir>",
	summary: "Bake tightly-framed 2D RPG/inventory item icons with optional outline, drop shadow and rarity frames",
	define:  defineIcon,
}

const (
	iconDefaultSize = 256
	iconMinSize     = 16
	iconMaxSize     = 4096
	iconMaxOutline  = 32
)

type iconEntry struct {
	Input     string  `json:"input"`
	Output    string  `json:"output"`
	Size      int     `json:"size"`
	FillRatio float64 `json:"fillRatio"`
	PixelHash string  `json:"pixelHash"`
}

type iconResult struct {
	result
	Input        string      `json:"input"`
	Output       string      `json:"output,omitempty"`
	OutDir       string      `json:"outDir,omitempty"`
	Size         int         `json:"size"`
	Yaw          float64     `json:"yaw"`
	Pitch        float64     `json:"pitch"`
	Roll         float64     `json:"roll,omitempty"`
	Pad          float64     `json:"pad"`
	Trim         bool        `json:"trim"`
	Outline      int         `json:"outline,omitempty"`
	OutlineColor string      `json:"outlineColor,omitempty"`
	DropShadow   bool        `json:"dropShadow,omitempty"`
	Rarity       string      `json:"rarity"`
	StudioPreset string      `json:"studioPreset"`
	FillRatio    float64     `json:"fillRatio,omitempty"`
	PixelHash    string      `json:"pixelHash,omitempty"`
	Count        int         `json:"count,omitempty"`
	Icons        []iconEntry `json:"icons,omitempty"`
	deviceDoc
	GOARCH string `json:"goarch"`
}

func defineIcon(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out             string
		outDir          string
		iconSize        int
		yaw             float64
		pitch           float64
		roll            float64
		pad             float64
		trim            bool
		outline         int
		outlineColorStr string
		dropShadow      bool
		rarityStr       string
		studioPreset    string
		studioRotate    float64
		fov             float64
		ss              int
		msaa            int
		device          string
		target          string
		isolateStr      string
		hideStr         string
		assetRoot       string
		vars            modelVars
		jsonOut         bool
	)

	fs.StringVar(&out, "o", "", "output icon PNG `file` for single-file mode (default out/<name>-icon.png)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for batch mode (or single-file mode without -o)")
	fs.IntVar(&iconSize, "size", iconDefaultSize, fmt.Sprintf("square icon width and height in `pixels` (%d-%d)", iconMinSize, iconMaxSize))
	fs.Float64Var(&yaw, "yaw", 35, "camera azimuth angle in `degrees` around world Y")
	fs.Float64Var(&pitch, "pitch", 20, "camera elevation angle in `degrees` (-89 to 89)")
	fs.Float64Var(&roll, "roll", 0, "camera roll angle in `degrees` around the view axis (e.g. 35 for diagonal weapons)")
	fs.Float64Var(&pad, "pad", 0.12, "fractional margin on each side of the framed item (0 to 0.45)")
	fs.BoolVar(&trim, "trim", true, "auto-crop empty alpha margin and scale/center the item inside (1 - 2*pad) of the canvas")
	fs.IntVar(&outline, "outline", 0, fmt.Sprintf("silhouette ink outline thickness in `pixels` (0-%d, 0 disables)", iconMaxOutline))
	fs.StringVar(&outlineColorStr, "outline-color", "#000000", "hex `#rrggbb` silhouette outline colour")
	fs.BoolVar(&dropShadow, "drop-shadow", false, "add a soft offset drop shadow behind the item")
	fs.StringVar(&rarityStr, "rarity", mediatexdelight.IconRarityNone, "optional RPG rarity backdrop and rounded border `tier`: none, common, uncommon, rare, epic or legendary")
	fs.StringVar(&studioPreset, "studio-preset", scenecore3.StudioPresetProduct, "studio lighting `preset`: product, 3-point, rembrandt, rim, outdoor, dramatic or flat")
	fs.Float64Var(&studioRotate, "studio-rotate", 0, "rotate the studio lighting rig around world Y in `degrees`")
	fs.Float64Var(&fov, "fov", 35, "vertical field of view in `degrees` (10-90)")
	fs.IntVar(&ss, "ss", 1, fmt.Sprintf("supersampling factor `N` (1-%d)", maxSS))
	fs.IntVar(&msaa, "msaa", 0, "multisample count `N`, 0 (scene default), 1 or 4")
	addAssetDeviceFlag(fs, &device)
	fs.StringVar(&target, "target", "", "optional object `id` (and descendants) to frame instead of the whole scene")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to isolate")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to hide")
	fs.StringVar(&assetRoot, "asset-root", "", assetRootUsage)
	fs.Var(&vars.params, "param", paramUsage)
	fs.BoolVar(&vars.noCache, "no-cache", false, noCacheUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("icon takes one model/scene file or a directory of .glb files, got %d arguments", len(args))
		}
		if iconSize < iconMinSize || iconSize > iconMaxSize {
			return usagef("-size must be between %d and %d, got %d", iconMinSize, iconMaxSize, iconSize)
		}
		if ss < 1 || ss > maxSS {
			return usagef("-ss must be between 1 and %d, got %d", maxSS, ss)
		}
		if iconSize*ss > maxEdge {
			return usagef("-size %d with -ss %d renders at %dx%d, larger than %dx%d", iconSize, ss, iconSize*ss, iconSize*ss, maxEdge, maxEdge)
		}
		if msaa != 0 && msaa != 1 && msaa != 4 {
			return usagef("-msaa must be 0, 1 or 4, got %d", msaa)
		}
		if math.IsNaN(yaw) || math.IsInf(yaw, 0) {
			return usagef("-yaw must be finite, got %v", yaw)
		}
		if math.IsNaN(pitch) || math.IsInf(pitch, 0) || pitch < -89 || pitch > 89 {
			return usagef("-pitch must be between -89 and 89, got %v", pitch)
		}
		if math.IsNaN(roll) || math.IsInf(roll, 0) {
			return usagef("-roll must be finite, got %v", roll)
		}
		if math.IsNaN(pad) || math.IsInf(pad, 0) || pad < 0 || pad > 0.45 {
			return usagef("-pad must be between 0 and 0.45, got %v", pad)
		}
		if math.IsNaN(fov) || math.IsInf(fov, 0) || fov < 10 || fov > 90 {
			return usagef("-fov must be between 10 and 90, got %v", fov)
		}
		if outline < 0 || outline > iconMaxOutline {
			return usagef("-outline must be between 0 and %d, got %d", iconMaxOutline, outline)
		}
		outlineCol, err := parseNamedHexColor("-outline-color", outlineColorStr)
		if err != nil {
			return err
		}
		rarity, err := mediatexdelight.ParseIconRarity(rarityStr)
		if err != nil {
			return usagef("-rarity %v", err)
		}
		preset, err := scenecore6.ParseStudioPreset(studioPreset)
		if err != nil {
			return usagef("-studio-preset: %v", err)
		}
		parsedDevice, err := parseDeviceFlag(device)
		if err != nil {
			return err
		}
		isoIDs, err := parseListFlag("-isolate", isolateStr)
		if err != nil {
			return err
		}
		hideIDs, err := parseListFlag("-hide", hideStr)
		if err != nil {
			return err
		}

		c := &common{
			assetRoot: assetRoot,
			size:      size{W: iconSize, H: iconSize},
			ss:        ss,
			msaa:      msaa,
			fxaa:      "auto",
			fxaaMode:  rendercore.FXAAAuto,
			device:    parsedDevice,
			json:      jsonOut,
			renders:   true,
			vars:      vars,
		}
		iconOpts := mediatexdelight.IconOptions{
			Size:         iconSize,
			Trim:         trim,
			Pad:          pad,
			Outline:      outline,
			OutlineColor: outlineCol,
			DropShadow:   dropShadow,
			Rarity:       rarity,
		}

		inputPath := args[0]
		doc := iconResult{
			result:       result{Version: jsonVersion, Command: "icon", Diagnostics: []diag.Diagnostic{}},
			Input:        inputPath,
			Size:         iconSize,
			Yaw:          yaw,
			Pitch:        pitch,
			Roll:         roll,
			Pad:          pad,
			Trim:         trim,
			Outline:      outline,
			DropShadow:   dropShadow,
			Rarity:       rarity,
			StudioPreset: preset,
			GOARCH:       runtime.GOARCH,
		}
		if outline > 0 {
			doc.OutlineColor = mediacore.HexColor(outlineCol)
		}

		info, statErr := os.Stat(inputPath)
		if statErr == nil && info.IsDir() {
			if out != "" {
				return usagef("-o cannot be used with a directory input; use -out-dir")
			}
			entries, err := os.ReadDir(inputPath)
			if err != nil {
				return err
			}
			var glbFiles []string
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				if strings.EqualFold(filepath.Ext(e.Name()), ".glb") {
					glbFiles = append(glbFiles, e.Name())
				}
			}
			slices.Sort(glbFiles)
			if len(glbFiles) == 0 {
				return fmt.Errorf("no .glb files found in %s", inputPath)
			}
			if outDir == "" {
				outDir = filepath.Join("out", filepath.Base(filepath.Clean(inputPath))+"-icons")
			}
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}
			doc.OutDir = outDir

			for _, name := range glbFiles {
				srcFile := filepath.Join(inputPath, name)
				stem := strings.TrimSuffix(name, filepath.Ext(name))
				dstFile := filepath.Join(outDir, stem+".png")
				entry, ds, _, err := a.bakeOneIcon(srcFile, dstFile, c, target, isoIDs, hideIDs, preset, studioRotate, yaw, pitch, roll, fov, iconOpts)
				if err != nil {
					return err
				}
				doc.Diagnostics = append(doc.Diagnostics, ds...)
				if diag.HasErrors(ds) {
					diag.Sort(doc.Diagnostics)
					return a.finish(jsonOut, &doc, &doc.result)
				}
				doc.Icons = append(doc.Icons, entry)
				if !jsonOut {
					fmt.Fprintln(a.stdout, dstFile)
				}
			}
			diag.Sort(doc.Diagnostics)
			doc.Count = len(doc.Icons)
			if c.pinned != nil {
				doc.deviceDoc = deviceDocOf(*c.pinned)
			}
			return a.finish(jsonOut, &doc, &doc.result)
		}

		// Single-file mode.
		if out != "" && outDir != "" {
			return usagef("-o and -out-dir are mutually exclusive")
		}
		if err := requireModelVars(c.vars, inputPath); err != nil {
			return err
		}
		if out == "" {
			if outDir != "" {
				if err := os.MkdirAll(outDir, 0o755); err != nil {
					return err
				}
				out = filepath.Join(outDir, sceneBase(inputPath)+".png")
			} else {
				out = filepath.Join("out", sceneBase(inputPath)+"-icon.png")
			}
		}

		entry, ds, cacheUse, err := a.bakeOneIcon(inputPath, out, c, target, isoIDs, hideIDs, preset, studioRotate, yaw, pitch, roll, fov, iconOpts)
		if err != nil {
			return err
		}
		doc.BuildCache = cacheUse
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		diag.Sort(doc.Diagnostics)
		if c.pinned != nil {
			doc.deviceDoc = deviceDocOf(*c.pinned)
		}
		if diag.HasErrors(doc.Diagnostics) {
			return a.finish(jsonOut, &doc, &doc.result)
		}
		doc.Output = entry.Output
		doc.FillRatio = entry.FillRatio
		doc.PixelHash = entry.PixelHash
		doc.Count = 1
		doc.Icons = []iconEntry{entry}
		if !jsonOut {
			fmt.Fprintln(a.stdout, entry.Output)
		}
		return a.finish(jsonOut, &doc, &doc.result)
	}
}

func (a *app) bakeOneIcon(
	srcPath, outPath string,
	c *common,
	target string,
	isoIDs, hideIDs []string,
	preset string,
	studioRotate, yaw, pitch, roll, fov float64,
	iconOpts mediatexdelight.IconOptions,
) (iconEntry, []diag.Diagnostic, buildCacheUse, error) {
	in, err := loadRenderInputs(srcPath, c)
	if err != nil {
		return iconEntry{}, nil, "", err
	}
	if diag.HasErrors(in.ds) {
		return iconEntry{}, in.ds, in.buildCache, nil
	}

	restoreVis, err := scenecore6.ApplyVisibility(in.sc.Built, isoIDs, hideIDs)
	if err != nil {
		return iconEntry{}, nil, in.buildCache, usagef("%v", err)
	}
	defer restoreVis()

	defer scenecore7.ApplyStudioLightingWith(in.sc.Built, scenecore3.StudioOptions{
		Preset:    preset,
		RotateDeg: studioRotate,
	})()

	bounds, ok, err := scenecore8.TargetBounds(in.sc.Built, target)
	if err != nil {
		return iconEntry{}, nil, in.buildCache, usagef("-target: %v", err)
	}
	if !ok {
		ds := append(in.ds, emptyRenderDiag(srcPath, nil, renderlookdev.Stats{}))
		return iconEntry{}, ds, in.buildCache, nil
	}

	cam := iconCamera(bounds, yaw, pitch, roll, fov)

	opts := c.renderOptions()
	opts.W = iconOpts.Size
	opts.H = iconOpts.Size
	opts.Shading = rendercore.ShadingLit
	opts.Transparent = true

	sess, err := renderanime.NewSession(in.sc.Built, opts)
	if err != nil {
		return iconEntry{}, nil, in.buildCache, err
	}
	wasUnpinned := c.pinned == nil
	c.pinDevice(sess.DeviceInfo())
	if wasUnpinned {
		a.warnDevice(*c.pinned)
	}

	raw, _, ferr := sess.Frame(cam)
	if closeErr := sess.Close(); closeErr != nil && ferr == nil {
		ferr = closeErr
	}
	if ferr != nil && !errors.Is(ferr, rendercore.ErrEmptyRender) {
		return iconEntry{}, nil, in.buildCache, fmt.Errorf("icon render %s: %w", srcPath, ferr)
	}

	composed, stats := mediatexdelight.ComposeIcon(raw, iconOpts)
	if err := writePNGFile(outPath, composed); err != nil {
		return iconEntry{}, nil, in.buildCache, err
	}

	return iconEntry{
		Input:     srcPath,
		Output:    outPath,
		Size:      iconOpts.Size,
		FillRatio: stats.FillRatio,
		PixelHash: renderanime.PixelHash(composed),
	}, in.ds, in.buildCache, nil
}

// iconCamera builds an auto-framed perspective camera at spherical yaw/pitch with an optional roll around the view axis.
func iconCamera(bounds math3d.AABB, yawDeg, pitchDeg, rollDeg, fovDeg float64) *scene3d.Camera {
	cam := scenecore7.OrbitCamera(bounds, float32(yawDeg), float32(pitchDeg), 0, float32(fovDeg), 1.0)
	if rollDeg == 0 {
		return cam
	}
	azRad := float64(math3d.DegToRad(float32(yawDeg)))
	elRad := float64(math3d.DegToRad(float32(pitchDeg)))
	cosE, sinE := math.Cos(elRad), math.Sin(elRad)
	sinA, cosA := math.Sin(azRad), math.Cos(azRad)
	dir := math3d.Vec3{X: float32(cosE * sinA), Y: float32(sinE), Z: float32(cosE * cosA)}.Norm()

	baseUp := math3d.Vec3{Y: 1}
	if math.Abs(float64(dir.Y)) > 0.995 {
		if dir.Y > 0 {
			baseUp = math3d.Vec3{Z: -1}
		} else {
			baseUp = math3d.Vec3{Z: 1}
		}
	}
	forward := dir.Scale(-1).Norm()
	right := forward.Cross(baseUp).Norm()
	camUp := right.Cross(forward).Norm()

	rollRad := float64(math3d.DegToRad(float32(rollDeg)))
	cosR, sinR := float32(math.Cos(rollRad)), float32(math.Sin(rollRad))
	rolledUp := camUp.Scale(cosR).Add(right.Scale(sinR)).Norm()
	cam.LookAt(bounds.Center(), rolledUp)
	return cam
}
