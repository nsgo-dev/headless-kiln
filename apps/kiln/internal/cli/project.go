package cli

import (
	"context"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// projectCommand paints concept images onto a model's UV atlas.
var projectCommand = &command{
	name:    "project",
	args:    "<model> [<file.reference.yaml>]",
	summary: "Paint orthographic concept images onto a model's UV atlas: register each view to the model's silhouette, blend the views by facing, fill what none sees, and write a textured .glb with its base colour and coverage maps",
	define:  defineProject,
}

// projectMaxSide is the largest width or height, in pixels, of a -view image.
const projectMaxSide = 4096

type projectResult struct {
	result
	Input     string `json:"input"`
	Reference string `json:"reference,omitempty"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	BaseColor string `json:"basecolor,omitempty"`
	Coverage  string `json:"coverage,omitempty"`
	scene.ProjectResult
}

// viewList collects the repeated -view flag.
type viewList []string

func (v *viewList) String() string { return strings.Join(*v, " ") }

func (v *viewList) Set(s string) error {
	*v = append(*v, s)
	return nil
}

func defineProject(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out       string
		views     viewList
		size      int
		uv        string
		register  string
		maxScale  float64
		maxRotate float64
		sharp     float64
		maxAngle  float64
		feather   float64
		posterize int
		flatten   bool
		mirror    bool
		fill      string
		asJSON    bool
	)
	fs.StringVar(&out, "o", "", "output textured .glb `file` (default out/<model name>-projected.glb); the base colour and coverage maps are written beside it as <name>-basecolor.png and <name>-coverage.png")
	fs.Var(&views, "view", "a concept image as `VIEW=IMAGE` (front, back, right, left, top or bottom), placed so its subject's height matches the model's; repeatable, instead of a reference file")
	fs.IntVar(&size, "size", 1024, "atlas width and height `N` in texels (a power of two kiln bakemaps accepts)")
	fs.StringVar(&uv, "uv", "auto", "`mode` for the UVs painted over: auto (the model's when they fit one atlas, else unwrap), keep, or unwrap (every part into one tightly packed atlas)")
	fs.StringVar(&register, "register", "similarity", "`mode` of fitting each view to the model's silhouette before painting: similarity (scale, turn and move), translate, or none")
	fs.Float64Var(&maxScale, "max-scale", 0.15, "registration's scale bound `s`: the scale stays within [1/(1+s), 1+s]")
	fs.Float64Var(&maxRotate, "max-rotate", 4, "registration's turn bound in `degrees`")
	fs.Float64Var(&sharp, "sharpness", 4, "power `k` of each view's facing weight (normal · view)^k; higher keeps each view to the surface that faces it")
	fs.Float64Var(&maxAngle, "max-angle", 78, "largest angle in `degrees` between the surface and a view that it still paints, fading over the last 12")
	fs.Float64Var(&feather, "feather", 4, "`pixels` in from a subject's outline over which its view's weight fades in")
	fs.IntVar(&posterize, "posterize", 0, "quantise the baked atlas to `N` colours (2..64), a flat toon palette; 0 keeps it")
	fs.BoolVar(&flatten, "flatten", false, "flatten the shading painted into the images with an edge-preserving filter before projecting")
	fs.StringVar(&fill, "fill", "diffuse", "`mode` for what the surface no view sees takes: diffuse (the seen colours spread over the mesh) or original (the model's own colour there, such as a sculpt's painted colours)")
	fs.BoolVar(&mirror, "mirror", false, "the subject is mirror-symmetric across x = 0: a right or left view also paints the other side, flipped, when that side has no view of its own")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) < 1 || len(args) > 2 {
			return usagef("project takes a model and an optional *.reference.yaml, got %d arguments", len(args))
		}
		refPath := ""
		if len(args) == 2 {
			refPath = args[1]
			if !isReferenceFile(refPath) {
				return usagef("%s is not a *.reference.yaml file", refPath)
			}
		}
		if (refPath == "") == (len(views) == 0) {
			return usagef("give the views either as a *.reference.yaml or as -view VIEW=IMAGE flags, one of the two")
		}
		if !scene.IsValidBakeSize(size) {
			return usagef("-size must be a power of two kiln bakemaps accepts, got %d", size)
		}
		opts := scene.ProjectOptions{Size: size, UV: scene.ProjectUV(uv), Register: scene.ProjectRegister(register), MaxScale: maxScale, MaxRotate: maxRotate, Sharpness: sharp, MaxAngle: maxAngle, Feather: feather, Posterize: posterize, Flatten: flatten, Fill: scene.ProjectFill(fill)}
		switch opts.UV {
		case scene.ProjectUVAuto, scene.ProjectUVKeep, scene.ProjectUVUnwrap:
		default:
			return usagef("-uv must be auto, keep or unwrap, got %q", uv)
		}
		if opts.Fill != scene.ProjectFillDiffuse && opts.Fill != scene.ProjectFillOriginal {
			return usagef("-fill must be diffuse or original, got %q", fill)
		}
		switch opts.Register {
		case scene.ProjectRegisterSimilarity, scene.ProjectRegisterTranslate, scene.ProjectRegisterNone:
		default:
			return usagef("-register must be similarity, translate or none, got %q", register)
		}
		for _, c := range []struct {
			name      string
			v, lo, hi float64
		}{{"max-scale", maxScale, 0, 1}, {"max-rotate", maxRotate, 0, 45}, {"sharpness", sharp, 0.5, 64}, {"max-angle", maxAngle, 15, 89}, {"feather", feather, 0.5, 256}} {
			if math.IsNaN(c.v) || c.v < c.lo || c.v > c.hi {
				return usagef("-%s must be between %g and %g, got %v", c.name, c.lo, c.hi, c.v)
			}
		}
		if maxScale == 0 {
			opts.MaxScale = 1e-9
		}
		if maxRotate == 0 {
			opts.MaxRotate = 1e-9
		}
		if posterize != 0 && (posterize < 2 || posterize > 64) {
			return usagef("-posterize must be between 2 and 64, or 0, got %d", posterize)
		}
		type namedView struct{ view, path string }
		var direct []namedView
		for _, v := range views {
			name, path, ok := strings.Cut(v, "=")
			name = strings.ToLower(strings.TrimSpace(name))
			if !ok || path == "" || !slices.Contains([]string{scene.ViewFront, scene.ViewBack, scene.ViewRight, scene.ViewLeft, scene.ViewTop, scene.ViewBottom}, name) {
				return usagef("-view %s is not VIEW=IMAGE with an orthographic view, such as front=front.png", v)
			}
			if slices.ContainsFunc(direct, func(d namedView) bool { return d.view == name }) {
				return usagef("-view gives %s twice", name)
			}
			direct = append(direct, namedView{name, path})
		}

		inPath := args[0]
		doc := projectResult{result: result{Version: jsonVersion, Command: "project"}, Input: inPath, Reference: refPath}
		var pviews []scene.ProjectView
		if refPath != "" {
			data, err := os.ReadFile(refPath)
			if err != nil {
				return err
			}
			rdoc, ds := scene.ParseReference(refPath, data)
			doc.result.Diagnostics = append(doc.result.Diagnostics, ds...)
			if diag.HasErrors(ds) {
				return a.finish(asJSON, &doc, &doc.result)
			}
			rvs, ds := loadReferenceViews(refPath, data, rdoc)
			doc.result.Diagnostics = append(doc.result.Diagnostics, ds...)
			if diag.HasErrors(ds) {
				return a.finish(asJSON, &doc, &doc.result)
			}
			for _, rv := range rvs {
				img := cropNRGBA(rv.img, rv.rect)
				if rv.spec.Color != "" {
					path := rv.spec.Color
					if !filepath.IsAbs(path) {
						path = filepath.Join(filepath.Dir(refPath), filepath.FromSlash(path))
					}
					ci, err := readImage(path)
					field := fmt.Sprintf("views[%d].color", rv.index)
					if err != nil {
						doc.result.Diagnostics = append(doc.result.Diagnostics, scene.ReferenceDiagnostic(refPath, data, field, "point color at a PNG or JPEG file, relative to the reference file", "cannot read the %s colour image: %v", rv.spec.View, err))
						continue
					}
					if b := ci.Bounds(); b.Dx() != rv.rect.Dx() || b.Dy() != rv.rect.Dy() {
						doc.result.Diagnostics = append(doc.result.Diagnostics, scene.ReferenceDiagnostic(refPath, data, field, fmt.Sprintf("give a %dx%d colour image, the size of the view's rectangle", rv.rect.Dx(), rv.rect.Dy()), "the %s colour image is %dx%d, but the view's rectangle is %dx%d", rv.spec.View, b.Dx(), b.Dy(), rv.rect.Dx(), rv.rect.Dy()))
						continue
					}
					img = cropNRGBA(ci, ci.Bounds())
				} else if projectSubjectUniform(img, rv.mask.Bits) {
					doc.result.Diagnostics = append(doc.result.Diagnostics, scene.ReferenceDiagnostic(refPath, data, fmt.Sprintf("views[%d].image", rv.index), "re-run kiln reference on the concept image, which keeps each view in colour, or point the view's color at its colour image", "the %s view has no color image and its image's subject is one flat colour, a mask rather than concept art, so it would paint the model that colour", rv.spec.View))
					continue
				}
				pviews = append(pviews, scene.ProjectView{View: rv.spec.View, Image: img, Mask: rv.mask.Bits, MetresPerPixel: rv.spec.MetresPerPixel, AnchorPixel: rv.spec.Anchor.AnchorPixel(), AnchorPoint: rv.spec.Anchor.AnchorPoint()})
			}
			if diag.HasErrors(doc.result.Diagnostics) {
				return a.finish(asJSON, &doc, &doc.result)
			}
		} else {
			for _, d := range direct {
				img, err := readImage(d.path)
				if err != nil {
					return err
				}
				b := img.Bounds()
				if b.Dx() > projectMaxSide || b.Dy() > projectMaxSide {
					return usagef("-view %s=%s is %dx%d, more than %d px a side; downscale it", d.view, d.path, b.Dx(), b.Dy(), projectMaxSide)
				}
				mask, _ := media.ReferenceMask(img, b, nil)
				media.DropSmallParts(mask, refSheetMinPart)
				pviews = append(pviews, scene.ProjectView{View: d.view, Image: cropNRGBA(img, b), Mask: mask.Bits})
			}
		}

		if mirror {
			pviews = append(pviews, mirroredViews(pviews)...)
		}
		sc, ds, stem, err := loadProjectInput(inPath)
		doc.result.Diagnostics = append(doc.result.Diagnostics, ds...)
		if err != nil && sc == nil {
			return err
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-projected.glb")
		}
		if strings.ToLower(filepath.Ext(out)) != ".glb" {
			return usagef("-o %q must end with .glb", out)
		}
		opts.Name = sanitizeFilePart(stem)
		pres, err := scene.ProjectBake(context.Background(), sc.Built, pviews, opts)
		if err != nil {
			return err
		}
		for i := range pres.Diagnostics {
			if pres.Diagnostics[i].File == "" {
				pres.Diagnostics[i].File = inPath
			}
		}
		doc.result.Diagnostics = append(doc.result.Diagnostics, pres.Diagnostics...)
		doc.ProjectResult = pres

		var anims []scenemodel.GLBAnimation
		clips, drops := scene.ModelClips(sc.Built, 30)
		for _, dr := range drops {
			doc.result.Diagnostics = append(doc.result.Diagnostics, animDropped(inPath, dr.Object, dr.Clip, dr.What))
		}
		for _, mc := range clips {
			anims = append(anims, mc.Animation)
		}
		glb, report, err := scene.ExportGLB(sc.Built, anims)
		if err != nil {
			return err
		}
		doc.result.Diagnostics = append(doc.result.Diagnostics, glbSkipDiagnostics(out, report.Skipped, func(string) bool { return false })...)
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := media.WriteFile(out, glb); err != nil {
			return err
		}
		doc.File, doc.Bytes = out, len(glb)
		base := strings.TrimSuffix(out, filepath.Ext(out))
		doc.BaseColor, doc.Coverage = base+"-basecolor.png", base+"-coverage.png"
		if err := writePNGFile(doc.BaseColor, pres.BaseColor); err != nil {
			return err
		}
		if err := writePNGFile(doc.Coverage, pres.Coverage); err != nil {
			return err
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d triangles, %dx%d %s UVs, seen %.1f%%, partial %.1f%%, unseen %.1f%%)\n", doc.File, pres.Triangles, pres.Size, pres.Size, pres.UV, pres.Seen*100, pres.Partial*100, pres.Unseen*100)
			for _, v := range pres.Views {
				fmt.Fprintf(a.stdout, "%s: IoU %.3f -> %.3f, scale %.4g, turn %.3g deg, offset %.3g,%.3g px, paints %.1f%%\n", v.View, v.IoUBefore, v.IoUAfter, v.Scale, v.Rotation, v.Offset[0], v.Offset[1], v.Texels*100)
			}
			if len(pres.Palette) > 0 {
				fmt.Fprintf(a.stdout, "palette: %s\n", strings.Join(pres.Palette, " "))
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// loadProjectInput loads the model to paint: anything kiln bakemaps reads, or a *.assembly.yaml.
func loadProjectInput(inPath string) (*scene.Scene, []diag.Diagnostic, string, error) {
	if isSculptFile(inPath) {
		// A sculpt is built as kiln sculpt writes it, to its triangles budget, without the colour texture the projection replaces.
		o := defaultSculptOptions()
		o.ColorTexture = "off"
		b, ds, err := loadAssemblySculpt(inPath, o)
		if b == nil {
			return nil, ds, sculptStem(inPath), err
		}
		return b.Scene, ds, sculptStem(inPath), err
	}
	if isAssemblyFile(inPath) {
		return loadProjectAssembly(inPath)
	}
	return loadBakeInput(inPath)
}

func isReferenceFile(path string) bool {
	l := strings.ToLower(path)
	return strings.HasSuffix(l, ".reference.yaml") || strings.HasSuffix(l, ".reference.yml")
}

// cropNRGBA copies rect of img into a new NRGBA image with its origin at zero.
func cropNRGBA(img image.Image, rect image.Rectangle) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	draw.Draw(out, out.Bounds(), img, rect.Min, draw.Src)
	return out
}

// mirroredViews is, for each right or left view whose opposite side views lacks, that view flipped left to right as the opposite side's, for a subject symmetric across x = 0: its anchor pixel flips with it and its anchor point, whose x lies along the view axis, stays.
func mirroredViews(views []scene.ProjectView) []scene.ProjectView {
	opposite := map[string]string{scene.ViewRight: scene.ViewLeft, scene.ViewLeft: scene.ViewRight}
	var out []scene.ProjectView
	for _, v := range views {
		o, ok := opposite[v.View]
		if !ok || slices.ContainsFunc(views, func(w scene.ProjectView) bool { return w.View == o }) {
			continue
		}
		b := v.Image.Bounds()
		w, h := b.Dx(), b.Dy()
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		mask := make([]bool, len(v.Mask))
		for y := range h {
			for x := range w {
				copy(img.Pix[y*img.Stride+4*x:y*img.Stride+4*x+4], v.Image.Pix[y*v.Image.Stride+4*(w-1-x):])
				mask[y*w+x] = v.Mask[y*w+w-1-x]
			}
		}
		m := v
		m.View, m.Image, m.Mask = o, img, mask
		if m.MetresPerPixel > 0 {
			m.AnchorPixel[0] = float64(w) - m.AnchorPixel[0]
		}
		out = append(out, m)
	}
	return out
}

// projectSubjectUniform reports whether every subject pixel of img, where mask is set, has the same colour: a mask kiln reference wrote before it kept views in colour, which has nothing to paint.
func projectSubjectUniform(img *image.NRGBA, mask []bool) bool {
	var first []uint8
	for o, in := range mask {
		if !in {
			continue
		}
		p := img.Pix[4*o : 4*o+3]
		if first == nil {
			first = p
		} else if p[0] != first[0] || p[1] != first[1] || p[2] != first[2] {
			return false
		}
	}
	return first != nil
}
