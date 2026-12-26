package clitexpack

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
)

// referenceCommand turns a concept image or turnaround sheet into reference masks and the *.reference.yaml that kiln compare and kiln fit read.
var ReferenceCommand = &cliassemble2.Command{
	Name:    "reference",
	OutExts: []string{".reference.yaml"},
	Args:    "<image.png | image.jpg | file.reference.yaml>",
	Summary: "Turn a concept image or turnaround sheet into reference masks and a *.reference.yaml for compare and fit: key out the background, split the views, and scale them to a stated real height; or, with -perspective, solve a photo's camera from vanishing lines or point correspondences",
	Define:  defineReference,
}

const (
	// refSheetMinRun is the least share of the sheet's foreground a column run needs to be a view rather than a speck or a label between figures.
	refSheetMinRun = 0.01
	// refSheetMinPart is the least share of a view's largest part another part needs to be kept rather than dropped as a label's letter or a speck.
	refSheetMinPart = 0.005
	// refSheetPad is how many pixels of background each view's rectangle keeps round the subject, at most half the gap to its neighbour.
	refSheetPad = 8
)

// refSheetResult is kiln reference's report.
type RefSheetResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	GOARCH string `json:"goarch"`
	// Key is how the background was separated: "alpha", or "color" with the Background colour and Tolerance.
	Key        string `json:"key"`
	Background string `json:"background,omitempty"`
	Tolerance  int    `json:"tolerance,omitempty"`
	// Height is the stated real height, in metres, of the tallest side view's subject, which sets MetresPerPixel for every view.
	Height         float64        `json:"height"`
	MetresPerPixel float64        `json:"metresPerPixel"`
	Views          []refSheetView `json:"views"`
}

// refSheetView is one view: its rectangle in the input, the mask image written for it, the subject's size and anchor pixel in that mask, and the pixels dropped as small parts.
type refSheetView struct {
	View           string     `json:"view"`
	Rect           [4]int     `json:"rect"`
	Image          string     `json:"image"`
	Color          string     `json:"color"`
	Width          int        `json:"width"`
	Height         int        `json:"height"`
	Box            [4]int     `json:"box"`
	MetresPerPixel float64    `json:"metresPerPixel"`
	Anchor         [2]float64 `json:"anchor"`
	Coverage       float64    `json:"coverage"`
	DroppedPixels  int        `json:"droppedPixels"`
}

// rectList collects the repeated -rect flag.
type rectList []string

func (r *rectList) String() string { return strings.Join(*r, " ") }

func (r *rectList) Set(s string) error {
	*r = append(*r, s)
	return nil
}

// refSheetView1 is a view being prepared: its name, rectangle in the input and mask.
type refSheetView1 struct {
	view string
	rect image.Rectangle
	mask mediacore.Mask
	drop int
}

func defineReference(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		views  string
		rects  rectList
		bg     string
		tol    int
		height float64
		asJSON bool
		persp  bool
		pf     refPerspectiveFlags
	)
	fs.StringVar(&out, "o", "", "output reference `file` (default out/<image name>.reference.yaml, or with -perspective the reference file itself); each view's mask is written beside it as <name>-<view>.png")
	fs.BoolVar(&persp, "perspective", false, "solve the perspective camera of a photo or drawing from -lines or -point measurements, or of every perspective view of a *.reference.yaml from its solve measurements, and write it into the reference and as a scene camera")
	pf.register(fs)
	fs.StringVar(&views, "views", "front", "the `views` the image shows, comma-separated, left to right: front, back, right, left, top or bottom")
	fs.Var(&rects, "rect", "a view's rectangle in the image, as `VIEW=X,Y,W,H` in pixels from the top-left corner, instead of finding it; repeatable, for every view or none")
	fs.StringVar(&bg, "bg", "auto", "how the background is keyed: `auto` (alpha when any pixel is not opaque, else the top-left pixel's colour), alpha, corner (the top-left pixel's colour), or a '#rrggbb' colour")
	fs.IntVar(&tol, "tolerance", mediacore.ReferenceBackgroundTolerance, "largest difference (0-255) from the background colour on every channel that a pixel may have and still be background, when keying by colour")
	fs.Float64Var(&height, "height", 0, "the subject's real height in `metres`, measured as the tallest front, back, right or left view's subject (required without -perspective)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("reference takes one image, got %d arguments", len(args))
		}
		inPath := args[0]
		if !persp && (pf.any() || pf.scene != "") {
			return clicore.Usagef("-lines, -point, -principal, -origin, -scale and -scene measure a perspective view; add -perspective")
		}
		if persp {
			var sheetFlags []string
			fs.Visit(func(f *flag.Flag) {
				if f.Name == "height" || f.Name == "views" || f.Name == "rect" {
					sheetFlags = append(sheetFlags, "-"+f.Name)
				}
			})
			if len(sheetFlags) > 0 {
				return clicore.Usagef("%s split and scale a turnaround sheet; a perspective view's camera sets its scale", strings.Join(sheetFlags, ", "))
			}
		}
		if !persp && (!(height > 0) || math.IsInf(height, 0)) {
			return clicore.Usagef("-height is required: the subject's real height in metres, such as -height 1.8")
		}
		if tol < 0 || tol > 255 {
			return clicore.Usagef("-tolerance must be between 0 and 255, got %d", tol)
		}
		names := strings.Split(views, ",")
		for i, v := range names {
			names[i] = strings.ToLower(strings.TrimSpace(v))
			if !slices.Contains([]string{"front", "back", "right", "left", "top", "bottom"}, names[i]) {
				return clicore.Usagef("-views: %q is not a view; use front, back, right, left, top or bottom", v)
			}
			if slices.Contains(names[:i], names[i]) {
				return clicore.Usagef("-views names %s twice", names[i])
			}
		}
		if !persp && !slices.ContainsFunc(names, func(v string) bool { return v != "top" && v != "bottom" }) {
			return clicore.Usagef("-views needs a front, back, right or left view, whose subject -height measures")
		}
		mode, key := mediacore.KeyAuto, (*color.RGBA)(nil)
		switch strings.ToLower(bg) {
		case "auto":
		case "alpha":
			mode = mediacore.KeyAlpha
		case "corner":
			mode = mediacore.KeyColor
		default:
			c, err := climesh.ParseHexColor(bg)
			if err != nil {
				return clicore.Usagef("-bg must be auto, alpha, corner or a '#rrggbb' colour: %v", err)
			}
			mode, key = mediacore.KeyColor, &c
		}
		if persp {
			return runReferencePerspective(a, inPath, out, &pf, mode, key, tol, asJSON)
		}
		explicit := map[string]image.Rectangle{}
		for _, r := range rects {
			name, spec, ok := strings.Cut(r, "=")
			name = strings.ToLower(strings.TrimSpace(name))
			var nums []int
			for f := range strings.SplitSeq(spec, ",") {
				n, err := strconv.Atoi(strings.TrimSpace(f))
				if err != nil {
					ok = false
				}
				nums = append(nums, n)
			}
			if !ok || len(nums) != 4 || nums[2] <= 0 || nums[3] <= 0 || nums[0] < 0 || nums[1] < 0 {
				return clicore.Usagef("-rect %s is not VIEW=X,Y,W,H with a positive width and height, such as front=0,0,400,800", r)
			}
			if !slices.Contains(names, name) {
				return clicore.Usagef("-rect %s names a view -views does not list (%s)", r, strings.Join(names, ","))
			}
			if _, dup := explicit[name]; dup {
				return clicore.Usagef("-rect gives %s twice", name)
			}
			explicit[name] = image.Rect(nums[0], nums[1], nums[0]+nums[2], nums[1]+nums[3])
		}
		if len(explicit) > 0 && len(explicit) != len(names) {
			return clicore.Usagef("-rect gives %d of the %d views; give one for every view, or none to find them", len(explicit), len(names))
		}
		if out == "" {
			stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
			out = filepath.Join("out", stem+".reference.yaml")
		}
		if !strings.HasSuffix(strings.ToLower(out), ".reference.yaml") {
			return clicore.Usagef("-o %q must end in .reference.yaml so kiln compare and kiln fit read it as a reference", out)
		}
		doc := RefSheetResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "reference"},
			Input:      inPath,
			GOARCH:     runtime.GOARCH,
			Height:     height,
			Views:      []refSheetView{},
		}

		img, err := clibakemaps.ReadImage(inPath)
		if err != nil {
			return err
		}
		b := img.Bounds()
		var vs []refSheetView1
		alpha := false
		// The colour key's default background is the keyed rectangle's top-left pixel: the image's when the views are found, the first view's when -rect gives them.
		corner := b.Min
		if len(explicit) > 0 {
			for _, name := range names {
				r := explicit[name].Add(b.Min)
				if !r.In(b) {
					return clicore.Usagef("-rect %s=%d,%d,%d,%d reaches outside the %dx%d image", name, r.Min.X-b.Min.X, r.Min.Y-b.Min.Y, r.Dx(), r.Dy(), b.Dx(), b.Dy())
				}
				m, al := mediacore.KeyMask(img, r, mode, key, tol)
				alpha = al
				vs = append(vs, refSheetView1{view: name, rect: r, mask: m})
			}
			corner = vs[0].rect.Min
		} else {
			m, al := mediacore.KeyMask(img, b, mode, key, tol)
			alpha = al
			found, err := splitSheet(m, b.Min, len(names))
			if err != nil {
				return err
			}
			for k, v := range found {
				v.view = names[k]
				vs = append(vs, v)
			}
		}
		doc.Key = "alpha"
		if !alpha {
			doc.Key, doc.Tolerance = "color", tol
			c := color.NRGBAModel.Convert(img.At(corner.X, corner.Y)).(color.NRGBA)
			doc.Background = fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
			if key != nil {
				doc.Background = fmt.Sprintf("#%02x%02x%02x", key.R, key.G, key.B)
			}
		}

		// The views' subjects, after dropping labels and specks, and the scale the tallest side view's subject gives every view.
		tallest := 0
		boxes := make([]image.Rectangle, len(vs))
		for k := range vs {
			vs[k].drop = mediacore.DropSmallParts(vs[k].mask, refSheetMinPart)
			x0, y0, x1, y1, ok := clibakemaps.MaskBounds(vs[k].mask)
			box := image.Rect(x0, y0, x1, y1)
			if !ok {
				return fmt.Errorf("the %s view's rectangle holds no subject: every pixel was keyed as background; check -bg and -tolerance, or the rectangle", vs[k].view)
			}
			if vs[k].mask.Count() == len(vs[k].mask.Bits) {
				return fmt.Errorf("the %s view's subject fills its whole rectangle, so its mask has no background to key; widen its -rect", vs[k].view)
			}
			boxes[k] = box
			if vs[k].view != "top" && vs[k].view != "bottom" {
				tallest = max(tallest, box.Dy())
			}
		}
		mpp := height / float64(tallest)
		doc.MetresPerPixel = mpp

		dir := filepath.Dir(out)
		stem := strings.TrimSuffix(filepath.Base(out), ".reference.yaml")
		var y strings.Builder
		fmt.Fprintf(&y, "# Written by kiln reference from %s: %s keying, %g m tall.\nversion: 1\nviews:\n", filepath.Base(inPath), doc.Key, height)
		for k, v := range vs {
			box := boxes[k]
			// The anchor puts the origin at the bottom centre of a side view's subject, so the model stands on y = 0 centred on its axis, and at the centre of a top or bottom view's.
			anchor := [2]float64{float64(box.Min.X+box.Max.X) / 2, float64(box.Max.Y)}
			if v.view == "top" || v.view == "bottom" {
				anchor[1] = float64(box.Min.Y+box.Max.Y) / 2
			}
			name := stem + "-" + v.view + ".png"
			if err := climesh.WritePNGFile(filepath.Join(dir, name), maskImage(v.mask)); err != nil {
				return err
			}
			colorName := stem + "-" + v.view + "-color.png"
			if err := climesh.WritePNGFile(filepath.Join(dir, colorName), colorCrop(img, v.rect, v.mask)); err != nil {
				return err
			}
			r := v.rect.Sub(b.Min)
			doc.Views = append(doc.Views, refSheetView{
				View: v.view, Rect: [4]int{r.Min.X, r.Min.Y, r.Dx(), r.Dy()}, Image: name, Color: colorName, Width: v.mask.W, Height: v.mask.H,
				Box:            [4]int{box.Min.X, box.Min.Y, box.Dx(), box.Dy()},
				MetresPerPixel: mpp, Anchor: anchor,
				Coverage:      clibakemaps.R4f(float64(v.mask.Count()) / float64(v.mask.W*v.mask.H)),
				DroppedPixels: v.drop,
			})
			fmt.Fprintf(&y, "  - view: %s\n    image: %s\n    color: %s\n    metresPerPixel: %s\n    anchor: {pixel: [%s, %s]}\n", v.view, name, colorName, strconv.FormatFloat(mpp, 'g', 10, 64), strconv.FormatFloat(anchor[0], 'f', -1, 64), strconv.FormatFloat(anchor[1], 'f', -1, 64))
		}
		// What kiln compare will read back must parse, and every mask must fit its size limit.
		if _, ds := sceneparams.ParseReference(out, []byte(y.String())); diag.HasErrors(ds) {
			return fmt.Errorf("the reference written would not parse: %v", ds)
		}
		for _, v := range doc.Views {
			if v.Width > scenecore3.ReferenceMaxSide || v.Height > scenecore3.ReferenceMaxSide {
				return fmt.Errorf("the %s view is %dx%d, more than %d px a side; downscale the image and run kiln reference again", v.View, v.Width, v.Height, scenecore3.ReferenceMaxSide)
			}
		}
		if err := os.WriteFile(out, []byte(y.String()), 0o644); err != nil {
			return err
		}
		doc.Output = out
		if !asJSON {
			fmt.Fprintln(a.Stdout, out)
			for _, v := range doc.Views {
				fmt.Fprintf(a.Stdout, "%s: rect %d,%d,%d,%d, subject %dx%d px, %.6g m/px, %.1f%% covered\n", v.View, v.Rect[0], v.Rect[1], v.Rect[2], v.Rect[3], v.Box[2], v.Box[3], v.MetresPerPixel, v.Coverage*100)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// splitSheet finds n views side by side in the sheet's mask m, whose top-left pixel is at origin in the image: the runs of columns holding foreground, separated by at least one empty column, less those with under 1% of the foreground, left to right. Each view's rectangle is its run's columns and its foreground's rows, padded by up to 8 pixels but not past half the gap to a neighbour, and its mask keeps only its run's columns.
func splitSheet(m mediacore.Mask, origin image.Point, n int) ([]refSheetView1, error) {
	cols := make([]int, m.W)
	total := 0
	for y := range m.H {
		for x := range m.W {
			if m.Bits[y*m.W+x] {
				cols[x]++
				total++
			}
		}
	}
	if total == 0 {
		return nil, fmt.Errorf("no subject found: every pixel was keyed as background; check -bg and -tolerance")
	}
	type run struct{ x0, x1, px int }
	var runs, all []run
	for x := 0; x < m.W; {
		if cols[x] == 0 {
			x++
			continue
		}
		r := run{x0: x}
		for x < m.W && cols[x] > 0 {
			r.px += cols[x]
			x++
		}
		r.x1 = x
		all = append(all, r)
		if float64(r.px) >= refSheetMinRun*float64(total) {
			runs = append(runs, r)
		}
	}
	if len(runs) != n {
		var found []string
		for _, r := range runs {
			found = append(found, fmt.Sprintf("x %d-%d", r.x0, r.x1-1))
		}
		return nil, fmt.Errorf("found %d subjects side by side (%s), but -views names %d; name one view per subject, or give each view's -rect", len(runs), strings.Join(found, ", "), n)
	}
	out := make([]refSheetView1, n)
	for k, r := range runs {
		y0, y1 := m.H, 0
		for y := range m.H {
			for x := r.x0; x < r.x1; x++ {
				if m.Bits[y*m.W+x] {
					y0, y1 = min(y0, y), max(y1, y+1)
					break
				}
			}
		}
		left, right := 0, m.W
		if k > 0 {
			left = (runs[k-1].x1 + r.x0 + 1) / 2
		}
		if k < n-1 {
			right = (r.x1 + runs[k+1].x0) / 2
		}
		rect := image.Rect(max(r.x0-refSheetPad, left), max(y0-refSheetPad, 0), min(r.x1+refSheetPad, right), min(y1+refSheetPad, m.H))
		mask := mediacore.NewMask(rect.Dx(), rect.Dy())
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			for x := max(rect.Min.X, r.x0); x < min(rect.Max.X, r.x1); x++ {
				mask.Bits[(y-rect.Min.Y)*mask.W+x-rect.Min.X] = m.Bits[y*m.W+x]
			}
		}
		out[k] = refSheetView1{rect: rect.Add(origin), mask: mask}
	}
	return out, nil
}

// maskImage is m as an image kiln compare keys by alpha: the subject opaque black, the background transparent.
func maskImage(m mediacore.Mask) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, m.W, m.H))
	for i, b := range m.Bits {
		if b {
			img.Pix[i*4+3] = 255
		}
	}
	return img
}

// colorCrop is rect of img in colour, its subject opaque and everything m keys as background transparent, so kiln project paints only the subject.
func colorCrop(img image.Image, rect image.Rectangle, m mediacore.Mask) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	for y := range rect.Dy() {
		for x := range rect.Dx() {
			c := color.NRGBAModel.Convert(img.At(rect.Min.X+x, rect.Min.Y+y)).(color.NRGBA)
			if !m.Bits[y*m.W+x] {
				c.A = 0
			} else {
				c.A = 255
			}
			out.SetNRGBA(x, y, c)
		}
	}
	return out
}
