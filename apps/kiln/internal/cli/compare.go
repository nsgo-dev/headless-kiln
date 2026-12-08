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
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// compareCommand compares a model's orthographic silhouettes with reference images framed by the reference's own scale and anchor.
var compareCommand = &command{
	name:    "compare",
	args:    "<scene.yaml | file.sculpt.yaml> <file.reference.yaml>",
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
}

// comparePart is what a region is attributed to, read at a model pixel: the scene object, or the sculpt primitives nearest the surface point.
type comparePart struct {
	Object string `json:"object,omitempty"`
	// Ambiguous lists every object whose id colour is the pixel's, when more than one is.
	Ambiguous  []string              `json:"ambiguous,omitempty"`
	Primitives []scene.SculptNearest `json:"primitives,omitempty"`
	// Point is the surface point the attribution was read at.
	Point *scene.Vec `json:"point,omitempty"`
}

// referenceView is one decoded view of the reference file, ready to compare.
type referenceView struct {
	index int
	spec  scene.ReferenceView
	img   image.Image
	rect  image.Rectangle
	mask  media.Mask
}

func defineCompare(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		target string
		asJSON bool
	)
	fs.StringVar(&out, "o", "", "output overlay sheet PNG `file` (default out/<input name>-compare.png)")
	fs.StringVar(&target, "target", "", "compare only this scene object `id` and its descendants (scenes only); use it when the scene has a ground or backdrop")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 2 {
			return usagef("compare takes a scene or sculpt file and a reference file, got %d arguments", len(args))
		}
		inPath, refPath := args[0], args[1]
		lower := strings.ToLower(inPath)
		isSculpt := strings.HasSuffix(lower, ".sculpt.yaml") || strings.HasSuffix(lower, ".sculpt.yml")
		if strings.HasSuffix(lower, ".reference.yaml") {
			return usagef("%q is a reference file: pass the scene or sculpt file first and the reference second", inPath)
		}
		if isSculpt && target != "" {
			return usagef("-target picks a scene object; a sculpt is compared whole")
		}
		if out == "" {
			stem := sceneBase(inPath)
			if isSculpt {
				stem = strings.TrimSuffix(stem, ".sculpt")
			}
			out = filepath.Join("out", stem+"-compare.png")
		}
		doc := compareResult{
			result:    result{Version: jsonVersion, Command: "compare"},
			Input:     inPath,
			Reference: refPath,
			GOARCH:    runtime.GOARCH,
			Views:     []compareView{},
		}
		refData, err := os.ReadFile(refPath)
		if err != nil {
			return err
		}
		refDoc, ds := scene.ParseReference(refPath, refData)
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if refDoc == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}
		views, ds := loadReferenceViews(refPath, refData, refDoc)
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(doc.Diagnostics) {
			return a.finish(asJSON, &doc, &doc.result)
		}

		var m compareModel
		if isSculpt {
			m, ds, err = loadSculptModel(inPath)
		} else {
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

		tiles := make([]*image.RGBA, 0, len(views))
		labels := make([]string, 0, len(views))
		for _, rv := range views {
			w, h := rv.rect.Dx(), rv.rect.Dy()
			cam, err := scene.ReferenceCamera(rv.spec.View, w, h, rv.spec.MetresPerPixel, rv.spec.Anchor.AnchorPixel(), rv.spec.Anchor.AnchorPoint(), m.bounds())
			if err != nil {
				return err
			}
			mask, err := m.silhouette(cam, w, h)
			if err != nil {
				return err
			}
			field := fmt.Sprintf("views[%d]", rv.index)
			share := float64(rv.mask.Count()) / float64(w*h)
			if share < compareMaskMin || share > compareMaskMax {
				line, col := loaderr.FindField(refData, field+".image")
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Warning, Code: diag.CodeReferenceMask, Stage: diag.StageCompare, File: refPath, Line: line, Column: col, Field: field + ".image",
					Message: fmt.Sprintf("the %s reference's silhouette covers %.1f%% of its rectangle, so the background was probably not separated from the subject", rv.spec.View, share*100),
					Fix:     "give the image an alpha channel, set background to the colour around the subject, or close the subject's outline so the background fill cannot leak inside",
				})
			}
			if empty := mask.Count() == 0; empty || mask.TouchesBorder() {
				line, col := loaderr.FindField(refData, field)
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
				if target == "" && !isSculpt {
					fix += "; pass -target with the subject's id when the scene has a ground or backdrop"
				}
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Warning, Code: diag.CodeReferenceClipped, Stage: diag.StageCompare, File: refPath, Line: line, Column: col, Field: field,
					Message: msg,
					Fix:     fix,
				})
			}
			c := media.CompareMasks(mask, rv.mask, compareMaxRegions)
			v := newCompareView(rv, cam, c)
			for k, r := range c.Regions {
				v.Regions[k].Part = m.attribute(cam, w, h, r.Attribution)
			}
			doc.Views = append(doc.Views, v)
			tiles = append(tiles, media.DrawSilhouetteOverlay(rv.img, rv.rect, mask, rv.mask, c))
			labels = append(labels, fmt.Sprintf("%s IOU %.2f", strings.ToUpper(rv.spec.View), c.IoU))
		}
		sheet := media.LabeledSheet(padTiles(tiles), labels, min(3, len(tiles)))
		if err := writePNGFile(out, sheet); err != nil {
			return err
		}
		doc.File = out
		doc.PixelSHA256 = render.PixelHash(sheet)
		diag.Sort(doc.Diagnostics)
		if !asJSON {
			fmt.Fprintln(a.stdout, out)
			for _, v := range doc.Views {
				fmt.Fprintln(a.stdout, compareLine(v))
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// loadReferenceViews reads every view's image, checks its rectangle and background, and takes its mask. A problem with an image is a reference-invalid error on its line.
func loadReferenceViews(refPath string, data []byte, doc *scene.ReferenceDoc) ([]referenceView, []diag.Diagnostic) {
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
			ds = append(ds, scene.ReferenceDiagnostic(refPath, data, field("image"), "point image at a PNG or JPEG file, relative to the reference file", "cannot read the %s image: %v", v.View, err))
			continue
		}
		b := img.Bounds()
		rect := b
		if v.Rect != nil {
			rect = image.Rect(v.Rect[0], v.Rect[1], v.Rect[0]+v.Rect[2], v.Rect[1]+v.Rect[3]).Add(b.Min)
			if !rect.In(b) {
				ds = append(ds, scene.ReferenceDiagnostic(refPath, data, field("rect"), fmt.Sprintf("keep rect inside the %dx%d image", b.Dx(), b.Dy()), "rect %v reaches outside the %dx%d image %s", v.Rect, b.Dx(), b.Dy(), v.Image))
				continue
			}
		} else if b.Dx() > scene.ReferenceMaxSide || b.Dy() > scene.ReferenceMaxSide {
			ds = append(ds, scene.ReferenceDiagnostic(refPath, data, field("image"), fmt.Sprintf("crop the view with rect, or downscale the image to at most %d px a side and scale metresPerPixel with it", scene.ReferenceMaxSide), "the image %s is %dx%d, more than %d px a side", v.Image, b.Dx(), b.Dy(), scene.ReferenceMaxSide))
			continue
		}
		var bg *color.RGBA
		if v.Background != "" {
			c, err := parseHexColor(v.Background)
			if err != nil {
				ds = append(ds, scene.ReferenceDiagnostic(refPath, data, field("background"), "write the colour as '#rrggbb'", "%v", err))
				continue
			}
			bg = &c
		}
		mask, _ := media.ReferenceMask(img, rect, bg)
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
	silhouette(cam *scene3d.Camera, w, h int) (media.Mask, error)
	// attribute names the part at pixel px of the last silhouette.
	attribute(cam *scene3d.Camera, w, h int, px image.Point) *comparePart
	close()
}

// sculptModel compares a sculpt through its exact field silhouette, in sculpt space.
type sculptModel struct {
	field *scene.SculptField
	data  []byte
	depth []float64
}

func loadSculptModel(path string) (compareModel, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	parsed, ds := scene.ParseSculpt(path, raw)
	if len(ds) > 0 {
		return nil, ds, nil
	}
	field, err := scene.CompileSculpt(parsed, 0)
	if err != nil {
		return nil, []diag.Diagnostic{scene.SculptDiagnostic(path, raw, err)}, nil
	}
	ds = append(ds, scene.SculptThinDiagnostics(path, raw, field)...)
	ds = append(ds, scene.SculptColorBlendDiagnostics(path, raw, field)...)
	ds = append(ds, scene.SculptGroupDiagnostics(path, raw, field)...)
	return &sculptModel{field: field, data: raw}, ds, nil
}

func (s *sculptModel) bounds() math3d.AABB { return s.field.Bounds() }

func (s *sculptModel) silhouette(cam *scene3d.Camera, w, h int) (media.Mask, error) {
	bits, depth := s.field.Silhouette(cam, w, h)
	s.depth = depth
	return media.Mask{W: w, H: h, Bits: bits}, nil
}

func (s *sculptModel) attribute(cam *scene3d.Camera, w, h int, px image.Point) *comparePart {
	t := s.depth[px.Y*w+px.X]
	if math.IsNaN(t) {
		return nil
	}
	o, d := scene.OrthoPixelRay(cam, w, h, float64(px.X)+0.5, float64(px.Y)+0.5)
	p := [3]float64{o[0] + d[0]*t, o[1] + d[1]*t, o[2] + d[2]*t}
	near := s.field.NearestPrimitives(p, 2)
	for i := range near {
		near[i].Line, _ = scene.SculptFieldLine(s.data, near[i].Path)
		near[i].Distance = r4f(near[i].Distance)
	}
	return &comparePart{Primitives: near, Point: &scene.Vec{r4f(p[0]), r4f(p[1]), r4f(p[2])}}
}

func (s *sculptModel) close() {}

// sceneModel compares a scene through its exact, single-sampled object-ID pass.
type sceneModel struct {
	sc      *scene.Scene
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
		if restore, err = scene.ApplyVisibility(in.sc.Built, []string{target}, nil); err != nil {
			return nil, in.ds, usagef("-target: %v", err)
		}
	}
	box, ok, err := scene.TargetBounds(in.sc.Built, target)
	if err != nil {
		restore()
		return nil, in.ds, usagef("-target: %v", err)
	}
	if !ok {
		restore()
		return nil, append(in.ds, emptyRenderDiag(path, nil, render.Stats{})), nil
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

func (s *sceneModel) silhouette(cam *scene3d.Camera, w, h int) (media.Mask, error) {
	sess, err := render.NewSession(s.sc.Built, render.Options{W: w, H: h})
	if err != nil {
		return media.Mask{}, err
	}
	defer sess.Close()
	img, err := sess.FramePass(cam, render.PassID)
	if err != nil {
		return media.Mask{}, err
	}
	s.idImg = img
	mask := media.NewMask(w, h)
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
	if picks := scene.PickPixels(s.sc, cam, w, h, [][2]int{{px.X, px.Y}}); len(picks) == 1 && picks[0].Hit {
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
func (f viewFrame) extent(b *media.MaskBox) (r, u *[2]float64) {
	if b == nil {
		return nil, nil
	}
	r0, u0 := f.world(float64(b.MinX), float64(b.MinY))
	r1, u1 := f.world(float64(b.MaxX), float64(b.MaxY))
	return &[2]float64{r4f(math.Min(r0, r1)), r4f(math.Max(r0, r1))}, &[2]float64{r4f(math.Min(u0, u1)), r4f(math.Max(u0, u1))}
}

func newCompareView(rv referenceView, cam *scene3d.Camera, c *media.MaskComparison) compareView {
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
