package clitexpack

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/review"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ReviewCommand is the last look at a model before it is handed over.
var ReviewCommand = &cliassemble2.Command{
	Name:    "review",
	Args:    "<scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | model" + clicore.ModelArgExts + ">",
	Summary: "Look a finished model over before handing it in: one sheet with a large picture, the standard views and close-ups, and the faults that kiln can measure, worst first, each with the command or key that fixes it",
	Define:  defineReview,
}

const (
	// reviewLines is how many lines kiln review prints at most.
	reviewLines = 15
	// reviewFindings is how many findings it names, two lines each; -json lists them all.
	reviewFindings = 5
	// reviewCols and reviewRows lay the sheet out: the large picture takes two by two tiles, four views stand beside it and the close-ups fill the last row.
	reviewCols, reviewRows = 4, 3
	reviewGap              = 2
	// reviewCPUTile is the side of a small tile where there is no GPU: a picture costs as much as it has pixels there, so these halve the wait.
	reviewCPUTile = 200
)

type ReviewResult struct {
	clicore.JSONResult
	Scene      string `json:"scene"`
	Source     string `json:"source,omitempty"`
	File       string `json:"file,omitempty"`
	Triangles  int    `json:"triangles"`
	Vertices   int    `json:"vertices"`
	Parts      int    `json:"parts"`
	TileWidth  int    `json:"tileWidth"`
	TileHeight int    `json:"tileHeight"`
	// StudioLit is set when the scene has no light of its own and the sheet shows it under a studio rig.
	StudioLit bool `json:"studioLit,omitempty"`
	// Findings are the measured faults, worst first.
	Findings []review.Finding `json:"findings"`
	clicore.DeviceDoc
	GOARCH      string `json:"goarch"`
	PixelSHA256 string `json:"pixelSha256,omitempty"`
}

func defineReview(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	c := clicore.AddCommon(fs, true, true)
	c.Size = clicore.Size{W: 320, H: 320}
	sizeFlag := fs.Lookup("size")
	sizeFlag.Usage = fmt.Sprintf("size `N|WxH` of a small tile; the sheet is 4 by 3 of them, and the large picture takes 2 by 2. Without a GPU the default is %dx%d", reviewCPUTile, reviewCPUTile)
	sizeFlag.DefValue = c.Size.String()
	fs.Var(&c.Vars.Params, "param", clicore.ParamUsage)
	fs.BoolVar(&c.Vars.NoCache, "no-cache", false, clicore.NoCacheUsage)
	var out, source string
	fs.StringVar(&out, "o", "", "output sheet PNG `file` (default out/<name>-review.png)")
	fs.StringVar(&source, "source", "", "the finer `model` this one was reduced from, to name what the reduction lost; found by itself for a name_lod1.glb with a name_lod0.glb or name.glb beside it; none turns that off")
	return func(args []string) error {
		if err := c.Validate(fs); err != nil {
			return err
		}
		if len(args) != 1 {
			return clicore.Usagef("review takes one scene or model file, got %d arguments", len(args))
		}
		if c.TSet && c.Anim == "" {
			return cliassemble2.NoAnimError(args[0])
		}
		path := args[0]
		if err := clibakemaps.RequireModelVars(c.Vars, path); err != nil {
			return err
		}
		if out == "" {
			out = filepath.Join("out", clicore.SceneBase(path)+"-review.png")
		}
		switch source {
		case "":
			source = finerSibling(path)
		case "none":
			source = ""
		}
		in, err := cliassemble2.LoadRenderInputs(path, c)
		if err != nil {
			return err
		}
		doc := ReviewResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "review", BuildCache: in.BuildCache, Diagnostics: in.Ds},
			Scene:      path, Source: source, TileWidth: c.Size.W, TileHeight: c.Size.H, GOARCH: runtime.GOARCH,
			Findings: []review.Finding{},
		}
		if diag.HasErrors(in.Ds) {
			return a.Finish(c.Json, &doc, &doc.JSONResult)
		}
		b := in.Sc.Built
		if len(b.Lights) == 0 && b.Environment.IBLIntensity <= 0 {
			// Nothing could be seen of a scene that has no light yet.
			defer scenecore8.ApplyPreviewStudio(b)()
			doc.StudioLit = true
		} else {
			defer scenecore8.PreviewDefaultStudio(b)()
		}
		if in.Clip != nil {
			t, err := c.PoseTime(in.Clip)
			if err != nil {
				return err
			}
			in.Clip.Pose(t)
		}
		opts := review.Options{Path: path, Authored: authoredSource(path), Quote: clibakemaps.ShellQuote}
		opts.Unit = authoredUnit(opts.Authored)
		if source != "" {
			sc, _, _, err := cliassemble2.LoadModelScene(source, "", 1, clicore.ModelVars{})
			if err != nil {
				return err
			}
			if sc == nil {
				return clicore.Usagef("-source: %s cannot be read; kiln check %s says why", source, source)
			}
			defer scenecore8.PreviewDefaultStudio(sc.Built)()
			opts.Source, opts.SourcePath = sc.Built, source
		}
		rep, err := review.Look(b, opts)
		if err != nil {
			doc.Diagnostics = append(doc.Diagnostics, climesh.EmptyRenderDiag(path, nil, renderlookdev.Stats{}))
			return a.Finish(c.Json, &doc, &doc.JSONResult)
		}
		doc.Findings = append(doc.Findings, rep.Findings...)
		doc.Triangles, doc.Vertices, doc.Parts = rep.Triangles, rep.Vertices, rep.Parts

		sheet, err := reviewSheet(a, c, b, opts.Source, rep, !clicore.FlagSet(fs, "size"))
		if err != nil {
			return err
		}
		doc.DeviceDoc = clicore.DeviceDocOf(*c.Pinned)
		doc.TileWidth, doc.TileHeight = c.Size.W, c.Size.H
		if err := climesh.WritePNGFile(out, sheet); err != nil {
			return err
		}
		doc.File, doc.PixelSHA256 = out, renderanime.PixelHash(sheet)
		if c.Json {
			return a.Finish(true, &doc, &doc.JSONResult)
		}
		for _, line := range reviewText(&doc, rep) {
			fmt.Fprintln(a.Stdout, line)
		}
		// The findings are the report: the warnings of loading are counted in it rather than printed one by one.
		quiet := doc.JSONResult
		quiet.Diagnostics = nil
		return a.Finish(false, &doc, &quiet)
	}
}

// reviewText is what kiln review prints, at most reviewLines lines.
func reviewText(doc *ReviewResult, rep *review.Report) []string {
	size := rep.Bounds.Size()
	lines := []string{
		doc.File,
		fmt.Sprintf("%s: %d triangles, %d parts, %.3g x %.3g x %.3g m", doc.Scene, doc.Triangles, doc.Parts, size.X, size.Y, size.Z),
	}
	if doc.Source != "" {
		lines[1] += ", measured against " + doc.Source
	}
	if doc.StudioLit {
		lines[1] += ", without a light of its own, so shown in a studio"
	}
	for i, f := range doc.Findings {
		if i == reviewFindings {
			lines = append(lines, fmt.Sprintf("and %d more: -json lists them", len(doc.Findings)-i))
			break
		}
		lines = append(lines, fmt.Sprintf("%d. %s: %s", i+1, f.Code, f.Message), "   fix: "+f.Fix)
	}
	if len(doc.Findings) == 0 {
		lines = append(lines, "no measurable fault; look at the sheet for what a program cannot judge: likeness, proportion, colour")
	}
	codes := map[string]int{}
	var order []string
	for _, d := range doc.Diagnostics {
		if d.Severity == diag.Warning {
			if codes[d.Code]++; codes[d.Code] == 1 {
				order = append(order, d.Code)
			}
		}
	}
	if len(order) > 0 {
		for i, code := range order {
			order[i] = fmt.Sprintf("%s (%d)", code, codes[code])
		}
		lines = append(lines, "kiln check has warnings too: "+strings.Join(order, ", "))
	}
	return lines[:min(len(lines), reviewLines)]
}

var lodName = regexp.MustCompile(`(?i)^(.*?)[_-]?lod([1-9])$`)

// finerSibling is the file that path, named as a coarser level of detail such as rock_lod2.glb, was most likely reduced from: rock_lod0.glb or rock.glb beside it, or "".
func finerSibling(path string) string {
	ext := filepath.Ext(path)
	m := lodName.FindStringSubmatchIndex(strings.TrimSuffix(filepath.Base(path), ext))
	if m == nil {
		return ""
	}
	base := strings.TrimSuffix(filepath.Base(path), ext)
	for _, name := range []string{base[:m[4]] + "0" + base[m[5]:], base[:m[3]]} {
		if p := filepath.Join(filepath.Dir(path), name+ext); name != "" && fileExists(p) {
			return p
		}
	}
	return ""
}

// authoredSource is the CAD, sculpt or assembly file that a model was made from, where a fix belongs: path itself, or the file of the same name beside a .glb.
func authoredSource(path string) string {
	if kind, _ := cliassemble2.ModelBuilder(path); kind != "" {
		return path
	}
	base := strings.TrimSuffix(path, filepath.Ext(path))
	for _, ext := range []string{".cad.yaml", ".sculpt.yaml", ".assembly.yaml"} {
		if fileExists(base + ext) {
			return base + ext
		}
	}
	return ""
}

var unitsLine = regexp.MustCompile(`(?m)^units:\s*["']?(\w+)`)

// authoredUnit is the length in metres of the unit that a source file is written in.
func authoredUnit(path string) float64 {
	if data, err := os.ReadFile(path); err == nil {
		if m := unitsLine.FindSubmatch(data); m != nil {
			if unit, ok := cadcore.UnitScale(string(m[1])); ok {
				return unit
			}
		}
	}
	return 1
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// reviewSheet draws the sheet: the model large, four views, or two beside the same views of source, and the close-ups that rep asks for. With autoSize it takes smaller tiles where there is no GPU, and leaves their size in c.
func reviewSheet(a *cliassemble2.App, c *clicore.Common, b, source *scenemodel.Built, rep *review.Report, autoSize bool) (*image.RGBA, error) {
	open := func(m *scenemodel.Built, size image.Point) (*renderanime.Session, error) {
		opts := c.RenderOptions()
		opts.W, opts.H = size.X, size.Y
		opts.Cavity, opts.CavityStrength = true, viewsCavity
		s, err := renderanime.NewSession(m, opts)
		if err == nil {
			c.PinDevice(s.DeviceInfo())
		}
		return s, err
	}
	own, err := open(b, image.Pt(c.Size.W, c.Size.H))
	if err != nil {
		return nil, err
	}
	defer func() { own.Close() }()
	if autoSize && c.Pinned.Device == rendercore.DeviceCPU {
		c.Size = clicore.Size{W: reviewCPUTile, H: reviewCPUTile}
		small, err := open(b, image.Pt(c.Size.W, c.Size.H))
		if err != nil {
			return nil, err
		}
		own.Close()
		own = small
	}
	w, h := c.Size.W, c.Size.H
	sheet := image.NewRGBA(image.Rect(0, 0, reviewCols*w+(reviewCols-1)*reviewGap, reviewRows*h+(reviewRows-1)*reviewGap))
	draw.Draw(sheet, sheet.Bounds(), image.NewUniform(color.RGBA{R: 16, G: 18, B: 24, A: 255}), image.Point{}, draw.Src)
	aspect := float32(w) / float32(h)
	big := image.Pt(2*w+reviewGap, 2*h+reviewGap)
	large, err := open(b, big)
	if err != nil {
		return nil, err
	}
	defer large.Close()
	a.WarnDevice(*c.Pinned)
	var other *renderanime.Session
	if source != nil {
		if other, err = open(source, image.Pt(w, h)); err != nil {
			return nil, err
		}
		defer other.Close()
	}
	label := func(at image.Point, text string, scale int) {
		mediacore.DrawLabel(sheet, at.Add(image.Pt(4, 4)), text, scale, color.RGBA{R: 245, G: 247, B: 250, A: 255}, color.RGBA{R: 16, G: 18, B: 24, A: 220})
	}
	scale := max(1, min(w, h)/160)
	put := func(s *renderanime.Session, cam *scene3d.Camera, col, row int, text string) error {
		img, _, err := s.Frame(cam)
		if err != nil && !errors.Is(err, rendercore.ErrEmptyRender) {
			return fmt.Errorf("%s: %w", strings.ToLower(text), err)
		}
		at := image.Pt(col*(w+reviewGap), row*(h+reviewGap))
		draw.Draw(sheet, image.Rectangle{Min: at, Max: at.Add(img.Bounds().Size())}, img, img.Bounds().Min, draw.Src)
		label(at, text, scale)
		return nil
	}
	bounds := rep.Bounds
	if err := put(large, scenecore8.FittedOrbitCamera(b, "", bounds, 32, 22, 38, float32(big.X)/float32(big.Y)), 0, 0, "REVIEW"); err != nil {
		return nil, err
	}
	views := []string{"front", "right", "back", "top"}
	if other != nil {
		views = []string{"front", "front", "right", "right"}
	}
	for i, v := range views {
		s, m, text := own, b, strings.ToUpper(v)
		if other != nil && i%2 == 1 {
			s, m, text = other, source, "SOURCE "+text
		}
		cam, err := scenecore8.FittedViewCamera(m, "", bounds, v, aspect)
		if err != nil {
			return nil, err
		}
		if err := put(s, cam, 2+i%2, i/2, text); err != nil {
			return nil, err
		}
	}
	for i, spot := range rep.Spots[:min(len(rep.Spots), reviewCols)] {
		text := fmt.Sprintf("CLOSE %c", 'A'+i)
		if spot.Finding > 0 {
			text = fmt.Sprintf("FINDING %d", spot.Finding)
		}
		if err := put(own, spotCamera(spot, aspect), i, 2, text); err != nil {
			return nil, err
		}
	}
	return sheet, nil
}

// spotCamera looks at a spot from its side, its radius filling the tile.
func spotCamera(s review.Spot, aspect float32) *scene3d.Camera {
	const fov = 30
	half := math3d.DegToRad(fov) / 2
	dist := s.Radius / float32(math.Sin(float64(half))) * max(1, 1/aspect)
	cam := scene3d.NewPerspectiveCamera(s.At.Add(s.From.Scale(dist)), 2*half, aspect, dist*0.02, dist*50)
	up := math3d.Vec3{Y: 1}
	if s.From.Y > 0.99 || s.From.Y < -0.99 {
		up = math3d.Vec3{Z: -1}
	}
	cam.LookAt(s.At, up)
	return cam
}
