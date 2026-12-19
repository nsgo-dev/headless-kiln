package cli

import (
	"cmp"
	"flag"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg" // reference images may be JPEG
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenetemple"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// compareCommand compares a model's orthographic silhouettes with reference images framed by the reference's own scale and anchor.
var compareCommand = &command{
	name:    "compare",
	args:    "<scene.yaml | file.sculpt.yaml | file.cad.yaml | file.assembly.yaml | model.glb|.obj|.stl> [file.reference.yaml]",
	summary: "Compare a model's silhouettes with orthographic reference images at the reference's own scale: IoU, extents and over/under regions attributed to parts",
	define:  defineCompare,
}

// compareMaxRegions is how many over and under regions each view lists, largest first.
const compareMaxRegions = 16

// compareMaskMin and compareMaskMax bound the share of the rectangle a sensible reference mask covers; outside them reference-mask warns.
const (
	compareMaskMin = 0.005
	compareMaskMax = 0.95
)

type compareResult struct {
	result
	Input       string        `json:"input"`
	Reference   string        `json:"reference"`
	File        string        `json:"file,omitempty"`
	GOARCH      string        `json:"goarch"`
	PixelSHA256 string        `json:"pixelSha256,omitempty"`
	Views       []compareView `json:"views"`
	// Suggest is the kiln fit -vary flags -suggest derived, when it was given.
	Suggest *fitSuggestion `json:"suggest,omitempty"`
}

// compareView is one view's comparison; every length is in metres and every area in square metres, keyed by world axis.
type compareView struct {
	View           string             `json:"view"`
	Image          string             `json:"image"`
	Width          int                `json:"width"`
	Height         int                `json:"height"`
	MetresPerPixel float64            `json:"metresPerPixel"`
	Axes           compareAxes        `json:"axes"`
	IoU            float64            `json:"iou"`
	Area           compareArea        `json:"area"`
	Extent         map[string]extent2 `json:"extent"`
	Edges          map[string]float64 `json:"edges"`
	Size           map[string]float64 `json:"size"`
	CentroidDelta  map[string]float64 `json:"centroidDelta"`
	Regions        []compareRegion    `json:"regions"`
	RegionsOmitted int                `json:"regionsOmitted"`
}

// compareAxes names the world directions of the image's right and up, such as "+x" and "-z".
type compareAxes struct {
	Right string `json:"right"`
	Up    string `json:"up"`
}

type compareArea struct {
	Reference    float64 `json:"reference"`
	Model        float64 `json:"model"`
	Delta        float64 `json:"delta"`
	DeltaPercent float64 `json:"deltaPercent"`
}

// extent2 is the reference's and the model's [min, max] on one world axis; a side whose mask is empty is null.
type extent2 struct {
	Reference *[2]float64 `json:"reference"`
	Model     *[2]float64 `json:"model"`
}

type compareRegion struct {
	ID    int     `json:"id"`
	Kind  string  `json:"kind"`
	Area  float64 `json:"area"`
	Depth float64 `json:"depth"`
	// Pixel is the region's deepest pixel in the reference rectangle, where the overlay draws its id.
	Pixel    [2]int             `json:"pixel"`
	Centroid map[string]float64 `json:"centroid"`
	// Direction is a unit in-plane world vector from the nearest pixel of the other mask to the deepest pixel: where the model sticks out for an over region, where it must grow for an under one.
	Direction map[string]float64 `json:"direction,omitempty"`
	Part      *comparePart       `json:"part,omitempty"`
	// Mirror is the id of the region that is this one's mirror image across a mirrored sculpt's plane, which names the same primitives.
	Mirror int `json:"mirror,omitempty"`
}

// comparePart is what a region is attributed to, read at a model pixel: the scene object, or the sculpt primitives nearest the surface point.
type comparePart struct {
	Object string `json:"object,omitempty"`
	// Ambiguous lists every object whose id colour is the pixel's, when more than one is.
	Ambiguous  []string                    `json:"ambiguous,omitempty"`
	Primitives []scenesculpt.SculptNearest `json:"primitives,omitempty"`
	// Point is the surface point the attribution was read at.
	Point *scenecore2.Vec `json:"point,omitempty"`
	// Side is the side of a mirrored sculpt's mirror plane the point is on, such as "+x" or "-x".
	Side string `json:"side,omitempty"`
}

// referenceView is one decoded view of the reference file, ready to compare.
type referenceView struct {
	index int
	spec  scenecore5.ReferenceView
	img   image.Image
	rect  image.Rectangle
	mask  mediacore.Mask
}

// directRefFlags holds the direct orthographic reference-image flags shared by kiln compare and kiln fit.
type directRefFlags struct {
	front  string
	right  string
	side   string
	left   string
	back   string
	top    string
	bottom string
	height float64
}

func (f *directRefFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&f.front, "ref-front", "", "direct front-view orthographic reference PNG/JPEG `file` (alternative to *.reference.yaml)")
	fs.StringVar(&f.right, "ref-right", "", "direct right-view orthographic reference PNG/JPEG `file` (alternative to *.reference.yaml)")
	fs.StringVar(&f.side, "ref-side", "", "alias for -ref-right: direct side-view orthographic reference PNG/JPEG `file`")
	fs.StringVar(&f.left, "ref-left", "", "direct left-view orthographic reference PNG/JPEG `file` (alternative to *.reference.yaml)")
	fs.StringVar(&f.back, "ref-back", "", "direct back-view orthographic reference PNG/JPEG `file` (alternative to *.reference.yaml)")
	fs.StringVar(&f.top, "ref-top", "", "direct top-view orthographic reference PNG/JPEG `file` (alternative to *.reference.yaml)")
	fs.StringVar(&f.bottom, "ref-bottom", "", "direct bottom-view orthographic reference PNG/JPEG `file` (alternative to *.reference.yaml)")
	fs.Float64Var(&f.height, "ref-height", 0, "optional physical model height in `metres` to pin scale for direct -ref-* images")
}

func (f *directRefFlags) any() bool {
	return f.front != "" || f.right != "" || f.side != "" || f.left != "" || f.back != "" || f.top != "" || f.bottom != ""
}

func (f *directRefFlags) validate() error {
	if f.right != "" && f.side != "" {
		return usagef("pass either -ref-right or -ref-side, not both")
	}
	if math.IsNaN(f.height) || math.IsInf(f.height, 0) || f.height < 0 {
		return usagef("-ref-height must be a positive number in metres, got %v", f.height)
	}
	if f.height > 0 && !f.any() {
		return usagef("-ref-height requires at least one direct -ref-* image flag")
	}
	return nil
}

// args is the direct reference flags as kiln fit takes them, in entries order, with -ref-height when set.
func (f *directRefFlags) args() []string {
	var out []string
	for _, e := range f.entries() {
		out = append(out, "-ref-"+e.view, e.path)
	}
	if f.height > 0 {
		out = append(out, "-ref-height", strconv.FormatFloat(f.height, 'f', -1, 64))
	}
	return out
}

func (f *directRefFlags) entries() []struct{ view, path string } {
	right := f.right
	if right == "" {
		right = f.side
	}
	ordered := []struct{ view, path string }{
		{scenecore4.ViewFront, f.front},
		{scenecore4.ViewRight, right},
		{scenecore4.ViewLeft, f.left},
		{scenecore4.ViewBack, f.back},
		{scenecore4.ViewTop, f.top},
		{scenecore4.ViewBottom, f.bottom},
	}
	var out []struct{ view, path string }
	for _, e := range ordered {
		if e.path != "" {
			out = append(out, e)
		}
	}
	return out
}

// loadViews decodes each direct -ref-* image and derives deterministic orthographic framing
// from modelBounds (and f.height when specified) and the reference mask's foreground bounds.
func (f *directRefFlags) loadViews(modelBounds math3d.AABB) ([]referenceView, []diag.Diagnostic) {
	entries := f.entries()
	views := make([]referenceView, 0, len(entries))
	var ds []diag.Diagnostic

	dx := float64(modelBounds.Max.X - modelBounds.Min.X)
	dy := float64(modelBounds.Max.Y - modelBounds.Min.Y)
	dz := float64(modelBounds.Max.Z - modelBounds.Min.Z)
	midX := float64(modelBounds.Min.X+modelBounds.Max.X) * 0.5
	midY := float64(modelBounds.Min.Y+modelBounds.Max.Y) * 0.5
	midZ := float64(modelBounds.Min.Z+modelBounds.Max.Z) * 0.5

	for i, e := range entries {
		img, err := readImage(e.path)
		if err != nil {
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Error, Code: diag.CodeReferenceInvalid, Stage: diag.StageCompare, File: e.path, Field: "ref-" + e.view,
				Message: fmt.Sprintf("cannot read the %s reference image: %v", e.view, err),
				Fix:     "point -ref-" + e.view + " at a readable PNG or JPEG file",
			})
			continue
		}
		rect := img.Bounds()
		if rect.Dx() > scenecore3.ReferenceMaxSide || rect.Dy() > scenecore3.ReferenceMaxSide {
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Error, Code: diag.CodeReferenceInvalid, Stage: diag.StageCompare, File: e.path, Field: "ref-" + e.view,
				Message: fmt.Sprintf("the image %s is %dx%d, more than %d px a side", e.path, rect.Dx(), rect.Dy(), scenecore3.ReferenceMaxSide),
				Fix:     fmt.Sprintf("downscale the image to at most %d px a side", scenecore3.ReferenceMaxSide),
			})
			continue
		}
		mask, _ := mediacore.ReferenceMask(img, rect, nil)
		minX, minY, maxX, maxY, ok := maskBounds(mask)
		if !ok {
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Error, Code: diag.CodeReferenceInvalid, Stage: diag.StageCompare, File: e.path, Field: "ref-" + e.view,
				Message: fmt.Sprintf("the %s reference image %s has no foreground silhouette", e.view, e.path),
				Fix:     "give the image an alpha channel or a uniform background colour around the subject",
			})
			continue
		}

		refW := float64(maxX - minX)
		refH := float64(maxY - minY)
		var modelR, modelU float64
		var anchorPx []float64
		var anchorPt []float64
		switch e.view {
		case scenecore4.ViewFront, scenecore4.ViewBack:
			modelR, modelU = dx, dy
			anchorPx = []float64{float64(minX+maxX) * 0.5, float64(maxY)}
			anchorPt = []float64{midX, float64(modelBounds.Min.Y), midZ}
		case scenecore4.ViewRight, scenecore4.ViewLeft:
			modelR, modelU = dz, dy
			anchorPx = []float64{float64(minX+maxX) * 0.5, float64(maxY)}
			anchorPt = []float64{midX, float64(modelBounds.Min.Y), midZ}
		default: // top, bottom
			modelR, modelU = dx, dz
			anchorPx = []float64{float64(minX+maxX) * 0.5, float64(minY+maxY) * 0.5}
			anchorPt = []float64{midX, midY, midZ}
		}

		var mpp float64
		if f.height > 0 {
			if e.view == scenecore4.ViewTop || e.view == scenecore4.ViewBottom {
				if dy > 1e-9 && modelU > 1e-9 {
					mpp = (modelU * (f.height / dy)) / refH
				} else {
					mpp = f.height / refH
				}
			} else {
				mpp = f.height / refH
			}
		} else {
			var mppR, mppU float64
			if modelR > 1e-9 {
				mppR = modelR / refW
			}
			if modelU > 1e-9 {
				mppU = modelU / refH
			}
			mpp = max(mppR, mppU)
			if !(mpp > 0) {
				mpp = 1.0 / max(refW, refH)
			}
		}

		views = append(views, referenceView{
			index: i,
			spec: scenecore5.ReferenceView{
				View:           e.view,
				Image:          e.path,
				MetresPerPixel: mpp,
				Anchor: scenecore3.ReferenceAnchor{
					Pixel: anchorPx,
					Point: anchorPt,
				},
			},
			img:  img,
			rect: rect,
			mask: mask,
		})
	}
	return views, ds
}

func maskBounds(m mediacore.Mask) (minX, minY, maxX, maxY int, ok bool) {
	minX, minY = m.W, m.H
	for y := range m.H {
		row := y * m.W
		for x := range m.W {
			if m.Bits[row+x] {
				if x < minX {
					minX = x
				}
				if x+1 > maxX {
					maxX = x + 1
				}
				if y < minY {
					minY = y
				}
				if y+1 > maxY {
					maxY = y + 1
				}
				ok = true
			}
		}
	}
	return minX, minY, maxX, maxY, ok
}

func isStandaloneModelPath(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".glb", ".gltf", ".obj", ".stl":
		return true
	}
	return false
}

func compareStem(inPath string) string {
	switch {
	case isSculptPath(inPath):
		return strings.TrimSuffix(sceneBase(inPath), ".sculpt")
	case isCADFile(inPath):
		return strings.TrimSuffix(sceneBase(inPath), ".cad")
	case isAssemblyFile(inPath):
		return strings.TrimSuffix(sceneBase(inPath), ".assembly")
	case isStandaloneModelPath(inPath):
		return strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
	default:
		return sceneBase(inPath)
	}
}

func defineCompare(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out     string
		target  string
		suggest bool
		asJSON  bool
		direct  directRefFlags
	)
	fs.StringVar(&out, "o", "", "output overlay sheet PNG `file` (default out/<input name>-compare.png)")
	fs.StringVar(&target, "target", "", "compare only this object or part `id` and its descendants (scenes, CAD, assemblies and models); use it when a scene has a ground or backdrop")
	fs.BoolVar(&suggest, "suggest", false, "for a sculpt, derive the kiln fit -vary flags that can close the regions: each region's primitive's position and size along the region's direction, with a DELTA of 1.5 times its depth")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	direct.register(fs)
	var params paramFlag
	fs.Var(&params, "param", cadParamUsage)
	return func(args []string) error {
		if err := direct.validate(); err != nil {
			return err
		}
		useDirect := direct.any()
		var inPath, refPath string
		switch {
		case useDirect:
			if len(args) != 1 {
				return usagef("compare with -ref-* flags takes one input file, got %d arguments", len(args))
			}
			inPath = args[0]
		case len(args) == 2:
			inPath, refPath = args[0], args[1]
		default:
			return usagef("compare takes an input file and a *.reference.yaml file (or one input file with -ref-front/-ref-side/... flags), got %d arguments", len(args))
		}
		lower := strings.ToLower(inPath)
		isSculpt := isSculptPath(inPath)
		isCAD := isCADFile(inPath)
		isAssembly := isAssemblyFile(inPath)
		isModel := isStandaloneModelPath(inPath)
		if strings.HasSuffix(lower, ".reference.yaml") || strings.HasSuffix(lower, ".reference.yml") {
			return usagef("%q is a reference file: pass the model, scene, CAD, assembly or sculpt file first and the reference second", inPath)
		}
		if err := requireCADForParams(params, inPath); err != nil {
			return err
		}
		if isSculpt && target != "" {
			return usagef("-target picks a scene object; a sculpt is compared whole")
		}
		if suggest && !isSculpt {
			return usagef("-suggest derives kiln fit flags from the sculpt primitives compare attributes regions to; a scene, CAD model, assembly or asset has none, so name a CAD model's params with kiln fit -vary")
		}
		if out == "" {
			out = filepath.Join("out", compareStem(inPath)+"-compare.png")
		}
		doc := compareResult{
			result:    result{Version: jsonVersion, Command: "compare"},
			Input:     inPath,
			Reference: refPath,
			GOARCH:    runtime.GOARCH,
			Views:     []compareView{},
		}

		var (
			refData []byte
			views   []referenceView
			ds      []diag.Diagnostic
		)
		if !useDirect {
			var err error
			refData, err = os.ReadFile(refPath)
			if err != nil {
				return err
			}
			var refDoc *scenecore6.ReferenceDoc
			refDoc, ds = sceneparams.ParseReference(refPath, refData)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if refDoc == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
			views, ds = loadReferenceViews(refPath, refData, refDoc)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(doc.Diagnostics) {
				return a.finish(asJSON, &doc, &doc.result)
			}
		}

		var (
			m   compareModel
			err error
		)
		switch {
		case isSculpt:
			m, ds, err = loadSculptModel(inPath)
		case isCAD:
			m, ds, err = loadCADModel(inPath, target, params)
		case isAssembly:
			m, ds, err = loadAssemblyCompareModel(inPath, target)
		case isModel:
			m, ds, err = loadStandaloneCompareModel(inPath, target)
		default:
			m, ds, err = loadSceneModel(inPath, target)
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if err != nil {
			return err
		}
		if m == nil || diag.HasErrors(doc.Diagnostics) {
			return a.finish(asJSON, &doc, &doc.result)
		}
		defer m.close()

		if useDirect {
			views, ds = direct.loadViews(m.bounds())
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(doc.Diagnostics) {
				return a.finish(asJSON, &doc, &doc.result)
			}
		}

		tiles := make([]*image.RGBA, 0, len(views))
		labels := make([]string, 0, len(views))
		for _, rv := range views {
			w, h := rv.rect.Dx(), rv.rect.Dy()
			cam, err := scenecore6.ReferenceCamera(rv.spec.View, w, h, rv.spec.MetresPerPixel, rv.spec.Anchor.AnchorPixel(), rv.spec.Anchor.AnchorPoint(), m.bounds())
			if err != nil {
				return err
			}
			mask, err := m.silhouette(cam, w, h)
			if err != nil {
				return err
			}
			diagFile := refPath
			field := fmt.Sprintf("views[%d]", rv.index)
			imgField := field + ".image"
			if useDirect {
				diagFile = rv.spec.Image
				field = "ref-" + rv.spec.View
				imgField = field
			}
			share := float64(rv.mask.Count()) / float64(w*h)
			if share < compareMaskMin || share > compareMaskMax {
				var line, col int
				if !useDirect {
					line, col = loaderr.FindField(refData, imgField)
				}
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Warning, Code: diag.CodeReferenceMask, Stage: diag.StageCompare, File: diagFile, Line: line, Column: col, Field: imgField,
					Message: fmt.Sprintf("the %s reference's silhouette covers %.1f%% of its rectangle, so the background was probably not separated from the subject", rv.spec.View, share*100),
					Fix:     "give the image an alpha channel, set background to the colour around the subject, or close the subject's outline so the background fill cannot leak inside",
				})
			}
			if empty := mask.Count() == 0; empty || mask.TouchesBorder() {
				var line, col int
				if !useDirect {
					line, col = loaderr.FindField(refData, field)
				}
				what := "the model"
				if target != "" {
					what = fmt.Sprintf("%q", target)
				}
				msg := fmt.Sprintf("%s reaches the edge of the %s view, so its area and extent are cut off there", what, rv.spec.View)
				fix := "widen rect or lower metresPerPixel so the whole model fits, or check the anchor"
				if empty {
					msg = fmt.Sprintf("none of %s falls inside the %s view, so nothing was compared", what, rv.spec.View)
					fix = "check that anchor.pixel is inside the rectangle (it counts from rect's top-left corner), that anchor.point lies on the model, and that metresPerPixel is metres, not millimetres or centimetres"
				}
				if target == "" && !isSculpt && !isCAD && !isAssembly && !isModel {
					fix += "; pass -target with the subject's id when the scene has a ground or backdrop"
				}
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Warning, Code: diag.CodeReferenceClipped, Stage: diag.StageCompare, File: diagFile, Line: line, Column: col, Field: field,
					Message: msg,
					Fix:     fix,
				})
			}
			c, v := compareView1(m, rv, cam, mask)
			doc.Views = append(doc.Views, v)
			tiles = append(tiles, mediacore.DrawSilhouetteOverlay(rv.img, rv.rect, mask, rv.mask, c))
			labels = append(labels, fmt.Sprintf("%s IOU %.2f", strings.ToUpper(rv.spec.View), c.IoU))
		}
		if suggest {
			sm := m.(*sculptModel)
			sg := suggestVary(sm.doc, sm.data, doc.Views, fitMaxParams)
			doc.Suggest = &sg
		}
		sheet := mediacore.LabeledSheet(padTiles(tiles), labels, min(3, len(tiles)))
		if err := writePNGFile(out, sheet); err != nil {
			return err
		}
		doc.File = out
		doc.PixelSHA256 = renderanime.PixelHash(sheet)
		diag.Sort(doc.Diagnostics)
		if !asJSON {
			fmt.Fprintln(a.stdout, out)
			for _, v := range doc.Views {
				fmt.Fprintln(a.stdout, compareLine(v))
			}
			if doc.Suggest != nil && len(doc.Suggest.Vary) > 0 {
				refArgs := []string{"-ref", refPath}
				if useDirect {
					refArgs = direct.args()
				}
				fmt.Fprintln(a.stdout, fitCommandLine(inPath, refArgs, doc.Suggest.Vary))
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// compareView1 compares the model's mask in rv's view, rendered by cam, with the reference's and attributes each region to the model's part there.
func compareView1(m compareModel, rv referenceView, cam *scene3d.Camera, mask mediacore.Mask) (*mediacore.MaskComparison, compareView) {
	c := mediacore.CompareMasks(mask, rv.mask, compareMaxRegions)
	v := newCompareView(rv, cam, c)
	for k, r := range c.Regions {
		v.Regions[k].Part = m.attribute(cam, mask.W, mask.H, r.Attribution)
	}
	if sm, ok := m.(*sculptModel); ok {
		sm.pairMirrors(&v)
	}
	return c, v
}

// pairMirrors, for a sculpt that mirrors on one of the view's axes, marks each region's part with the side of the mirror plane its point is on, and pairs each region with its mirror image: the region of the same kind whose centroid mirrors its own within 2 pixels and whose area is within a fifth of its own. The smaller of a pair (the later in the list) then takes the larger's attribution, reflected: the same primitives, each with mirrored flipped, and the reflected point. So both halves of a symmetric mismatch name the same authored primitive, rather than whichever primitive a tie at two deepest pixels that do not quite mirror happened to favour. A pair is left as attributed when the larger's primitives include one that does not mirror, whose reflection is not part of the sculpt.
func (s *sculptModel) pairMirrors(v *compareView) {
	axis := strings.ToLower(strings.TrimSpace(s.doc.Mirror))
	if axis == "" || (axis != v.Axes.Right[1:] && axis != v.Axes.Up[1:]) {
		return
	}
	c := int(axis[0] - 'x')
	other := v.Axes.Up[1:]
	if axis == other {
		other = v.Axes.Right[1:]
	}
	for i := range v.Regions {
		if p := v.Regions[i].Part; p != nil && p.Point != nil {
			p.Side = "+" + axis
			if p.Point[c] < 0 {
				p.Side = "-" + axis
			}
		}
	}
	tol := 2 * v.MetresPerPixel
	paired := make([]bool, len(v.Regions))
	for i := range v.Regions {
		a := &v.Regions[i]
		if paired[i] || math.Abs(a.Centroid[axis]) <= tol {
			continue
		}
		best, bestErr := -1, 0.0
		for j := i + 1; j < len(v.Regions); j++ {
			b := &v.Regions[j]
			if paired[j] || b.Kind != a.Kind || math.Abs(b.Area-a.Area) > 0.2*max(a.Area, b.Area) {
				continue
			}
			e := math.Hypot(a.Centroid[axis]+b.Centroid[axis], a.Centroid[other]-b.Centroid[other])
			if e <= tol && (best < 0 || e < bestErr) {
				best, bestErr = j, e
			}
		}
		if best < 0 {
			continue
		}
		paired[i], paired[best] = true, true
		a.Mirror, v.Regions[best].Mirror = v.Regions[best].ID, a.ID
		if part := s.reflectPart(a.Part, c, axis); part != nil {
			v.Regions[best].Part = part
		}
	}
}

// reflectPart is part reflected across the mirror plane on axis c: its point reflected and each primitive's mirrored flipped, or nil when part names a primitive that does not mirror.
func (s *sculptModel) reflectPart(part *comparePart, c int, axis string) *comparePart {
	if part == nil || part.Point == nil {
		return nil
	}
	out := &comparePart{Primitives: make([]scenesculpt.SculptNearest, len(part.Primitives))}
	for k, n := range part.Primitives {
		i, ok := suggestPrimIndex(n.Path)
		if !ok || i >= len(s.doc.Primitives) || (s.doc.Primitives[i].Mirror != nil && !*s.doc.Primitives[i].Mirror) {
			return nil
		}
		n.Mirrored = !n.Mirrored
		out.Primitives[k] = n
	}
	pt := *part.Point
	pt[c] = -pt[c]
	out.Point = &pt
	out.Side = "+" + axis
	if pt[c] < 0 {
		out.Side = "-" + axis
	}
	return out
}

// loadReferenceViews reads every view's image, checks its rectangle and background, and takes its mask. A problem with an image is a reference-invalid error on its line.
func loadReferenceViews(refPath string, data []byte, doc *scenecore6.ReferenceDoc) ([]referenceView, []diag.Diagnostic) {
	var views []referenceView
	var ds []diag.Diagnostic
	for i, v := range doc.Views {
		field := func(key string) string { return fmt.Sprintf("views[%d].%s", i, key) }
		path := v.Image
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(refPath), filepath.FromSlash(path))
		}
		img, err := readImage(path)
		if err != nil {
			ds = append(ds, scenecore3.ReferenceDiagnostic(refPath, data, field("image"), "point image at a PNG or JPEG file, relative to the reference file", "cannot read the %s image: %v", v.View, err))
			continue
		}
		b := img.Bounds()
		rect := b
		if v.Rect != nil {
			rect = image.Rect(v.Rect[0], v.Rect[1], v.Rect[0]+v.Rect[2], v.Rect[1]+v.Rect[3]).Add(b.Min)
			if !rect.In(b) {
				ds = append(ds, scenecore3.ReferenceDiagnostic(refPath, data, field("rect"), fmt.Sprintf("keep rect inside the %dx%d image", b.Dx(), b.Dy()), "rect %v reaches outside the %dx%d image %s", v.Rect, b.Dx(), b.Dy(), v.Image))
				continue
			}
		} else if b.Dx() > scenecore3.ReferenceMaxSide || b.Dy() > scenecore3.ReferenceMaxSide {
			ds = append(ds, scenecore3.ReferenceDiagnostic(refPath, data, field("image"), fmt.Sprintf("crop the view with rect, or downscale the image to at most %d px a side and scale metresPerPixel with it", scenecore3.ReferenceMaxSide), "the image %s is %dx%d, more than %d px a side", v.Image, b.Dx(), b.Dy(), scenecore3.ReferenceMaxSide))
			continue
		}
		var bg *color.RGBA
		if v.Background != "" {
			c, err := parseHexColor(v.Background)
			if err != nil {
				ds = append(ds, scenecore3.ReferenceDiagnostic(refPath, data, field("background"), "write the colour as '#rrggbb'", "%v", err))
				continue
			}
			bg = &c
		}
		mask, _ := mediacore.ReferenceMask(img, rect, bg)
		views = append(views, referenceView{index: i, spec: v, img: img, rect: rect, mask: mask})
	}
	return views, ds
}

// readImage decodes a PNG or JPEG file.
func readImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return img, nil
}

// compareModel is the model a reference is compared with: a scene drawn through the object-ID pass, or a sculpt's field.
type compareModel interface {
	bounds() math3d.AABB
	// silhouette renders the model's mask in a w x h view of cam and keeps what attribute reads.
	silhouette(cam *scene3d.Camera, w, h int) (mediacore.Mask, error)
	// attribute names the part at pixel px of the last silhouette.
	attribute(cam *scene3d.Camera, w, h int, px image.Point) *comparePart
	close()
}

// sculptModel compares a sculpt through its exact field silhouette, in sculpt space.
type sculptModel struct {
	doc   *scenesculpt.SculptDoc
	field *sceneclothedit2.SculptField
	data  []byte
	depth []float64
}

func loadSculptModel(path string) (compareModel, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	parsed, ds := sceneparams.ParseSculpt(path, raw)
	if len(ds) > 0 {
		return nil, ds, nil
	}
	field, err := sceneclothedit2.CompileSculpt(parsed, 0)
	if err != nil {
		return nil, []diag.Diagnostic{scenesculpt.SculptDiagnostic(path, raw, err)}, nil
	}
	ds = append(ds, sceneclothedit2.SculptThinDiagnostics(path, raw, field)...)
	ds = append(ds, sceneclothedit2.SculptColorBlendDiagnostics(path, raw, field)...)
	ds = append(ds, sceneclothedit2.SculptGroupDiagnostics(path, raw, field)...)
	return &sculptModel{doc: parsed, field: field, data: raw}, ds, nil
}

func (s *sculptModel) bounds() math3d.AABB { return s.field.Bounds() }

func (s *sculptModel) silhouette(cam *scene3d.Camera, w, h int) (mediacore.Mask, error) {
	bits, depth := s.field.Silhouette(cam, w, h)
	s.depth = depth
	return mediacore.Mask{W: w, H: h, Bits: bits}, nil
}

func (s *sculptModel) attribute(cam *scene3d.Camera, w, h int, px image.Point) *comparePart {
	t := s.depth[px.Y*w+px.X]
	if math.IsNaN(t) {
		return nil
	}
	o, d := scenecore5.OrthoPixelRay(cam, w, h, float64(px.X)+0.5, float64(px.Y)+0.5)
	p := [3]float64{o[0] + d[0]*t, o[1] + d[1]*t, o[2] + d[2]*t}
	near := s.field.NearestPrimitives(p, 2)
	for i := range near {
		near[i].Line, _ = scenesculpt.SculptFieldLine(s.data, near[i].Path)
		near[i].Distance = r4f(near[i].Distance)
	}
	return &comparePart{Primitives: near, Point: &scenecore2.Vec{r4f(p[0]), r4f(p[1]), r4f(p[2])}}
}

func (s *sculptModel) close() {}

// cadModel compares a compiled *.cad.yaml assembly via exact double-precision orthographic triangle rasterization.
type cadModel struct {
	asm     *cadcompile.CompiledAssembly
	depth   []float64
	partIdx []int32
}

func loadCADModel(path, target string, params paramFlag) (compareModel, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	parsed, ds := cadcore.Parse(path, raw)
	if diag.HasErrors(ds) || parsed == nil {
		return nil, ds, nil
	}
	if ods := (cadOverrides{values: params}).apply(parsed, path); len(ods) > 0 {
		return nil, append(ds, ods...), nil
	}
	asm, compDiags := compileCAD(parsed)
	ds = append(ds, compDiags...)
	if diag.HasErrors(ds) || asm == nil {
		return nil, ds, nil
	}
	if target != "" {
		var kept []cadcompile.CompiledPart
		b := cadcore.EmptyBBox()
		for _, p := range asm.Parts {
			if p.Name == target || strings.HasPrefix(p.Name, target+"/") {
				kept = append(kept, p)
				b.ExpandBox(p.Bounds)
			}
		}
		if len(kept) == 0 {
			return nil, ds, usagef("-target: no CAD part named %q", target)
		}
		filtered := *asm
		filtered.Parts = kept
		filtered.Bounds = b
		asm = &filtered
	}
	if len(asm.Parts) == 0 || asm.Bounds.IsEmpty() {
		return nil, append(ds, emptyRenderDiag(path, nil, renderlookdev.Stats{})), nil
	}
	return &cadModel{asm: asm}, ds, nil
}

func (c *cadModel) bounds() math3d.AABB { return c.asm.AABB() }

func (c *cadModel) silhouette(cam *scene3d.Camera, w, h int) (mediacore.Mask, error) {
	bits, depth, partIdx := c.asm.Silhouette(cam, w, h)
	c.depth = depth
	c.partIdx = partIdx
	return mediacore.Mask{W: w, H: h, Bits: bits}, nil
}

func (c *cadModel) attribute(cam *scene3d.Camera, w, h int, px image.Point) *comparePart {
	idx := px.Y*w + px.X
	if idx < 0 || idx >= len(c.partIdx) || c.partIdx[idx] < 0 {
		return nil
	}
	pi := int(c.partIdx[idx])
	t := c.depth[idx]
	part := &comparePart{Object: c.asm.Parts[pi].Name}
	if !math.IsNaN(t) {
		o, d := scenecore5.OrthoPixelRay(cam, w, h, float64(px.X)+0.5, float64(px.Y)+0.5)
		p := [3]float64{o[0] + d[0]*t, o[1] + d[1]*t, o[2] + d[2]*t}
		part.Point = &scenecore2.Vec{r4f(p[0]), r4f(p[1]), r4f(p[2])}
	}
	return part
}

func (c *cadModel) close() {}

// loadAssemblyCompareModel compiles a *.assembly.yaml into a *scene.Scene for silhouette comparison (see loadAssemblyGeometry).
func loadAssemblyCompareModel(inPath, target string) (compareModel, []diag.Diagnostic, error) {
	sc, _, _, ds, err := loadAssemblyGeometry(inPath, scenecore3.Vars{})
	if err != nil || sc == nil {
		return nil, ds, err
	}
	return newSceneCompareModel(inPath, sc, target, ds)
}

// loadAssemblyGeometry compiles a *.assembly.yaml, with vars replacing its params and seed, into a *scene.Scene of its geometry, tagging each part's drawables with its assembly part ID (or partID/subpart for multi-part CAD entries) without running expensive procedural PBR texture synthesis. The scene is nil when a diagnostic is an error.
func loadAssemblyGeometry(inPath string, vars scenecore3.Vars) (*sceneclothedit1.Scene, *sceneassembly.AssemblyDoc, []byte, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(inPath)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	asmDoc, ds := sceneassembly.ParseAssemblyVars(inPath, raw, vars)
	if diag.HasErrors(ds) || asmDoc == nil {
		return nil, nil, raw, ds, nil
	}
	baseDir := filepath.Dir(inPath)
	resolvePartPath := func(rel string) string {
		if filepath.IsAbs(rel) {
			return rel
		}
		return filepath.Join(baseDir, filepath.FromSlash(rel))
	}
	loadedParts := make([]sceneassembly.LoadedAssemblyPart, 0, len(asmDoc.Parts))
	for i, part := range asmDoc.Parts {
		var (
			sc     *sceneclothedit1.Scene
			pdiags []diag.Diagnostic
		)
		// Strip material/bake flags when loading for silhouette comparison only.
		geomPart := part
		geomPart.Material = ""
		geomPart.BakePBR = false
		switch {
		case part.Sculpt != "":
			o := assemblySculptOptions(geomPart)
			o.ColorTexture, o.NormalMap, o.AOMap, o.ORMMap = "off", "off", "off", "off"
			o.Vars = sculptPartVars(inPath, i, part, asmDoc.Seed)
			var b *sculptBuild
			if b, pdiags, err = loadAssemblySculpt(resolvePartPath(part.Sculpt), o); b != nil {
				sc = b.Scene
			}
			locateFields(inPath, raw, pdiags)
		case part.CAD != "":
			sc, _, pdiags, err = loadAssemblyCAD(resolvePartPath(part.CAD), partOverrides(inPath, raw, i, part))
		default:
			sc, pdiags, _, err = loadBakeInput(resolvePartPath(part.Model))
		}
		ds = append(ds, pdiags...)
		if err != nil {
			return nil, nil, raw, ds, fmt.Errorf("part %q: %w", part.ID, err)
		}
		if diag.HasErrors(pdiags) || sc == nil || sc.Built == nil {
			return nil, nil, raw, ds, nil
		}
		// Attribute drawables cleanly to the assembly part ID.
		multi := len(sc.Built.Drawables) > 1
		for _, d := range sc.Built.Drawables {
			if d == nil {
				continue
			}
			if !multi || d.Object == "" || d.Object == part.ID {
				d.Object = part.ID
			} else {
				d.Object = part.ID + "/" + d.Object
			}
		}
		loadedParts = append(loadedParts, sceneassembly.LoadedAssemblyPart{Spec: part, Scene: sc})
	}
	mergedSc, _, rds, err := sceneface.MergeAssemblyParts(inPath, asmDoc.Name, loadedParts)
	ds = append(ds, rds...)
	if err != nil {
		return nil, nil, raw, ds, err
	}
	syncBuiltMeshIDs(mergedSc.Built)
	var nextMat uint32
	for _, d := range mergedSc.Built.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			d.Parts[pi].MaterialID = nextMat
			nextMat++
		}
	}
	mergedSc.Built.Materials = int(nextMat)
	return mergedSc, asmDoc, raw, ds, nil
}

// loadStandaloneCompareModel loads a standalone .glb/.gltf/.obj/.stl model for silhouette comparison,
// preserving named glTF child nodes as drawable Object IDs so regions attribute to model sub-objects.
func loadStandaloneCompareModel(inPath, target string) (compareModel, []diag.Diagnostic, error) {
	sc, ds, _, err := loadBakeInput(inPath)
	if err != nil {
		return nil, nil, err
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return nil, ds, nil
	}
	nameModelNodes(sc)
	return newSceneCompareModel(inPath, sc, target, ds)
}

// nameModelNodes attributes the drawables of an imported model to their named child nodes, so a multi-part .glb has one object per part.
func nameModelNodes(sc *sceneclothedit1.Scene) {
	for _, d := range sc.Built.Drawables {
		if d == nil || d.Node == nil || d.Node.Name == "" {
			continue
		}
		if d.Node.Name != "main" {
			d.Object = d.Node.Name
			if sc.Built.Objects == nil {
				sc.Built.Objects = map[string]*scene3d.Node{}
			}
			if _, exists := sc.Built.Objects[d.Node.Name]; !exists {
				sc.Built.Objects[d.Node.Name] = d.Node
			}
		}
	}
}

func newSceneCompareModel(path string, sc *sceneclothedit1.Scene, target string, ds []diag.Diagnostic) (compareModel, []diag.Diagnostic, error) {
	restore := func() {}
	if target != "" {
		var err error
		if restore, err = scenecore6.ApplyVisibility(sc.Built, []string{target}, nil); err != nil {
			return nil, ds, usagef("-target: %v", err)
		}
	}
	box, ok, err := scenecore8.TargetBounds(sc.Built, target)
	if err != nil {
		restore()
		return nil, ds, usagef("-target: %v", err)
	}
	if !ok {
		restore()
		return nil, append(ds, emptyRenderDiag(path, nil, renderlookdev.Stats{})), nil
	}
	return &sceneModel{sc: sc, box: box, ids: objectIDColors(sc.Built), restore: restore}, ds, nil
}

// sceneModel compares a scene through its exact, single-sampled object-ID pass.
type sceneModel struct {
	sc      *sceneclothedit1.Scene
	box     math3d.AABB
	ids     []idColor
	idImg   *image.RGBA
	restore func()
}

// idColor is one object's id colour, 0xrrggbb; a sorted slice of them is the inverse of the id pass.
type idColor struct {
	rgb uint32
	id  string
}

func loadSceneModel(path, target string) (compareModel, []diag.Diagnostic, error) {
	in, err := loadRenderInputs(path, &common{size: size{W: 960, H: 540}, fps: 30})
	if err != nil {
		return nil, nil, err
	}
	if diag.HasErrors(in.ds) {
		return nil, in.ds, nil
	}
	restore := func() {}
	if target != "" {
		if restore, err = scenecore6.ApplyVisibility(in.sc.Built, []string{target}, nil); err != nil {
			return nil, in.ds, usagef("-target: %v", err)
		}
	}
	box, ok, err := scenecore8.TargetBounds(in.sc.Built, target)
	if err != nil {
		restore()
		return nil, in.ds, usagef("-target: %v", err)
	}
	if !ok {
		restore()
		return nil, append(in.ds, emptyRenderDiag(path, nil, renderlookdev.Stats{})), nil
	}
	return &sceneModel{sc: in.sc, box: box, ids: objectIDColors(in.sc.Built), restore: restore}, in.ds, nil
}

// objectIDColors lists the id colour of every drawn object, sorted by colour then id, so a colour two ids share can be reported as ambiguous.
func objectIDColors(b *scenemodel.Built) []idColor {
	var out []idColor
	add := func(id string) {
		if id != "" {
			out = append(out, idColor{rgb: uint32(scenemodel.ObjectIDColor(id)) >> 8, id: id})
		}
	}
	for _, d := range b.Drawables {
		if d != nil {
			add(d.Object)
		}
	}
	for _, t := range b.TerrainList {
		if t != nil {
			add(t.Object)
		}
	}
	slices.SortFunc(out, func(a, b idColor) int { return cmp.Or(cmp.Compare(a.rgb, b.rgb), strings.Compare(a.id, b.id)) })
	return slices.Compact(out)
}

func (s *sceneModel) bounds() math3d.AABB { return s.box }

func (s *sceneModel) silhouette(cam *scene3d.Camera, w, h int) (mediacore.Mask, error) {
	sess, err := renderanime.NewSession(s.sc.Built, rendercore.Options{W: w, H: h})
	if err != nil {
		return mediacore.Mask{}, err
	}
	defer sess.Close()
	img, err := sess.FramePass(cam, renderpasses.PassID)
	if err != nil {
		return mediacore.Mask{}, err
	}
	s.idImg = img
	mask := mediacore.NewMask(w, h)
	for y := range h {
		for x := range w {
			i := img.PixOffset(x, y)
			// The id pass clears to black and no id colour is black.
			mask.Bits[y*w+x] = img.Pix[i]|img.Pix[i+1]|img.Pix[i+2] != 0
		}
	}
	return mask, nil
}

func (s *sceneModel) attribute(cam *scene3d.Camera, w, h int, px image.Point) *comparePart {
	i := s.idImg.PixOffset(px.X, px.Y)
	rgb := uint32(s.idImg.Pix[i])<<16 | uint32(s.idImg.Pix[i+1])<<8 | uint32(s.idImg.Pix[i+2])
	k, _ := slices.BinarySearchFunc(s.ids, rgb, func(c idColor, v uint32) int { return cmp.Compare(c.rgb, v) })
	var ids []string
	for ; k < len(s.ids) && s.ids[k].rgb == rgb; k++ {
		ids = append(ids, s.ids[k].id)
	}
	part := &comparePart{}
	switch len(ids) {
	case 0:
		return nil
	case 1:
		part.Object = ids[0]
	default:
		part.Ambiguous = ids
	}
	if picks := scenetemple.PickPixels(s.sc, cam, w, h, [][2]int{{px.X, px.Y}}); len(picks) == 1 && picks[0].Hit {
		part.Point = picks[0].Pos
	}
	return part
}

func (s *sceneModel) close() { s.restore() }

// viewFrame maps a view's rectangle pixels to world coordinates: image right and up are the world axes rightAxis and upAxis with signs rightSign and upSign, and pixel edge (ax, ay) is at in-plane coordinates (p·right, p·up).
type viewFrame struct {
	mpp               float64
	ax, ay            float64
	pr, pu            float64
	rightAxis, upAxis string
	rightSign, upSign float64
	rightName, upName string
	rightOpp, upOpp   string
}

func newViewFrame(rv referenceView, cam *scene3d.Camera) viewFrame {
	f := viewFrame{mpp: rv.spec.MetresPerPixel}
	anchor := rv.spec.Anchor.AnchorPixel()
	f.ax, f.ay = anchor[0], anchor[1]
	p := rv.spec.Anchor.AnchorPoint()
	right, up := cam.Right(), cam.Up()
	f.rightAxis, f.rightSign = worldAxis(right)
	f.upAxis, f.upSign = worldAxis(up)
	f.pr = f.rightSign * float64(component(p, f.rightAxis))
	f.pu = f.upSign * float64(component(p, f.upAxis))
	f.rightName, f.rightOpp = signedAxis(f.rightAxis, f.rightSign), signedAxis(f.rightAxis, -f.rightSign)
	f.upName, f.upOpp = signedAxis(f.upAxis, f.upSign), signedAxis(f.upAxis, -f.upSign)
	return f
}

// worldAxis is the world axis v points along and its sign; the reference views' axes are exact world axes.
func worldAxis(v math3d.Vec3) (string, float64) {
	ax, ay, az := math.Abs(float64(v.X)), math.Abs(float64(v.Y)), math.Abs(float64(v.Z))
	switch {
	case ax >= ay && ax >= az:
		return "x", sign(v.X)
	case ay >= az:
		return "y", sign(v.Y)
	}
	return "z", sign(v.Z)
}

func sign(v float32) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

func component(v math3d.Vec3, axis string) float32 {
	switch axis {
	case "x":
		return v.X
	case "y":
		return v.Y
	}
	return v.Z
}

func signedAxis(axis string, s float64) string {
	if s < 0 {
		return "-" + axis
	}
	return "+" + axis
}

// world is the world coordinate on the right axis of image column edge x, and on the up axis of row edge y.
func (f viewFrame) world(x, y float64) (r, u float64) {
	return f.rightSign * (f.pr + (x-f.ax)*f.mpp), f.upSign * (f.pu + (f.ay-y)*f.mpp)
}

// extent is a mask box's [min, max] on the right and up axes.
func (f viewFrame) extent(b *mediacore.MaskBox) (r, u *[2]float64) {
	if b == nil {
		return nil, nil
	}
	r0, u0 := f.world(float64(b.MinX), float64(b.MinY))
	r1, u1 := f.world(float64(b.MaxX), float64(b.MaxY))
	return &[2]float64{r4f(math.Min(r0, r1)), r4f(math.Max(r0, r1))}, &[2]float64{r4f(math.Min(u0, u1)), r4f(math.Max(u0, u1))}
}

func newCompareView(rv referenceView, cam *scene3d.Camera, c *mediacore.MaskComparison) compareView {
	f := newViewFrame(rv, cam)
	mpp2 := f.mpp * f.mpp
	v := compareView{
		View: rv.spec.View, Image: rv.spec.Image, Width: c.W, Height: c.H, MetresPerPixel: f.mpp,
		Axes:           compareAxes{Right: f.rightName, Up: f.upName},
		IoU:            r4f(c.IoU),
		Area:           compareArea{Reference: r4f(float64(c.Reference) * mpp2), Model: r4f(float64(c.Model) * mpp2), Delta: r4f(float64(c.Model-c.Reference) * mpp2)},
		Extent:         map[string]extent2{},
		Edges:          map[string]float64{},
		Size:           map[string]float64{},
		CentroidDelta:  map[string]float64{},
		Regions:        []compareRegion{},
		RegionsOmitted: c.Omitted,
	}
	if c.Reference > 0 {
		v.Area.DeltaPercent = r4f(float64(c.Model-c.Reference) / float64(c.Reference) * 100)
	}
	mr, mu := f.extent(c.ModelBox)
	rr, ru := f.extent(c.ReferenceBox)
	v.Extent[f.rightAxis] = extent2{Reference: rr, Model: mr}
	v.Extent[f.upAxis] = extent2{Reference: ru, Model: mu}
	if c.ModelBox != nil && c.ReferenceBox != nil {
		m, r := c.ModelBox, c.ReferenceBox
		v.Edges[f.rightName] = r4f(float64(m.MaxX-r.MaxX) * f.mpp)
		v.Edges[f.rightOpp] = r4f(float64(r.MinX-m.MinX) * f.mpp)
		v.Edges[f.upName] = r4f(float64(r.MinY-m.MinY) * f.mpp)
		v.Edges[f.upOpp] = r4f(float64(m.MaxY-r.MaxY) * f.mpp)
		v.Size[f.rightAxis] = r4f(float64(m.MaxX-m.MinX) / float64(r.MaxX-r.MinX))
		v.Size[f.upAxis] = r4f(float64(m.MaxY-m.MinY) / float64(r.MaxY-r.MinY))
		mcr, mcu := f.world(c.ModelCentroid[0], c.ModelCentroid[1])
		rcr, rcu := f.world(c.ReferenceCentroid[0], c.ReferenceCentroid[1])
		v.CentroidDelta[f.rightAxis] = r4f(mcr - rcr)
		v.CentroidDelta[f.upAxis] = r4f(mcu - rcu)
	}
	for k, r := range c.Regions {
		cr, cu := f.world(r.Centroid[0], r.Centroid[1])
		reg := compareRegion{
			ID: k + 1, Kind: r.Kind, Area: r4f(float64(r.Pixels) * mpp2), Depth: r4f(r.Depth * f.mpp),
			Pixel:    [2]int{r.Deepest.X, r.Deepest.Y},
			Centroid: map[string]float64{f.rightAxis: r4f(cr), f.upAxis: r4f(cu)},
		}
		dx, dy := float64(r.Deepest.X-r.Site.X), float64(r.Site.Y-r.Deepest.Y)
		if l := math.Hypot(dx, dy); l > 0 {
			reg.Direction = map[string]float64{f.rightAxis: r4f(f.rightSign * dx / l), f.upAxis: r4f(f.upSign * dy / l)}
		}
		v.Regions = append(v.Regions, reg)
	}
	return v
}

// compareLine is a view's one-line summary: IoU, area change and the edge the model misses most by.
func compareLine(v compareView) string {
	s := fmt.Sprintf("%s iou %.3f area %+.1f%%", v.View, v.IoU, v.Area.DeltaPercent)
	sides := []struct{ name, key string }{{"top", v.Axes.Up}, {"bottom", flipAxis(v.Axes.Up)}, {"left", flipAxis(v.Axes.Right)}, {"right", v.Axes.Right}}
	best, bestV := "", 0.0
	for _, sd := range sides {
		if e, ok := v.Edges[sd.key]; ok && math.Abs(e) > math.Abs(bestV) {
			best, bestV = fmt.Sprintf("%s (%s)", sd.name, sd.key), e
		}
	}
	if best != "" {
		s += fmt.Sprintf(" %s %+.3f m", best, bestV)
	}
	return s + fmt.Sprintf(", %d regions", len(v.Regions)+v.RegionsOmitted)
}

func flipAxis(s string) string {
	if t, ok := strings.CutPrefix(s, "+"); ok {
		return "-" + t
	}
	return "+" + strings.TrimPrefix(s, "-")
}

// padTiles grows every tile to the largest width and height among them, padding with the sheet's background, since LabeledSheet takes tiles of one size.
func padTiles(tiles []*image.RGBA) []*image.RGBA {
	w, h := 0, 0
	for _, t := range tiles {
		w, h = max(w, t.Rect.Dx()), max(h, t.Rect.Dy())
	}
	out := make([]*image.RGBA, len(tiles))
	for i, t := range tiles {
		if t.Rect.Dx() == w && t.Rect.Dy() == h {
			out[i] = t
			continue
		}
		p := image.NewRGBA(image.Rect(0, 0, w, h))
		for k := 0; k < len(p.Pix); k += 4 {
			p.Pix[k], p.Pix[k+1], p.Pix[k+2], p.Pix[k+3] = 16, 18, 24, 255
		}
		for y := range t.Rect.Dy() {
			copy(p.Pix[y*p.Stride:y*p.Stride+t.Rect.Dx()*4], t.Pix[y*t.Stride:y*t.Stride+t.Rect.Dx()*4])
		}
		out[i] = p
	}
	return out
}

// r4f rounds v to 4 decimals, without a negative zero.
func r4f(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}
