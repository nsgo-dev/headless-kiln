package climatops

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/colora11y"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// LineupCommand checks that the characters of a cast keep readable, distinct silhouettes at a gameplay camera.
var LineupCommand = &cliassemble2.Command{
	Name:    "lineup",
	Args:    "<character" + clicore.ModelArgExts + "|.sculpt.yaml|.cad.yaml|.assembly.yaml|.scene.yaml>...",
	Summary: "Check a cast's silhouette readability, as Team Fortress 2 and Overwatch art reviews do: render each character's silhouette from a gameplay view at the same on-screen height on the CPU, align them by the feet, and fail pairs whose silhouette IoU or radial outline distance makes them too alike, and with -backdrop figures whose value contrast against the background is too low, with a contact sheet of the silhouettes and their similarity matrix and JUnit or SARIF reports for CI",
	Define:  defineLineup,
}

// Lineup defaults and limits.
const (
	lineupHeightPx    = 128
	lineupMinHeightPx = 16
	lineupMaxHeightPx = 1024
	lineupMaxIoU      = 0.85
	lineupMinDistance = 0.02
	lineupPad         = 4
	lineupHelpURI     = "https://nsgo.dev/kiln/docs/authoring/#silhouette-lineup"
)

// Report rules.
const (
	ruleTooAlike    = "silhouette-too-alike"
	ruleLowContrast = "low-value-contrast"
)

// lineupViews are the gameplay views -view takes and the direction each looks from, the figure facing +Z.
var lineupViews = map[string]math3d.Vec3{
	"front":         {Z: 1},
	"three-quarter": math3d.Vec3{X: float32(math.Sin(math.Pi / 4)), Y: float32(math.Tan(15 * math.Pi / 180)), Z: float32(math.Cos(math.Pi / 4))}.Norm(),
	"side":          {X: 1},
	"iso":           math3d.Vec3{X: 1, Y: 1, Z: 1}.Norm(),
}

// LineupFigure is one character of the cast.
type LineupFigure struct {
	// Index is the 1-based number the sheet labels the figure with.
	Index int    `json:"index"`
	Input string `json:"input"`
	// Width is the silhouette's width in pixels at -height-px tall, and Pixels its area there.
	Width  int `json:"width"`
	Pixels int `json:"pixels"`
	// Luminance is the mean WCAG relative luminance of the figure's unlit colours, BackdropLuminance that of the backdrop behind it, and Contrast their WCAG contrast ratio; all three need -backdrop.
	Luminance         *float64 `json:"luminance,omitempty"`
	BackdropLuminance *float64 `json:"backdropLuminance,omitempty"`
	Contrast          *float64 `json:"contrast,omitempty"`
	LowContrast       bool     `json:"lowContrast,omitempty"`
}

// LineupPair is how alike two figures' silhouettes are.
type LineupPair struct {
	// A and B are the figures' indexes, A < B.
	A int `json:"a"`
	B int `json:"b"`
	// IoU is the intersection over union of the two silhouettes aligned by the feet at the same height, and Distance the mean difference of their radial outline profiles, in silhouette heights.
	IoU      float64 `json:"iou"`
	Distance float64 `json:"distance"`
	TooAlike bool    `json:"tooAlike"`
}

// LineupResult is kiln lineup -json's document.
type LineupResult struct {
	clicore.JSONResult
	View        string         `json:"view"`
	HeightPx    int            `json:"heightPx"`
	MaxIoU      float64        `json:"maxIoU"`
	MinDistance float64        `json:"minDistance"`
	Backdrop    string         `json:"backdrop,omitempty"`
	MinContrast float64        `json:"minContrast,omitempty"`
	File        string         `json:"file,omitempty"`
	PixelSHA256 string         `json:"pixelSHA256,omitempty"`
	GOARCH      string         `json:"goarch"`
	Figures     []LineupFigure `json:"figures"`
	Pairs       []LineupPair   `json:"pairs"`
	// TooAlike counts the pairs that are too alike, LowContrast the figures whose value contrast is too low.
	TooAlike    int `json:"tooAlike"`
	LowContrast int `json:"lowContrast"`
}

// lineupBackdrop is what the figures stand in front of: a colour, or an image stretched over each figure's canvas.
type lineupBackdrop struct {
	img   image.Image
	color color.NRGBA
}

func defineLineup(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		out, view, backdrop          string
		heightPx                     int
		maxIoU, minDist, minContrast float64
		asJSON                       bool
	)
	fs.StringVar(&out, "o", "", "output contact sheet PNG `file` of the aligned silhouettes and their IoU matrix (default out/lineup.png)")
	fs.StringVar(&view, "view", "front", "gameplay `view` the figures are seen from, orthographic, facing +Z: front, three-quarter (45 degrees around and 15 down), side (from +X) or iso (45 around and 35.26 down)")
	fs.IntVar(&heightPx, "height-px", lineupHeightPx, fmt.Sprintf("`pixels` tall each figure is on screen, %d-%d; %d is a character at mid range in a 1080p third-person view", lineupMinHeightPx, lineupMaxHeightPx, lineupHeightPx))
	fs.Float64Var(&maxIoU, "max-iou", lineupMaxIoU, "a pair whose aligned silhouettes' IoU is at least this `share` is too alike")
	fs.Float64Var(&minDist, "min-distance", lineupMinDistance, "a pair whose radial outline profiles differ by at most this `distance`, in silhouette heights, is too alike")
	fs.StringVar(&backdrop, "backdrop", "", "check each figure's value against a background: a `colour` #rrggbb or a PNG or JPEG image stretched behind the figure")
	fs.Float64Var(&minContrast, "min-contrast", colora11y.MinContrastLarge, "with -backdrop, the least WCAG contrast `ratio` between a figure's mean luminance and the backdrop's behind it; 3 is WCAG 1.4.11's for graphics")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if err := report.Validate(asJSON); err != nil {
			return clicore.Usagef("%v", err)
		}
		if len(args) < 2 {
			return clicore.Usagef("lineup compares a cast: give at least two characters, got %d", len(args))
		}
		dir, ok := lineupViews[view]
		if !ok {
			return clicore.Usagef("-view must be front, three-quarter, side or iso, got %q", view)
		}
		if heightPx < lineupMinHeightPx || heightPx > lineupMaxHeightPx {
			return clicore.Usagef("-height-px must lie in %d..%d, got %d", lineupMinHeightPx, lineupMaxHeightPx, heightPx)
		}
		if !(maxIoU > 0 && maxIoU <= 1) {
			return clicore.Usagef("-max-iou must lie in (0, 1], got %g", maxIoU)
		}
		if !(minDist >= 0 && minDist < 1) {
			return clicore.Usagef("-min-distance must lie in [0, 1), got %g", minDist)
		}
		if set["min-contrast"] && backdrop == "" {
			return clicore.Usagef("-min-contrast needs -backdrop")
		}
		if !(minContrast >= 1 && minContrast <= 21) {
			return clicore.Usagef("-min-contrast must lie in [1, 21], got %g", minContrast)
		}
		if out == "" {
			out = filepath.Join("out", "lineup.png")
		}
		if !strings.EqualFold(filepath.Ext(out), ".png") {
			return clicore.Usagef("-o must end in .png, got %q", out)
		}
		var bd *lineupBackdrop
		if backdrop != "" {
			var err error
			if bd, err = parseLineupBackdrop(backdrop); err != nil {
				return clicore.Usagef("-backdrop: %v", err)
			}
		}

		doc := LineupResult{
			JSONResult:  clicore.JSONResult{Version: clicore.JsonVersion, Command: "lineup", Diagnostics: []diag.Diagnostic{}},
			View:        view,
			HeightPx:    heightPx,
			MaxIoU:      maxIoU,
			MinDistance: minDist,
			GOARCH:      runtime.GOARCH,
			Figures:     []LineupFigure{},
			Pairs:       []LineupPair{},
		}
		if bd != nil {
			doc.Backdrop, doc.MinContrast = backdrop, minContrast
		}
		finish := func() error {
			diag.Sort(doc.Diagnostics)
			stdout := a.Stdout
			if err := report.Write(stdout, lineupRun(&doc, args)); err != nil {
				return err
			}
			a.Stdout = report.Stdout(stdout, a.Stderr)
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) { lineupText(w, &doc) })
		}

		raw := make([]lineupShot, len(args))
		for i, in := range args {
			shot, ds, err := shootLineupFigure(in, dir, heightPx, bd != nil)
			// The models' own notes are for their authors; the cast check keeps the warnings and errors.
			for _, d := range ds {
				if d.Severity != diag.Info {
					doc.Diagnostics = append(doc.Diagnostics, d)
				}
			}
			if err != nil {
				return err
			}
			raw[i] = shot
		}
		if diag.HasErrors(doc.Diagnostics) {
			return finish()
		}

		norm := make([]mediacore.Mask, len(raw))
		feet := make([]float64, len(raw))
		for i, s := range raw {
			norm[i], feet[i] = mediacore.NormalizeSilhouette(s.mask, heightPx)
		}
		aligned := mediacore.AlignOnFeet(norm, feet)
		profiles := make([][]float64, len(aligned))
		for i, m := range aligned {
			profiles[i] = mediacore.RadialProfile(m, mediacore.RadialBins)
			doc.Figures = append(doc.Figures, LineupFigure{Index: i + 1, Input: args[i], Width: norm[i].W, Pixels: m.Count()})
		}
		for i := range aligned {
			for j := i + 1; j < len(aligned); j++ {
				p := LineupPair{A: i + 1, B: j + 1, IoU: lineupRound(mediacore.CompareMasks(aligned[i], aligned[j], 1).IoU), Distance: lineupRound(mediacore.ProfileDistance(profiles[i], profiles[j]))}
				p.TooAlike = p.IoU >= maxIoU || p.Distance <= minDist
				if p.TooAlike {
					doc.TooAlike++
				}
				doc.Pairs = append(doc.Pairs, p)
			}
		}
		fill := make([]color.NRGBA, len(aligned))
		var behind []image.Image
		if bd != nil {
			behind = make([]image.Image, len(aligned))
			for i, m := range aligned {
				f := &doc.Figures[i]
				lf := raw[i].luminance
				bg, img := bd.behind(m)
				f.Luminance, f.BackdropLuminance = lineupPtr(lineupRound(lf)), lineupPtr(lineupRound(bg))
				c := (max(lf, bg) + 0.05) / (min(lf, bg) + 0.05)
				f.Contrast = lineupPtr(lineupRound(c))
				f.LowContrast = c < minContrast
				if f.LowContrast {
					doc.LowContrast++
				}
				fill[i] = raw[i].mean
				behind[i] = img
			}
		}
		sheet := lineupSheet(aligned, doc.Pairs, doc.Figures, fill, behind)
		if err := climesh.WritePNGFile(out, sheet); err != nil {
			return err
		}
		doc.File = out
		doc.PixelSHA256 = renderanime.PixelHash(sheet)
		var fails []string
		if doc.TooAlike > 0 {
			fails = append(fails, lineupPlural(doc.TooAlike, "pair")+" too alike")
		}
		if doc.LowContrast > 0 {
			fails = append(fails, lineupPlural(doc.LowContrast, "figure")+" low in value contrast")
		}
		if len(fails) > 0 {
			doc.Error = strings.Join(fails, ", ")
		}
		return finish()
	}
}

// lineupShot is one figure's silhouette at its gameplay view and, for the value check, the mean of its unlit colours.
type lineupShot struct {
	mask      mediacore.Mask
	luminance float64
	mean      color.NRGBA
}

// shootLineupFigure loads a character and renders its silhouette from dir, heightPx tall, through kiln compare's object-ID silhouette on the CPU; withColor also renders its unlit colours.
func shootLineupFigure(path string, dir math3d.Vec3, heightPx int, withColor bool) (lineupShot, []diag.Diagnostic, error) {
	in, err := cliassemble2.LoadRenderInputs(path, &clicore.Common{Size: clicore.Size{W: 960, H: 540}, Fps: 30})
	if err != nil {
		return lineupShot{}, nil, err
	}
	sc, ds := in.Sc, in.Ds
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		if !diag.HasErrors(ds) {
			ds = append(ds, lineupEmpty(path))
		}
		return lineupShot{}, ds, nil
	}
	box, ok, err := scenecore8.TargetBounds(sc.Built, "")
	if err != nil {
		return lineupShot{}, ds, err
	}
	if !ok {
		return lineupShot{}, append(ds, lineupEmpty(path)), nil
	}
	cam, w, h := lineupCamera(dir, box, heightPx)
	m := &clibakemaps.SceneModel{Sc: sc, Box: box, Ids: clibakemaps.ObjectIDColors(sc.Built), Restore: func() {}}
	mask, err := m.Silhouette(cam, w, h)
	if err != nil {
		return lineupShot{}, ds, err
	}
	if mask.Count() == 0 {
		return lineupShot{}, append(ds, lineupEmpty(path)), nil
	}
	shot := lineupShot{mask: mask}
	if withColor {
		if shot.luminance, shot.mean, err = lineupColor(sc, cam, mask); err != nil {
			return lineupShot{}, ds, err
		}
	}
	return shot, ds, nil
}

func lineupEmpty(path string) diag.Diagnostic {
	return diag.Diagnostic{Severity: diag.Error, Code: diag.CodeEmptyRender, Stage: diag.StageCompare, File: path, Message: "the character draws nothing, so it has no silhouette to compare", Fix: "check that the file holds visible geometry"}
}

// lineupCamera is the orthographic camera that looks along -dir at box, with box's projected height heightPx pixels, and the frame's size: box's projected extent and lineupPad pixels each side.
func lineupCamera(dir math3d.Vec3, box math3d.AABB, heightPx int) (*scene3d.Camera, int, int) {
	basis := scene3d.NewOrthographicCamera(dir, 1, 1, 0.05, 10)
	basis.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	right, up := basis.Right(), basis.Up()
	minR, maxR := math.Inf(1), math.Inf(-1)
	minU, maxU := math.Inf(1), math.Inf(-1)
	minD, maxD := math.Inf(1), math.Inf(-1)
	for _, c := range scenecore4.BoxCorners(box) {
		r, u, d := float64(c.Dot(right)), float64(c.Dot(up)), float64(c.Dot(dir))
		minR, maxR = min(minR, r), max(maxR, r)
		minU, maxU = min(minU, u), max(maxU, u)
		minD, maxD = min(minD, d), max(maxD, d)
	}
	mpp := max(maxU-minU, 1e-6) / float64(heightPx)
	w := int(math.Ceil((maxR-minR)/mpp)) + 2*lineupPad
	h := heightPx + 2*lineupPad
	centre := right.Scale(float32((minR + maxR) / 2)).Add(up.Scale(float32((minU + maxU) / 2)))
	pos := centre.Add(dir.Scale(float32(maxD + 1)))
	cam := scene3d.NewOrthographicCamera(pos, float32(float64(h)*mpp), float32(w)/float32(h), 0.05, float32(maxD-minD+2))
	cam.LookAt(pos.Sub(dir), math3d.Vec3{Y: 1})
	return cam, w, h
}

// lineupColor renders sc's unlit colours through cam on the CPU and returns the mean WCAG relative luminance and the mean colour, averaged in linear light, of the pixels inside mask.
func lineupColor(sc *sceneclothedit1.Scene, cam *scene3d.Camera, mask mediacore.Mask) (float64, color.NRGBA, error) {
	sess, err := renderanime.NewSession(sc.Built, rendercore.Options{W: mask.W, H: mask.H, Device: rendercore.DeviceCPU, Shading: rendercore.ShadingUnlit, MSAA: 1, FXAA: rendercore.FXAAOff, Transparent: true})
	if err != nil {
		return 0, color.NRGBA{}, err
	}
	defer sess.Close()
	img, _, err := sess.Frame(cam)
	if err != nil {
		return 0, color.NRGBA{}, err
	}
	var lr, lg, lb float64
	n := 0
	for y := range mask.H {
		for x := range mask.W {
			if !mask.Bits[y*mask.W+x] {
				continue
			}
			i := img.PixOffset(x, y)
			if img.Pix[i+3] == 0 {
				continue
			}
			// The image is premultiplied: undo it before linearising.
			al := float64(img.Pix[i+3]) / 255
			lr += srgbLinear(float64(img.Pix[i]) / 255 / al)
			lg += srgbLinear(float64(img.Pix[i+1]) / 255 / al)
			lb += srgbLinear(float64(img.Pix[i+2]) / 255 / al)
			n++
		}
	}
	if n == 0 {
		return 0, color.NRGBA{}, errors.New("the unlit render left the silhouette empty")
	}
	lr, lg, lb = lr/float64(n), lg/float64(n), lb/float64(n)
	mean := color.NRGBA{R: srgbByte(lr), G: srgbByte(lg), B: srgbByte(lb), A: 255}
	return relLuminance(lr, lg, lb), mean, nil
}

func parseLineupBackdrop(s string) (*lineupBackdrop, error) {
	if c, err := colora11y.ParseHex(s, false); err == nil {
		return &lineupBackdrop{color: colora11y.ToNRGBA(c)}, nil
	}
	switch strings.ToLower(filepath.Ext(s)) {
	case ".png", ".jpg", ".jpeg":
	default:
		return nil, fmt.Errorf("want a colour #rrggbb or a .png or .jpg image, got %q", s)
	}
	img, err := clibakemaps.ReadImage(s)
	if err != nil {
		return nil, err
	}
	return &lineupBackdrop{img: img}, nil
}

// behind returns the mean WCAG relative luminance of the backdrop under m's foreground, with the backdrop stretched over m's canvas, and that canvas's backdrop image for the sheet.
func (b *lineupBackdrop) behind(m mediacore.Mask) (float64, image.Image) {
	canvas := image.NewNRGBA(image.Rect(0, 0, m.W, m.H))
	var sum float64
	n := 0
	for y := range m.H {
		for x := range m.W {
			c := b.color
			if b.img != nil {
				r := b.img.Bounds()
				c = color.NRGBAModel.Convert(b.img.At(r.Min.X+x*r.Dx()/m.W, r.Min.Y+y*r.Dy()/m.H)).(color.NRGBA)
			}
			c.A = 255
			canvas.SetNRGBA(x, y, c)
			if m.Bits[y*m.W+x] {
				sum += relLuminance(srgbLinear(float64(c.R)/255), srgbLinear(float64(c.G)/255), srgbLinear(float64(c.B)/255))
				n++
			}
		}
	}
	if n == 0 {
		return 0, canvas
	}
	return sum / float64(n), canvas
}

// srgbLinear decodes an sRGB component in [0, 1] as WCAG defines relative luminance.
func srgbLinear(c float64) float64 {
	c = min(max(c, 0), 1)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func srgbByte(l float64) uint8 {
	l = min(max(l, 0), 1)
	c := 12.92 * l
	if l > 0.0031308 {
		c = 1.055*math.Pow(l, 1/2.4) - 0.055
	}
	return uint8(math.Round(c * 255))
}

func relLuminance(r, g, b float64) float64 { return 0.2126*r + 0.7152*g + 0.0722*b }

func lineupRound(v float64) float64 { return math.Round(v*1e4) / 1e4 }

func lineupPtr(v float64) *float64 { return &v }

func lineupPlural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// lineupText writes each figure and each pair, too-alike pairs and low-contrast figures marked.
func lineupText(w io.Writer, doc *LineupResult) {
	if len(doc.Figures) == 0 {
		return
	}
	verdict := "pass"
	if doc.Error != "" {
		verdict = "FAIL: " + doc.Error
	}
	fmt.Fprintf(w, "lineup: %d figures, %s view, %d px tall: %s\n", len(doc.Figures), doc.View, doc.HeightPx, verdict)
	for _, f := range doc.Figures {
		line := fmt.Sprintf("  %d %s: %d px wide", f.Index, f.Input, f.Width)
		if f.Contrast != nil {
			mark := ""
			if f.LowContrast {
				mark = " LOW"
			}
			line += fmt.Sprintf(", luminance %.3f on %.3f, contrast %.2f:1%s", *f.Luminance, *f.BackdropLuminance, *f.Contrast, mark)
		}
		fmt.Fprintln(w, line)
	}
	for _, p := range doc.Pairs {
		mark := ""
		if p.TooAlike {
			mark = " TOO ALIKE"
		}
		fmt.Fprintf(w, "  %d-%d: IoU %.3f, outline distance %.4f%s\n", p.A, p.B, p.IoU, p.Distance, mark)
	}
	if doc.File != "" {
		fmt.Fprintf(w, "sheet -> %s\n", doc.File)
	}
}

// lineupRun is the report: a finding on the first figure of each pair too alike, and on each figure low in value contrast.
func lineupRun(doc *LineupResult, inputs []string) *clireport.Run {
	run := &clireport.Run{Command: "lineup", Inputs: inputs, Findings: clireport.Diagnostics(doc.Diagnostics), Describe: describeLineup}
	for _, p := range doc.Pairs {
		if !p.TooAlike {
			continue
		}
		a, b := doc.Figures[p.A-1].Input, doc.Figures[p.B-1].Input
		run.Findings = append(run.Findings, clireport.Finding{
			Rule: ruleTooAlike, Severity: diag.Error, File: a, Category: "readability",
			Message: fmt.Sprintf("the %s silhouette is too alike %s's: IoU %.3f (limit %.3f), outline distance %.4f (limit %.4f)", doc.View, b, p.IoU, doc.MaxIoU, p.Distance, doc.MinDistance),
			Logical: []clireport.Logical{{Name: filepath.Base(b), FullyQualifiedName: b, Kind: "element"}},
		})
	}
	for _, f := range doc.Figures {
		if !f.LowContrast {
			continue
		}
		run.Findings = append(run.Findings, clireport.Finding{
			Rule: ruleLowContrast, Severity: diag.Error, File: f.Input, Category: "readability",
			Message: fmt.Sprintf("mean luminance %.3f on a backdrop of %.3f is a contrast of %.2f:1, under %.2f:1", *f.Luminance, *f.BackdropLuminance, *f.Contrast, doc.MinContrast),
		})
	}
	return run
}

func describeLineup(rule string) clireport.Rule {
	switch rule {
	case ruleTooAlike:
		return clireport.Rule{Short: "Silhouette too alike", Full: "Two characters' silhouettes, seen from the same gameplay view at the same height and aligned by the feet, overlap with an IoU at or over the limit or have radial outline profiles within the distance limit, so players cannot tell them apart by shape.", HelpURI: lineupHelpURI}
	case ruleLowContrast:
		return clireport.Rule{Short: "Low value contrast", Full: "A character's mean relative luminance and the backdrop's behind it have a WCAG contrast ratio under the limit, so the figure does not stand out from the background by value.", HelpURI: lineupHelpURI}
	}
	return clireport.DescribeDiagnostic(rule)
}
