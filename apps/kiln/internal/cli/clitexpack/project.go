package clitexpack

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
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneprojectbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// projectCommand paints concept images onto a model's UV atlas.
var ProjectCommand = &cliassemble2.Command{
	Name:    "project",
	Args:    "<model> [<file.reference.yaml>]",
	Summary: "Paint concept images onto a model's UV atlas, orthographic views or perspective ones through their solved camera: register each view to the model's silhouette, blend the views by facing, fill what none sees, and write a textured .glb with its base colour and coverage maps",
	Define:  defineProject,
}

// projectMaxSide is the largest width or height, in pixels, of a -view image.
const projectMaxSide = 4096

type ProjectResult struct {
	clicore.JSONResult
	Input     string `json:"input"`
	Reference string `json:"reference,omitempty"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	BaseColor string `json:"basecolor,omitempty"`
	Coverage  string `json:"coverage,omitempty"`
	PartsFile string `json:"partsMap,omitempty"`
	FaceFile  string `json:"faceBasecolor,omitempty"`
	sceneproject.ProjectResult
}

// strengthFlag is a flag that alone means full strength and otherwise takes a strength from 0 to 1, such as -flatten or -flatten=0.5.
type StrengthFlag float64

func (s *StrengthFlag) String() string { return strconv.FormatFloat(float64(*s), 'g', -1, 64) }

func (s *StrengthFlag) IsBoolFlag() bool { return true }

func (s *StrengthFlag) Set(v string) error {
	switch v {
	case "true":
		*s = 1
		return nil
	case "false":
		*s = 0
		return nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || !(f >= 0 && f <= 1) {
		return fmt.Errorf("want a strength from 0 to 1, or none for 1, got %q", v)
	}
	*s = StrengthFlag(f)
	return nil
}

// viewList collects the repeated -view flag.
type viewList []string

func (v *viewList) String() string { return strings.Join(*v, " ") }

func (v *viewList) Set(s string) error {
	*v = append(*v, s)
	return nil
}

func defineProject(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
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
		flatten   StrengthFlag
		delight   StrengthFlag
		mirror    bool
		fill      string
		fillW     float64
		parts     bool
		match     bool
		faceDens  float64
		faceTex   bool
		faceEyes  bool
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
	fs.Var(&flatten, "flatten", "flatten the shading painted into the images, and into the model's own colour that -fill original or texture keeps, with an edge-preserving filter; alone full strength, or -flatten=`S` from 0 to 1")
	fs.StringVar(&fill, "fill", "diffuse", "`mode` for what the surface no view sees takes: diffuse (the seen colours spread over the mesh), original (the model's own colour at each vertex, such as a sculpt's painted colours) or texture (the model's own texture at each texel, through the UVs it had, such as a generated model's)")
	fs.Float64Var(&fillW, "fill-weight", 0, "weight `W` of the fill against a view's facing weight, 1 head-on: views take over entirely by twice it (0 means 0.15 with -fill texture, else 0.01)")
	fs.Var(&delight, "delight", "divide the lighting a generator baked into the model's own colour out of it before it fills, by a fit of its brightness to the surface's facing and ambient occlusion per colour region; alone full strength, or -delight=`S` from 0 to 1; needs -fill original or texture")
	fs.BoolVar(&match, "match", true, "with -fill texture, move each colour region of the generator's texture towards the views' colours where they paint it, so the two meet without patches; -match=false keeps it")
	fs.BoolVar(&parts, "parts", false, "split a character into hair, skin, face, eyes and cloth parts with a material each, paint each part only from the pixels of a view that show that part, fitted on their own, mend hair and skin colour painted across the hair line, and write <name>-parts.png")
	fs.Float64Var(&faceDens, "face-density", 1, "texel density `F` of the face and eyes over the rest of the atlas (0.25..8), unwrapping the model; needs -parts")
	fs.BoolVar(&faceEyes, "face-eyes", false, "with -face-texture, redraw the front view's eyes into it as art, their lash lines, irises and highlights drawn with edges as sharp as the texture, which is painted at twice its density for them")
	fs.BoolVar(&faceTex, "face-texture", false, "paint the face into a texture of its own at twice the views' pixel density, written as <name>-face-basecolor.png, so the eyes, lashes, brows and mouth keep every pixel of the concept; the face is the face and eyes parts with -parts, else the front of the head; excludes -face-density")
	fs.BoolVar(&mirror, "mirror", false, "the subject is mirror-symmetric across x = 0: a right or left view also paints the other side, flipped, when that side has no view of its own")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) < 1 || len(args) > 2 {
			return clicore.Usagef("project takes a model and an optional *.reference.yaml, got %d arguments", len(args))
		}
		refPath := ""
		if len(args) == 2 {
			refPath = args[1]
			if !isReferenceFile(refPath) {
				return clicore.Usagef("%s is not a *.reference.yaml file", refPath)
			}
		}
		if (refPath == "") == (len(views) == 0) {
			return clicore.Usagef("give the views either as a *.reference.yaml or as -view VIEW=IMAGE flags, one of the two")
		}
		if !scenecore5.IsValidBakeSize(size) {
			return clicore.Usagef("-size must be a power of two kiln bakemaps accepts, got %d", size)
		}
		opts := sceneproject.ProjectOptions{Size: size, UV: sceneproject.ProjectUV(uv), Register: sceneproject.ProjectRegister(register), MaxScale: maxScale, MaxRotate: maxRotate, Sharpness: sharp, MaxAngle: maxAngle, Feather: feather, Posterize: posterize, Flatten: float64(flatten), Fill: sceneproject.ProjectFill(fill),
			FillWeight: fillW, Delight: float64(delight), Parts: parts, FaceDensity: faceDens, FaceTexture: faceTex, FaceEyes: faceEyes, KeepFill: !match}
		switch opts.UV {
		case sceneproject.ProjectUVAuto, sceneproject.ProjectUVKeep, sceneproject.ProjectUVUnwrap:
		default:
			return clicore.Usagef("-uv must be auto, keep or unwrap, got %q", uv)
		}
		if opts.Fill != sceneproject.ProjectFillDiffuse && opts.Fill != sceneproject.ProjectFillOriginal && opts.Fill != sceneproject.ProjectFillTexture {
			return clicore.Usagef("-fill must be diffuse, original or texture, got %q", fill)
		}
		if delight > 0 && opts.Fill == sceneproject.ProjectFillDiffuse {
			return clicore.Usagef("-delight needs -fill original or texture, whose colour it delights")
		}
		if faceDens != 1 && !parts {
			return clicore.Usagef("-face-density needs -parts, which finds the face")
		}
		if faceEyes && !faceTex {
			return clicore.Usagef("-face-eyes paints the eyes into the face texture, so it needs -face-texture")
		}
		if faceTex && faceDens != 1 {
			return clicore.Usagef("-face-texture gives the face a density of its own, so it excludes -face-density")
		}
		if faceDens != 1 && opts.UV == sceneproject.ProjectUVKeep {
			return clicore.Usagef("-face-density unwraps the model, so it excludes -uv keep")
		}
		if fillW != 0 && (math.IsNaN(fillW) || fillW < 0.001 || fillW > 10) {
			return clicore.Usagef("-fill-weight must be between 0.001 and 10, got %v", fillW)
		}
		switch opts.Register {
		case sceneproject.ProjectRegisterSimilarity, sceneproject.ProjectRegisterTranslate, sceneproject.ProjectRegisterNone:
		default:
			return clicore.Usagef("-register must be similarity, translate or none, got %q", register)
		}
		for _, c := range []struct {
			name      string
			v, lo, hi float64
		}{{"max-scale", maxScale, 0, 1}, {"max-rotate", maxRotate, 0, 45}, {"sharpness", sharp, 0.5, 64}, {"max-angle", maxAngle, 15, 89}, {"feather", feather, 0.5, 256}, {"face-density", faceDens, 0.25, 8}} {
			if math.IsNaN(c.v) || c.v < c.lo || c.v > c.hi {
				return clicore.Usagef("-%s must be between %g and %g, got %v", c.name, c.lo, c.hi, c.v)
			}
		}
		if maxScale == 0 {
			opts.MaxScale = 1e-9
		}
		if maxRotate == 0 {
			opts.MaxRotate = 1e-9
		}
		if posterize != 0 && (posterize < 2 || posterize > 64) {
			return clicore.Usagef("-posterize must be between 2 and 64, or 0, got %d", posterize)
		}
		type namedView struct{ view, path string }
		var direct []namedView
		for _, v := range views {
			name, path, ok := strings.Cut(v, "=")
			name = strings.ToLower(strings.TrimSpace(name))
			if !ok || path == "" || !slices.Contains([]string{scenecore4.ViewFront, scenecore4.ViewBack, scenecore4.ViewRight, scenecore4.ViewLeft, scenecore4.ViewTop, scenecore4.ViewBottom}, name) {
				return clicore.Usagef("-view %s is not VIEW=IMAGE with an orthographic view, such as front=front.png", v)
			}
			if slices.ContainsFunc(direct, func(d namedView) bool { return d.view == name }) {
				return clicore.Usagef("-view gives %s twice", name)
			}
			direct = append(direct, namedView{name, path})
		}

		inPath := args[0]
		doc := ProjectResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "project"}, Input: inPath, Reference: refPath}
		var pviews []sceneproject.ProjectView
		if refPath != "" {
			data, err := os.ReadFile(refPath)
			if err != nil {
				return err
			}
			rdoc, ds := sceneparams.ParseReference(refPath, data)
			doc.JSONResult.Diagnostics = append(doc.JSONResult.Diagnostics, ds...)
			if diag.HasErrors(ds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			rvs, ds := clibakemaps.LoadReferenceViews(refPath, data, rdoc)
			doc.JSONResult.Diagnostics = append(doc.JSONResult.Diagnostics, ds...)
			if diag.HasErrors(ds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			for _, rv := range rvs {
				img := cropNRGBA(rv.Img, rv.Rect)
				if rv.Spec.Color != "" {
					path := rv.Spec.Color
					if !filepath.IsAbs(path) {
						path = filepath.Join(filepath.Dir(refPath), filepath.FromSlash(path))
					}
					ci, err := clibakemaps.ReadImage(path)
					field := fmt.Sprintf("views[%d].color", rv.Index)
					if err != nil {
						doc.JSONResult.Diagnostics = append(doc.JSONResult.Diagnostics, scenecore3.ReferenceDiagnostic(refPath, data, field, "point color at a PNG or JPEG file, relative to the reference file", "cannot read the %s colour image: %v", rv.Spec.View, err))
						continue
					}
					if b := ci.Bounds(); b.Dx() != rv.Rect.Dx() || b.Dy() != rv.Rect.Dy() {
						doc.JSONResult.Diagnostics = append(doc.JSONResult.Diagnostics, scenecore3.ReferenceDiagnostic(refPath, data, field, fmt.Sprintf("give a %dx%d colour image, the size of the view's rectangle", rv.Rect.Dx(), rv.Rect.Dy()), "the %s colour image is %dx%d, but the view's rectangle is %dx%d", rv.Spec.View, b.Dx(), b.Dy(), rv.Rect.Dx(), rv.Rect.Dy()))
						continue
					}
					img = cropNRGBA(ci, ci.Bounds())
				} else if projectSubjectUniform(img, rv.Mask.Bits) {
					doc.JSONResult.Diagnostics = append(doc.JSONResult.Diagnostics, scenecore3.ReferenceDiagnostic(refPath, data, fmt.Sprintf("views[%d].image", rv.Index), "re-run kiln reference on the concept image, which keeps each view in colour, or point the view's color at its colour image", "the %s view has no color image and its image's subject is one flat colour, a mask rather than concept art, so it would paint the model that colour", rv.Spec.View))
					continue
				}
				pviews = append(pviews, sceneproject.ProjectView{View: rv.Spec.View, Image: img, Mask: rv.Mask.Bits, MetresPerPixel: rv.Spec.MetresPerPixel, AnchorPixel: rv.Spec.Anchor.AnchorPixel(), AnchorPoint: rv.Spec.Anchor.AnchorPoint(), Camera: rv.Spec.Camera})
			}
			if diag.HasErrors(doc.JSONResult.Diagnostics) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		} else {
			for _, d := range direct {
				img, err := clibakemaps.ReadImage(d.path)
				if err != nil {
					return err
				}
				b := img.Bounds()
				if b.Dx() > projectMaxSide || b.Dy() > projectMaxSide {
					return clicore.Usagef("-view %s=%s is %dx%d, more than %d px a side; downscale it", d.view, d.path, b.Dx(), b.Dy(), projectMaxSide)
				}
				mask, _ := mediacore.ReferenceMask(img, b, nil)
				mediacore.DropSmallParts(mask, refSheetMinPart)
				pviews = append(pviews, sceneproject.ProjectView{View: d.view, Image: cropNRGBA(img, b), Mask: mask.Bits})
			}
		}

		if mirror {
			pviews = append(pviews, MirroredViews(pviews)...)
		}
		sc, ds, stem, err := loadProjectInput(inPath)
		doc.JSONResult.Diagnostics = append(doc.JSONResult.Diagnostics, ds...)
		if err != nil && sc == nil {
			return err
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-projected.glb")
		}
		if strings.ToLower(filepath.Ext(out)) != ".glb" {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		opts.Name = clicore.SanitizeFilePart(stem)
		pres, err := sceneprojectbake.ProjectBake(context.Background(), sc.Built, pviews, opts)
		if err != nil {
			return err
		}
		for i := range pres.Diagnostics {
			if pres.Diagnostics[i].File == "" {
				pres.Diagnostics[i].File = inPath
			}
		}
		doc.JSONResult.Diagnostics = append(doc.JSONResult.Diagnostics, pres.Diagnostics...)
		doc.ProjectResult = pres

		var anims []scenemodel.GLBAnimation
		clips, drops := scenefbx.ModelClips(sc.Built, 30)
		for _, dr := range drops {
			doc.JSONResult.Diagnostics = append(doc.JSONResult.Diagnostics, clibakemaps.AnimDropped(inPath, dr.Object, dr.Clip, dr.What))
		}
		for _, mc := range clips {
			anims = append(anims, mc.Animation)
		}
		glb, report, err := sceneexportglb.ExportGLB(sc.Built, anims)
		if err != nil {
			return err
		}
		doc.JSONResult.Diagnostics = append(doc.JSONResult.Diagnostics, clibakemaps.GlbSkipDiagnostics(out, report.Skipped, func(string) bool { return false })...)
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glb); err != nil {
			return err
		}
		doc.File, doc.Bytes = out, len(glb)
		base := strings.TrimSuffix(out, filepath.Ext(out))
		doc.BaseColor, doc.Coverage = base+"-basecolor.png", base+"-coverage.png"
		if err := climesh.WritePNGFile(doc.BaseColor, pres.BaseColor); err != nil {
			return err
		}
		if err := climesh.WritePNGFile(doc.Coverage, pres.Coverage); err != nil {
			return err
		}
		if pres.FaceColor != nil {
			doc.FaceFile = base + "-face-basecolor.png"
			if err := climesh.WritePNGFile(doc.FaceFile, pres.FaceColor); err != nil {
				return err
			}
		}
		if pres.PartsMap != nil {
			doc.PartsFile = base + "-parts.png"
			if err := climesh.WritePNGFile(doc.PartsFile, pres.PartsMap); err != nil {
				return err
			}
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d triangles, %dx%d %s UVs, seen %.1f%%, partial %.1f%%, unseen %.1f%%)\n", doc.File, pres.Triangles, pres.Size, pres.Size, pres.UV, pres.Seen*100, pres.Partial*100, pres.Unseen*100)
			for _, v := range pres.Views {
				fmt.Fprintf(a.Stdout, "%s: IoU %.3f -> %.3f, scale %.4g, turn %.3g deg, offset %.3g,%.3g px, paints %.1f%%\n", v.View, v.IoUBefore, v.IoUAfter, v.Scale, v.Rotation, v.Offset[0], v.Offset[1], v.Texels*100)
			}
			if pres.Parts != nil {
				var shares []string
				for _, n := range sceneproject.ProjectPartNames {
					shares = append(shares, fmt.Sprintf("%s %.1f%%", n, pres.Parts.Shares[n]*100))
				}
				fmt.Fprintf(a.Stdout, "parts: %s (hair %s, skin %s), %d texels mended\n", strings.Join(shares, ", "), pres.Parts.Hair, pres.Parts.Skin, pres.Repaired)
			}
			if d := pres.Delight; d != nil {
				fmt.Fprintf(a.Stdout, "delight: light from %.2f,%.2f,%.2f, swing %.3g, occlusion %.3g, explains %.0f%% over %d regions\n", d.Light[0], d.Light[1], d.Light[2], d.Directional, d.Occlusion, d.Explained*100, d.Regions)
			}
			if pres.FaceColor != nil {
				fmt.Fprintf(a.Stdout, "face: %s, %dx%d, %.2f texels per view pixel\n", doc.FaceFile, pres.FaceSize, pres.FaceSize, pres.FaceTexelsPerPixel)
			}
			if len(pres.Palette) > 0 {
				fmt.Fprintf(a.Stdout, "palette: %s\n", strings.Join(pres.Palette, " "))
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// loadProjectInput loads the model to paint: anything kiln bakemaps reads, or a *.assembly.yaml.
func loadProjectInput(inPath string) (*sceneclothedit1.Scene, []diag.Diagnostic, string, error) {
	if clibakemaps.IsSculptFile(inPath) {
		// A sculpt is built as kiln sculpt writes it, to its triangles budget, without the colour texture the projection replaces.
		o := clibakemaps.DefaultSculptOptions()
		o.ColorTexture = "off"
		b, ds, err := clicore.LoadAssemblySculpt(inPath, o)
		if b == nil {
			return nil, ds, clicore.SculptStem(inPath), err
		}
		return b.Scene, ds, clicore.SculptStem(inPath), err
	}
	if clicore.IsAssemblyFile(inPath) {
		return loadProjectAssembly(inPath)
	}
	return clibakemaps.LoadBakeInput(inPath)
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
func MirroredViews(views []sceneproject.ProjectView) []sceneproject.ProjectView {
	opposite := map[string]string{scenecore4.ViewRight: scenecore4.ViewLeft, scenecore4.ViewLeft: scenecore4.ViewRight}
	var out []sceneproject.ProjectView
	for _, v := range views {
		o, ok := opposite[v.View]
		if !ok || slices.ContainsFunc(views, func(w sceneproject.ProjectView) bool { return w.View == o }) {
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
