package clireview

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/phase"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/beside"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/partnodes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/review"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenesurface"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ReviewCommand is the last look at a model before it is handed over.
var ReviewCommand = &cliassemble2.Command{
	Name:    "review",
	Args:    "<scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | model" + clicore.ModelArgExts + "> [more...]",
	Summary: "Build and look at a model in one go: make one .glb of one or more files where they stand, textured, check it, and draw one sheet with a large picture, the standard views, close-ups of what you name and a row for each clip, with the faults that kiln can measure, worst first, each with the command or key that fixes it",
	Define:  defineReview,
}

const (
	// reviewLines is how many lines kiln review prints at most.
	reviewLines = 18
	// reviewFindings is how many findings it names, two lines each; -json lists them all.
	reviewFindings = 5
	// reviewMaps is how many texels across the maps of a sculpt are in a model that is handed in.
	reviewMaps = 2048
	// draftMaps is how many a sculpt has that is only looked at, and draftBlur how many pixels of a close-up one of them may cover before the draft gets maps of reviewMaps.
	draftMaps = 1024
	draftBlur = 2
	// draftZoom is the zoom of a camera above which that is known before the model is built.
	draftZoom = 4
	// reviewTopMaterials is how many materials it names with their triangles.
	reviewTopMaterials = 4
	// reviewManyMaterials is how many materials a model may have before it is told what they cost an engine.
	reviewManyMaterials = 24
	// reviewErrors is how many errors of a check it prints.
	reviewErrors = 3
	// reviewCols lays the sheet out: the large picture takes two by two tiles, four views stand beside it, and the rows below hold the close-ups and then the clips.
	reviewCols = 4
	reviewGap  = 2
	// reviewTile is the side of a small tile, and reviewPixels what the whole sheet has at most, which makes the tiles of one with many rows smaller: about 1,500 tokens for a model that looks at it. At this size one percent of a model's height is five pixels of the large picture.
	reviewTile   = 270
	reviewPixels = 1_125_000
	// reviewCPUTile is the side of a small tile where there is no GPU: a picture costs as much as it has pixels there, so these halve the wait.
	reviewCPUTile = 200
)

type ReviewResult struct {
	clicore.JSONResult
	Scene  string `json:"scene"`
	Source string `json:"source,omitempty"`
	// Draft is set when the sheet shows a sculpt that kiln sculpt -draft built, as it does without -glb: the figures and the findings are then those of the draft.
	Draft bool `json:"draft,omitempty"`
	// Files are the files of a build of several, and Model the .glb that -glb wrote.
	Files     []string `json:"files,omitempty"`
	Model     string   `json:"model,omitempty"`
	File      string   `json:"file,omitempty"`
	Triangles int      `json:"triangles"`
	Vertices  int      `json:"vertices"`
	Parts     int      `json:"parts"`
	// Nodes are the nodes and draw calls of the .glb that -glb wrote of a CAD file.
	Nodes *partnodes.Count `json:"nodes,omitempty"`
	// Weight is what the .glb that -glb wrote draws with, and what it was spared.
	Weight *partnodes.Weight `json:"weight,omitempty"`
	// Materials are the triangles of each material, the most first.
	Materials  []review.MaterialTriangles `json:"materials,omitempty"`
	TileWidth  int                        `json:"tileWidth"`
	TileHeight int                        `json:"tileHeight"`
	// Raised is how far -ground moved a finished model up, in metres.
	Raised float64 `json:"raised,omitempty"`
	// StudioLit is set when the scene has no light of its own and the sheet shows it under a studio rig.
	StudioLit bool `json:"studioLit,omitempty"`
	// Clips are the clips the sheet shows, and Motion is what the skeleton and the clips of a .glb measure.
	Clips  []string      `json:"clips,omitempty"`
	Motion *ReviewMotion `json:"motion,omitempty"`
	// Bytes is the size of the .glb that is looked at or written.
	Bytes int `json:"bytes,omitempty"`
	// Findings are the measured faults, worst first.
	Findings []review.Finding `json:"findings"`
	// Plainest are the places with the least to look at, where a second pass shows most.
	Plainest []review.Finding `json:"plainest,omitempty"`
	// Questions are what is left to judge, asked of this model, the weightiest first.
	Questions []review.Question `json:"questions,omitempty"`
	clicore.DeviceDoc
	// Traced is whether the large picture is path-traced, which needs a GPU with ray queries.
	Traced      bool   `json:"traced,omitempty"`
	promised    bool   // the picture lacks only shaders, which the next review has
	GOARCH      string `json:"goarch"`
	PixelSHA256 string `json:"pixelSha256,omitempty"`
}

func defineReview(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	c := clicore.AddCommon(fs, true, true)
	c.Size = clicore.Size{W: reviewTile, H: reviewTile}
	sizeFlag := fs.Lookup("size")
	sizeFlag.Usage = fmt.Sprintf("size `N|WxH` of a small tile; the sheet is 4 of them wide and 3 high, with more rows for more than four -at and for clips, and the large picture takes 2 by 2. The default is less on a sheet of more rows, and %dx%d at most without a GPU", reviewCPUTile, reviewCPUTile)
	sizeFlag.DefValue = c.Size.String()
	fs.Var(&c.Vars.Params, "param", clicore.ParamUsage)
	fs.BoolVar(&c.Vars.NoCache, "no-cache", false, clicore.NoCacheUsage)
	var out, source, glb, texture, as, skip, maps string
	var ats reviewAts
	var wear float64
	var ground bool
	fs.StringVar(&out, "o", "", "output sheet PNG `file` (default out/<name>-review.png); when the build fails, the sheet of an earlier run that this names is deleted")
	fs.StringVar(&glb, "glb", "", "also write the model to this .glb `file`, with a sculpt in full, which without -glb is a draft as kiln sculpt -draft builds it, on the GPU where there is one; built, with the materials of CAD files and assemblies textured as kiln texture -auto does, and several files joined with one draw call a material; it is checked as kiln check does, and the sheet shows it. A scene is written as kiln export does and shown in its own light. After a failed build the file of an earlier run stays")
	fs.Var(&ats, "at", fmt.Sprintf("show this from close by, up to %d times: the `name` of a part, node, material or file, or of a group or primitive in a sculpt file, a place x,y,z,radius in metres, or a camera such as 'orbit=180,10 on=shade zoom=2'; without orbit it is seen from the side that shows most of it. With clip=walk t=0.3 before any of these it is seen at that moment of a clip, in seconds or as t=30%%, and a bone or a word such as knee or left hand names a place too", reviewPlaces))
	fs.StringVar(&texture, "texture", "", "auto gives the flat-coloured materials of CAD files and assemblies wood grain, metal, cloth and the like, as their names say, and off leaves them plain (default auto with -glb or several files)")
	fs.StringVar(&as, "as", "", "comma-separated `material=surface` pairs for materials whose name does not say what they are, as in kiln texture -auto -as; one list serves all files")
	fs.StringVar(&skip, "skip", "", "comma-separated `materials` to leave as they are, by name or glob; one list serves all files")
	fs.Float64Var(&wear, "wear", 0, "how used the textured materials look, an `amount` in [0, 1]")
	fs.StringVar(&maps, "maps", "", fmt.Sprintf("bake the colours and the fine relief of a sculpt to maps this many `texels` wide, a power of two from 64 to 4096, or auto for what kiln sculpt picks (default %d with -glb, else %d, or %d where a close-up would blur them)", reviewMaps, draftMaps, reviewMaps))
	fs.BoolVar(&ground, "ground", false, "stand the whole on y = 0; a finished model file itself stays as it is, and -glb writes the one that stands")
	fs.StringVar(&source, "source", "", "the finer `model` this one was reduced from, to name what the reduction lost; found by itself for a name_lod1.glb with a name_lod0.glb or name.glb beside it; none turns that off")
	var look func(args []string, sharp bool) error
	// look runs the command. sharp gives the draft of a sculpt maps of reviewMaps.
	look = func(args []string, sharp bool) error {
		if err := c.Validate(fs); err != nil {
			return err
		}
		asked, finer := c.Vars, source
		if len(args) == 0 {
			return clicore.Usagef("review takes a scene or model file, or several that make one model")
		}
		if c.TSet && c.Anim == "" {
			return cliassemble2.NoAnimError(args[0])
		}
		path := args[0]
		if len(args) > 1 && (c.Vars.Args() != nil || c.Anim != "" || source != "") {
			return clicore.Usagef("-param, -anim and -source need one file, got %d", len(args))
		}
		if err := clibakemaps.RequireModelVars(c.Vars, path); err != nil {
			return err
		}
		if len(ats) > reviewPlaces {
			return clicore.Usagef("-at may be given %d times, got %d", reviewPlaces, len(ats))
		}
		build, err := reviewBuildOf(fs, args, c.Vars, glb, texture, as, skip, wear, ground)
		if err != nil {
			return err
		}
		if build != nil {
			sharp = sharp || slices.ContainsFunc(ats, func(at reviewAt) bool { return at.zoom > draftZoom })
			if build.maps = reviewMaps; build.draft && !sharp {
				build.maps = draftMaps
			}
			if maps != "" && maps != "auto" {
				n, err := strconv.Atoi(maps)
				if err != nil || n < 64 || n > 4096 || n&(n-1) != 0 {
					return clicore.Usagef("-maps must be auto or a power of two from 64 to 4096, got %q", maps)
				}
				build.maps = n
			} else if maps == "auto" {
				build.maps = 0
			}
			if clicore.FlagSet(fs, "device") {
				build.device = fs.Lookup("device").Value.String()
			}
		} else if maps != "" {
			return clicore.Usagef("-maps goes with -glb or several files")
		}
		var absent []error
		for _, p := range args {
			if _, err := os.Stat(p); err != nil {
				absent = append(absent, err)
			}
		}
		if err := errors.Join(absent...); err != nil {
			return err
		}
		if out == "" {
			out = filepath.Join("out", clicore.SceneBase(cmp.Or(glb, path))+"-review.png")
		}
		switch source {
		case "":
			source = finerSibling(path)
		case "none":
			source = ""
		}
		doc := ReviewResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "review"},
			Scene:      path, Source: source, TileWidth: c.Size.W, TileHeight: c.Size.H, GOARCH: runtime.GOARCH,
			Findings: []review.Finding{},
		}
		if len(args) > 1 {
			doc.Files = args
		}
		// failed ends a run whose build failed. A picture or a model of an earlier run must not pass for one of this run.
		failed := func(ds []diag.Diagnostic, err error) error {
			if _, usage := errors.AsType[*clicore.UsageError](err); usage {
				return err
			}
			if clicore.FlagSet(fs, "o") {
				removeSheet(out)
			}
			doc.NotWritten = cmp.Or(glb, out)
			doc.Diagnostics = ds
			if err != nil {
				doc.Error = err.Error()
			}
			if !c.Json {
				doc.Diagnostics = slices.DeleteFunc(slices.Clone(ds), func(d diag.Diagnostic) bool { return d.Severity != diag.Error })
			}
			return a.Finish(c.Json, &doc, &doc.JSONResult)
		}

		// What is built is looked at as the file it became, except that a scene keeps its own light.
		shown, name := path, path
		made, id, dir := "", "", ""
		var inputs []reviewInput
		var built []diag.Diagnostic
		if build != nil {
			if dir, err = os.MkdirTemp("", "kiln-review-*"); err != nil {
				return err
			}
			defer os.RemoveAll(dir)
			phase.Mark("start")
			joined, ins, ds, err := build.run(a, dir)
			phase.Mark("build.run")
			if err != nil || diag.HasErrors(ds) {
				return failed(ds, err)
			}
			if made, inputs, built = joined, ins, ds; len(args) > 1 || clispatial.IsModelFile(path) {
				shown, name = made, cmp.Or(glb, path)
				c.Vars = clicore.ModelVars{NoCache: c.Vars.NoCache}
			}
			doc.BuildCache, doc.Raised = ins[0].use, ins[0].raised
			for _, in := range ins[1:] {
				if in.use != climesh.BuildCacheHit {
					doc.BuildCache = in.use
				}
			}
			if raw, err := os.ReadFile(made); err == nil && shown == made && !c.Vars.NoCache {
				id = clicore.ContentHash(raw)
			}
		} else if id = modelID(path, c.Vars); id != "" {
			if kind, _ := cliassemble2.ModelBuilder(path); kind != "" {
				doc.BuildCache = climesh.BuildCacheHit
			}
		}
		seen, stdout := &seenModel{}, a.Stdout
		if !c.Json {
			seen = openSeen(args, glb, shown, id)
		}
		kept := openLook(a, fs, args, id, out, source, built, doc.BuildCache)
		if sheet, report, ok := kept.kept(a); ok {
			if glb != "" {
				if _, _, err := build.write(made); err != nil {
					return err
				}
			}
			if err := mediaexr.WriteFile(out, sheet); err != nil {
				return err
			}
			if err := report(); err != nil {
				return err
			}
			seen.report(stdout)
			return nil
		}
		a := kept.record(a)
		phase.Mark("kept?")
		in, err := cliassemble2.LoadRenderInputs(shown, c)
		phase.Mark("load")
		if err != nil {
			return failed(built, err)
		}
		doc.Diagnostics = append(built, renamed(in.Ds, shown, name)...)
		if build == nil {
			doc.BuildCache = in.BuildCache
			kept.use = in.BuildCache
		}
		if diag.HasErrors(doc.Diagnostics) {
			return failed(doc.Diagnostics, nil)
		}
		b := in.Sc.Built
		unlight, lit := studioLight(b)
		defer unlight()
		doc.StudioLit = lit
		if in.Clip != nil {
			t, err := c.PoseTime(in.Clip)
			if err != nil {
				return err
			}
			in.Clip.Pose(t)
		}
		opts := review.Options{Path: name, Rebuilt: build != nil, Authored: authoredSource(path), Quote: clibakemaps.ShellQuote}
		opts.Unit = authoredUnit(opts.Authored)
		parts := modelParts(b)
		if len(args) > 1 {
			opts.Authored, opts.Unit = "", 1
			parts = joinedParts(inputs, b)
			opts.AuthoredAt = func(p math3d.Vec3) (string, float64) { return authoredAt(inputs, p) }
		}
		if source != "" {
			from := source
			if doc.Raised != 0 {
				if from, err = raisedSource(a, source, doc.Raised, dir); err != nil {
					return err
				}
			}
			sc, _, _, err := cliassemble2.LoadModelScene(from, "", 1, clicore.ModelVars{})
			if err != nil {
				return err
			}
			if sc == nil {
				return clicore.Usagef("-source: %s cannot be read; kiln check %s says why", source, source)
			}
			defer scenecore8.PreviewDefaultStudio(sc.Built)()
			opts.Source, opts.SourcePath = sc.Built, source
		}
		written := sync.OnceValue(func() []reviewPart {
			if build == nil {
				return sculptParts(path, c.Vars, 0)
			}
			var out []reviewPart
			for _, in := range inputs {
				out = append(out, sculptParts(in.file, build.vars, in.raised)...)
			}
			return out
		})
		opts.Named = namedThings(b, slices.Concat(parts, written()))
		var labels []string
		posed, still := ats.posed()
		if len(posed) > 0 && (in.Clip != nil || !clispatial.IsModelFile(shown)) {
			return clicore.Usagef("-at with clip= or t= shows a moment of a model's own clips; kiln frames draws those of a scene")
		}
		if len(still) > 0 {
			bounds, _, err := scenecore8.TargetBounds(b, "")
			if err != nil {
				return err
			}
			var ds []diag.Diagnostic
			opts.Places, labels, ds = still.places(name, parts, bonesOf(b), written, bounds)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
		}
		phase.Mark("source+parts")
		rep, err := review.Look(b, opts)
		phase.Mark("look")
		if err != nil {
			return failed(append(doc.Diagnostics, climesh.EmptyRenderDiag(path, nil, renderlookdev.Stats{})), nil)
		}
		if build != nil && build.draft {
			doc.Draft = true
			if maps == "" && !sharp && blurred(b, rep.Spots, c.Size.W) {
				c.Vars, source = asked, finer
				return look(args, true)
			}
		}
		phase.Mark("blurred")
		// Only a model that loads and shows something replaces the one of an earlier run.
		if glb != "" {
			if doc.Nodes, doc.Weight, err = build.write(made); err != nil {
				return err
			}
			doc.Model = glb
		}
		doc.Findings, doc.Plainest = append(doc.Findings, rep.Findings...), rep.Plain
		doc.Triangles, doc.Vertices, doc.Parts, doc.Materials = rep.Triangles, rep.Vertices, rep.Parts, rep.Materials
		var checked func() ([]diag.Diagnostic, error)
		if build != nil {
			checked = build.check(a, shown, name, id)
			defer checked()
		}
		motion, smear := func() *ReviewMotion { return nil }, func() *review.Finding { return nil }
		if in.Clip == nil {
			motion = reviewMotion(shown, id)
			defer motion()
			smear = reviewSmear(shown, id, rep.Bounds)
			defer smear()
		}

		var moments []reviewMoment
		var unseen []string
		if len(posed) > 0 {
			var ds []diag.Diagnostic
			moments, ds = posed.moments(shown, name, in, c)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
		} else if in.Clip == nil && clispatial.IsModelFile(shown) {
			var clips []reviewClip
			clips, unseen = reviewModelClips(shown, in, c)
			for _, cl := range clips {
				doc.Clips = append(doc.Clips, cl.name)
			}
			moments = clipMoments(b, clips)
		}
		view := id
		if in.Clip != nil {
			view = ""
		}
		phase.Mark("clips")
		sheet, traced, late, err := reviewSheet(a, c, b, view, opts.Source, rep, labels, moments, !clicore.FlagSet(fs, "size"))
		if err != nil {
			return err
		}
		phase.Mark("sheet")
		doc.DeviceDoc = clicore.DeviceDocOf(*c.Pinned)
		doc.TileWidth, doc.TileHeight = c.Size.W, c.Size.H
		doc.Traced = traced
		if late {
			// The same sheet is drawn anew the next time.
			kept.slot = nil
			doc.promised = compileBeside()
		}
		if f := smear(); f != nil {
			doc.Findings = append(doc.Findings, *f)
		}
		doc.Questions = reviewAsked(b, rep, doc.Findings, sheet, image.Pt(2*c.Size.W+reviewGap, 2*c.Size.H+reviewGap), moments)
		if err := climesh.WritePNGFile(out, sheet); err != nil {
			return err
		}
		phase.Mark("write png")
		doc.File, doc.PixelSHA256 = out, renderanime.PixelHash(sheet)
		if build != nil {
			ds, err := checked()
			if err != nil {
				return err
			}
			for _, d := range ds {
				if doc.Draft && slices.Contains(draftUnsaid, d.Code) {
					continue
				}
				if !slices.ContainsFunc(doc.Diagnostics, func(e diag.Diagnostic) bool { return e.Code == d.Code && e.Message == d.Message }) {
					doc.Diagnostics = append(doc.Diagnostics, d)
				}
			}
		}
		phase.Mark("wait check")
		doc.Motion = motion()
		phase.Mark("wait motion")
		if info, err := os.Stat(cmp.Or(doc.Model, shown)); err == nil && strings.EqualFold(filepath.Ext(shown), ".glb") && (glb != "" || shown == path) {
			doc.Bytes = int(info.Size())
		}
		beside.Release()
		if c.Json {
			if err := a.Finish(true, &doc, &doc.JSONResult); err != nil {
				return err
			}
			kept.keep(out)
			return nil
		}
		for _, line := range reviewText(&doc, rep, unseen, build != nil) {
			fmt.Fprintln(a.Stdout, line)
		}
		// The findings are the report: the warnings of loading are counted in it rather than printed one by one.
		quiet := doc.JSONResult
		quiet.Diagnostics = nil
		if err := a.Finish(false, &doc, &quiet); err != nil {
			return err
		}
		seen.report(stdout)
		if diag.HasErrors(doc.Diagnostics) {
			return clicore.ErrReported
		}
		kept.keep(out)
		return nil
	}
	return func(args []string) error {
		if order := os.Getenv(shaderEnv); order != "" {
			compileShaders(order)
			return nil
		}
		return look(args, false)
	}
}

// reviewBuildOf is what the flags of fs ask to be built of files, or nil for a file that is looked at as kiln render shows it.
func reviewBuildOf(fs *flag.FlagSet, files []string, vars clicore.ModelVars, glb, texture, as, skip string, wear float64, ground bool) (*reviewBuild, error) {
	b := &reviewBuild{files: files, vars: vars, out: glb, wear: wear, ground: ground}
	if glb != "" {
		if !strings.EqualFold(filepath.Ext(glb), ".glb") {
			return nil, clicore.Usagef("-glb %q must end with .glb", glb)
		}
		for _, f := range files {
			if sameFile(f, glb) {
				return nil, clicore.Usagef("-glb %s is the file to look at; give another name to write to, or leave -glb out", glb)
			}
		}
	}
	look := as != "" || skip != "" || clicore.FlagSet(fs, "wear")
	switch texture {
	case "":
		b.textured = glb != "" || len(files) > 1 || look
	case "auto":
		b.textured = true
	case "off":
		if look {
			return nil, clicore.Usagef("-as, -skip and -wear go with -texture auto")
		}
	default:
		return nil, clicore.Usagef("-texture must be auto or off, got %q", texture)
	}
	if !(wear >= 0 && wear <= 1) {
		return nil, clicore.Usagef("-wear must be between 0 and 1, got %v", wear)
	}
	list := func(s string) []string {
		return strings.FieldsFunc(strings.ReplaceAll(s, ", ", ","), func(r rune) bool { return r == ',' })
	}
	b.skip = list(skip)
	for _, p := range b.skip {
		if _, err := filepath.Match(p, ""); err != nil {
			return nil, clicore.Usagef("-skip: bad glob %q", p)
		}
	}
	for _, pair := range list(as) {
		material, surface, _ := strings.Cut(pair, "=")
		p := scenesurface.As{Material: strings.TrimSpace(material), Surface: scenesurface.Surface(strings.ToLower(strings.TrimSpace(surface)))}
		if p.Material == "" || !slices.Contains(scenesurface.Surfaces, p.Surface) {
			names := make([]string, len(scenesurface.Surfaces))
			for i, s := range scenesurface.Surfaces {
				names[i] = string(s)
			}
			return nil, clicore.Usagef("-as %q must be material=surface, one of %s", pair, strings.Join(names, ", "))
		}
		b.as = append(b.as, p)
	}
	grounded, dressed, sculpts := len(files) > 1, false, false
	for _, f := range files {
		kind, _ := cliassemble2.ModelBuilder(f)
		grounded = grounded || kind != "" || clispatial.IsModelFile(f)
		dressed = dressed || kind == "cad" || kind == "assemble"
		sculpts = sculpts || kind == "sculpt"
		if msg, ok := authoruv.NotSceneMessage(f); ok {
			return nil, clicore.Usagef("%s", msg)
		}
	}
	if look && !dressed {
		return nil, clicore.Usagef("-as, -skip and -wear are for .cad.yaml and .assembly.yaml files; a material of a sculpt says what it is with surface:, and kiln texture -auto textures a finished model")
	}
	if ground && !grounded {
		return nil, clicore.Usagef("-ground is for models, and %s is a scene, whose objects stand where it places them; leave -ground out", files[0])
	}
	b.draft = sculpts && glb == ""
	if glb == "" && len(files) == 1 && !b.textured && !ground && !b.draft {
		return nil, nil
	}
	return b, nil
}

// sameFile reports whether two paths name one file.
func sameFile(a, b string) bool {
	sa, errA := os.Stat(a)
	sb, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(sa, sb)
}

// removeSheet deletes the picture at path, and nothing that is not one: -o may name another file by mistake.
func removeSheet(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	head := make([]byte, 8)
	_, err = io.ReadFull(f, head)
	f.Close()
	if err == nil && string(head) == "\x89PNG\r\n\x1a\n" {
		_ = os.Remove(path)
	}
}

// joinedParts are the parts of the inputs, each also by the name of its file, where they stand in the model b made of them, which -ground may have moved.
func joinedParts(inputs []reviewInput, b *scenemodel.Built) []reviewPart {
	all := math3d.AABBEmpty()
	for i := range inputs {
		for j := range inputs[i].parts {
			all = all.Union(inputs[i].parts[j].box)
		}
	}
	up := math3d.Vec3{}
	if now, ok, err := scenecore8.TargetBounds(b, ""); ok && err == nil {
		up.Y = now.Min.Y - all.Min.Y
	}
	var out []reviewPart
	for i := range inputs {
		for j := range inputs[i].parts {
			p := &inputs[i].parts[j]
			p.box = math3d.AABB{Min: p.box.Min.Add(up), Max: p.box.Max.Add(up)}
			if name := clicore.SceneBase(inputs[i].file); !slices.Contains(p.names, name) {
				p.names = append(p.names, name)
			}
			out = append(out, *p)
		}
	}
	return out
}

// reviewText is what kiln review prints, at most reviewLines lines. Unseen are the clips without a row, and built says that the model was built and checked for this sheet, whose errors then come before the findings and whose warnings fill the lines left.
func reviewText(doc *ReviewResult, rep *review.Report, unseen []string, built bool) []string {
	size := rep.Bounds.Size()
	name := doc.Scene
	if doc.Model != "" {
		name = doc.Model + " written"
	} else if len(doc.Files) > 0 {
		name = strings.Join(doc.Files, " + ")
	}
	parts := fmt.Sprintf("%d parts", doc.Parts)
	if doc.Nodes != nil {
		parts += " in " + doc.Nodes.String()
	}
	if doc.Weight != nil && doc.Weight.Shared > 0 {
		parts += fmt.Sprintf(", %d materials, %d fewer since those that differ only in colour are one", doc.Weight.Materials, doc.Weight.Shared)
	}
	lines := []string{
		doc.File,
		fmt.Sprintf("%s: %d triangles, %s, %.3g x %.3g x %.3g m", name, doc.Triangles, parts, size.X, size.Y, size.Z),
	}
	if doc.Bytes > 0 {
		lines[1] += fmt.Sprintf(", %.3g MB", float64(doc.Bytes)/1e6)
	}
	if doc.Source != "" {
		lines[1] += ", measured against " + doc.Source
	}
	if doc.Raised != 0 {
		lines[1] += fmt.Sprintf(", put on y = 0, %.3g m from where it was", math.Abs(doc.Raised))
		if doc.Model == "" {
			lines[1] += ", for this sheet only: -glb writes it so"
		}
	}
	if doc.promised {
		lines = append(lines, "REVIEW is drawn simply while the GPU's shaders compile, which takes a minute once: later reviews path-trace it")
	} else if !doc.Traced && slices.ContainsFunc(doc.Questions, func(q review.Question) bool { return q.Tile == "METAL" || q.Tile == "GLASS" }) {
		lines = append(lines, "no path tracing here: metal and glass look simpler in these tiles than they are")
	}
	if doc.Draft {
		lines = append(lines, "draft: sculpts have half the grid and smaller maps, and these are its figures; -glb builds in full and checks the mesh")
		for _, d := range doc.Diagnostics {
			if d.Code == diag.CodeSculptDraftDetail {
				lines = append(lines, "not a fault: "+d.Message)
			}
		}
	}
	if doc.StudioLit {
		lines[1] += ", without a light of its own, so shown in a studio"
	}
	if doc.Nodes != nil && doc.Nodes.Advice() != "" {
		lines = append(lines, doc.Nodes.Advice())
	}
	if len(doc.Materials) > 1 {
		lines = append(lines, reviewMaterials(doc.Materials, doc.Weight))
	}
	lines = append(lines, doc.Motion.lines(cmp.Or(doc.Model, doc.Scene))...)
	if len(unseen) > 0 {
		lines = append(lines, "clips not shown: "+strings.Join(unseen, ", ")+"; kiln frames -clip <name> "+clibakemaps.ShellQuote(cmp.Or(doc.Model, doc.Scene))+" shows one")
	}
	errs := 0
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeCADJointsBare {
			lines = append(lines, d.Message+"; "+d.Fix)
		}
		if built && d.Code == diag.CodeSculptResolutionLowered {
			// The surfaces are not as they were asked for, which the questions further down would bury.
			lines = append(lines, d.String())
		}
		if d.Severity != diag.Error {
			continue
		}
		if errs++; errs <= reviewErrors {
			lines = append(lines, d.String())
		}
	}
	if errs > reviewErrors {
		lines = append(lines, fmt.Sprintf("and %d more errors: -json lists them", errs-reviewErrors))
	}
	for i, f := range doc.Findings {
		if i == reviewFindings {
			lines = append(lines, fmt.Sprintf("and %d more: -json lists them", len(doc.Findings)-i))
			break
		}
		lines = append(lines, fmt.Sprintf("%d. %s: %s", i+1, f.Code, f.Message), "   fix: "+f.Fix)
	}
	if len(doc.Findings) == 0 && errs == 0 {
		lines = append(lines, "no measurable fault")
	}
	if errs == 0 {
		// A clip may be worth what it stretches, so that alone leaves the rest to be judged.
		if len(rep.Findings) == 0 {
			lines = append(lines, reviewAskedLines(doc.Questions)...)
		}
		lines = append(lines, reviewPlain(doc.Plainest)...)
	}
	if built {
		lines = append(lines, reviewWarnings(doc.Diagnostics, reviewLines-len(lines))...)
		return lines[:min(len(lines), reviewLines)]
	}
	codes := map[string]int{}
	var order []string
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeReviewAtUnknown {
			// It was asked for, so what there is instead is said at once.
			lines = append(lines, d.String())
		} else if d.Severity == diag.Warning {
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

// reviewMaterials says in a line which materials have the most triangles.
func reviewMaterials(ms []review.MaterialTriangles, written *partnodes.Weight) string {
	top := ms[:min(len(ms), reviewTopMaterials)]
	said := make([]string, len(top), len(top)+1)
	for i, m := range top {
		said[i] = fmt.Sprintf("%s %d", m.Material, m.Triangles)
	}
	if rest := ms[len(top):]; len(rest) > 0 {
		n := 0
		for _, m := range rest {
			n += m.Triangles
		}
		said = append(said, fmt.Sprintf("%d more %d", len(rest), n))
	}
	line := "triangles by material: " + strings.Join(said, ", ")
	n := len(ms)
	if written != nil {
		n = written.Materials
	}
	if n > reviewManyMaterials {
		line += fmt.Sprintf("; %d materials are as many draw calls, so let what looks alike share one", n)
	}
	return line
}

// reviewPlain says where the model is plainest, for the one round of improvements after the repairs.
func reviewPlain(plain []review.Finding) []string {
	if len(plain) == 0 {
		return nil
	}
	lines := []string{"plainest that can be measured, for that pass:"}
	for _, f := range plain {
		lines = append(lines, fmt.Sprintf("- %s: %s; %s", f.Code, f.Message, f.Fix))
	}
	return lines
}

// reviewWarnings are the warnings of ds in at most n lines, one of each code, and how many more there are like it, but for those reviewText says further up.
func reviewWarnings(ds []diag.Diagnostic, n int) []string {
	count := map[string]int{}
	var first []diag.Diagnostic
	for _, d := range ds {
		if d.Severity != diag.Warning || diag.IsNote(d) || d.Code == diag.CodeSculptResolutionLowered {
			continue
		}
		if count[d.Code]++; count[d.Code] == 1 {
			first = append(first, d)
		}
	}
	// What was asked for and not found, or lost, comes first.
	slices.SortStableFunc(first, func(a, b diag.Diagnostic) int {
		asked := func(d diag.Diagnostic) int {
			if d.Code == diag.CodeReviewAtUnknown || d.Code == diag.CodeTextureAsUnused || d.Code == diag.CodeModelDroppedContent {
				return 0
			}
			return 1
		}
		return asked(a) - asked(b)
	})
	var lines []string
	for i, d := range first {
		if i == n-1 && len(first) > n {
			lines = append(lines, fmt.Sprintf("and %d more kinds of warnings: -json lists them", len(first)-i))
			break
		}
		if i >= n {
			break
		}
		line := d.String()
		if more := count[d.Code] - 1; more > 0 {
			line += fmt.Sprintf(" (%d more like it)", more)
		}
		lines = append(lines, line)
	}
	return lines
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

// reviewTileSize is the side of the small tiles of a sheet of rows rows that has no more than reviewPixels.
func reviewTileSize(rows int) int {
	side := reviewTile
	for (reviewCols*side+(reviewCols-1)*reviewGap)*(rows*side+(rows-1)*reviewGap) > reviewPixels {
		side--
	}
	return side
}

// studioLight lights b for its pictures when it has no light that shows it, or only that of a model file, until restore. bare says that nothing could be seen of it, as of a scene that has no light yet.
func studioLight(b *scenemodel.Built) (restore func(), bare bool) {
	if len(b.Lights) == 0 && b.Environment.IBLIntensity <= 0 {
		return scenecore8.ApplyPreviewStudio(b), true
	}
	return scenecore8.PreviewDefaultStudio(b), false
}

// reviewSheet draws the sheet of b, the model at shown: the model large, four views, or two beside the same views of source, the close-ups that rep asks for, those of its places called labels, and below them the moments of clips. With autoSize it takes smaller tiles for many rows and where there is no GPU, and leaves their size in c. The views of a model whose content is id are kept. Traced says that the large picture is path-traced, and late that it lacks only shaders.
func reviewSheet(a *cliassemble2.App, c *clicore.Common, b *scenemodel.Built, shown, id string, source *scenemodel.Built, rep *review.Report, labels []string, moments []reviewMoment, autoSize bool) (_ *image.RGBA, traced, late bool, _ error) {
	closeRows := max(1, (len(rep.Spots)+reviewCols-1)/reviewCols)
	rows := 2 + closeRows
	for _, m := range moments {
		rows = max(rows, 2+closeRows+m.row+1)
	}
	if autoSize {
		side := reviewTileSize(rows)
		c.Size = clicore.Size{W: side, H: side}
	}
	open := func(m *scenemodel.Built, size image.Point) (*renderanime.Session, error) {
		opts := c.RenderOptions()
		opts.W, opts.H = size.X, size.Y
		opts.Cavity, opts.CavityStrength = true, viewsCavity
		return renderanime.NewSession(m, opts)
	}
	// Several pictures are drawn at once on copies of the model. One that is posed, and a scene, whose objects may hold what a renderer changes, is loaded again for each.
	drawn, apart := b, clispatial.IsModelFile(shown) && len(moments) == 0
	if apart {
		drawn = drawingCopy(b)
	}
	var first *renderanime.Session
	if c.SessionDevice() == rendercore.DeviceCPU {
		c.PinDevice(rendercore.CPUDeviceInfo(c.Device, ""))
	} else {
		// Only a session knows whether there is a GPU.
		var err error
		if first, err = open(drawn, image.Pt(c.Size.W, c.Size.H)); err != nil {
			return nil, false, false, err
		}
		c.PinDevice(first.DeviceInfo())
	}
	phase.Mark(" open session")
	if autoSize && c.Pinned.Device == rendercore.DeviceCPU && c.Size.W > reviewCPUTile {
		c.Size = clicore.Size{W: reviewCPUTile, H: reviewCPUTile}
		if first != nil {
			first.Close()
			first = nil
		}
	}
	a.WarnDevice(*c.Pinned)
	w, h := c.Size.W, c.Size.H
	size, big := image.Pt(w, h), image.Pt(2*w+reviewGap, 2*h+reviewGap)
	aspect := float32(w) / float32(h)
	opts := c.RenderOptions()
	opts.Cavity, opts.CavityStrength = true, viewsCavity

	main := newReviewPainter(drawn, id, size, big, open, func(m *reviewMoment) (*animimport.Clip, error) { return m.clip, nil })
	defer main.close()
	if first != nil {
		main.use(first)
	}
	another := func() (*reviewPainter, error) {
		if apart {
			return newReviewPainter(drawingCopy(b), id, size, big, open, nil), nil
		}
		return loadPainter(c, shown, id, size, big, open)
	}
	var other *reviewPainter
	if source != nil {
		other = newReviewPainter(source, "", size, big, open, nil)
		defer other.close()
	}

	sheet := image.NewRGBA(image.Rect(0, 0, reviewCols*w+(reviewCols-1)*reviewGap, rows*h+(rows-1)*reviewGap))
	draw.Draw(sheet, sheet.Bounds(), image.NewUniform(color.RGBA{R: 16, G: 18, B: 24, A: 255}), image.Point{}, draw.Src)
	scale := max(1, min(w, h)/160)
	// put draws those of shots that are not kept and lays them all on the sheet.
	put := func(shots ...*reviewShot) error {
		var rest []*reviewShot
		for _, s := range shots {
			if s.img == nil && s.moment == nil {
				s.img = main.view(s).kept(s.cam, opts, *c.Pinned)
			}
			if s.img == nil {
				rest = append(rest, s)
			}
		}
		if err := drawShots(rest, main, another, opts, *c.Pinned); err != nil {
			return err
		}
		for _, s := range shots {
			at := image.Pt(s.col*(w+reviewGap), s.row*(h+reviewGap))
			draw.Draw(sheet, image.Rectangle{Min: at, Max: at.Add(s.img.Bounds().Size())}, s.img, s.img.Bounds().Min, draw.Src)
			mediacore.DrawLabel(sheet, at.Add(image.Pt(4, 4)), s.text, scale, color.RGBA{R: 245, G: 247, B: 250, A: 255}, color.RGBA{R: 16, G: 18, B: 24, A: 220})
		}
		phase.Mark(" view " + text)
		show(img, col, row, text)
		return nil
	}

	bounds := rep.Bounds
	large := &reviewShot{cam: scenecore8.FittedOrbitCamera(b, "", bounds, 32, 22, 38, float32(big.X)/float32(big.Y)), text: "REVIEW", large: true}
	trace := traceBeside(id, b, large.cam, big, *c.Pinned)
	// An error below must not leave the tracer with a model that is changed.
	defer trace.wait(0)
	views := []string{"front", "right", "back", "top"}
	if other != nil {
		views = []string{"front", "front", "right", "right"}
	}
	var small []*reviewShot
	for i, v := range views {
		s, m := &reviewShot{col: 2 + i%2, row: i / 2, text: strings.ToUpper(v)}, b
		if other != nil && i%2 == 1 {
			m, s.by, s.text = source, other, "SOURCE "+s.text
		}
		var err error
		if s.cam, err = scenecore8.FittedViewCamera(m, "", bounds, v, aspect); err != nil {
			return nil, false, false, err
		}
		small = append(small, s)
	}
	for i, spot := range rep.Spots {
		text := fmt.Sprintf("CLOSE %c", 'A'+i%reviewCols)
		if spot.Finding > 0 {
			text = fmt.Sprintf("FINDING %d", spot.Finding)
		} else if spot.Place > 0 {
			text = labels[spot.Place-1]
		} else if spot.Tile != "" {
			text = spot.Tile
		}
		small = append(small, &reviewShot{cam: spotCamera(spot, aspect), col: i % reviewCols, row: 2 + i/reviewCols, text: text})
	}
	if trace != nil {
		if err := put(small...); err != nil {
			return nil, false, false, err
		}
		small = nil
		large.img, late = trace.wait(shaderWait)
		traced = large.img != nil
	}
	posed, err := momentShots(main, moments, aspect, 2+closeRows)
	if err != nil {
		return nil, false, false, err
	}
	// The large picture takes longest, so it is not the last to be begun.
	if err := put(slices.Concat([]*reviewShot{large}, small, posed)...); err != nil {
		return nil, false, false, err
	}
	return sheet, traced, late, nil
}

// momentShots are the pictures of moments, whose first row is row, seen as the model stands in each, which p poses. It is at rest again afterwards.
func momentShots(p *reviewPainter, moments []reviewMoment, aspect float32, row int) ([]*reviewShot, error) {
	defer p.pose(nil)
	var out []*reviewShot
	for _, i := range inPoseOrder(moments) {
		m := &moments[i]
		p.pose(m.clip)
		m.clip.Pose(m.at)
		cam, err := m.camera(aspect)
		if err != nil {
			return nil, err
		}
		out = append(out, &reviewShot{cam: cam, col: m.col, row: row + m.row, text: m.label, moment: m})
	}
	return out, nil
}

// spotFOV is the field of view of a close-up in degrees.
const spotFOV = 30

// spotCamera looks at a spot from its side, its radius filling the tile.
func spotCamera(s review.Spot, aspect float32) *scene3d.Camera {
	half := math3d.DegToRad(spotFOV) / 2
	dist := s.Radius / float32(math.Sin(float64(half))) * max(1, 1/aspect)
	cam := scene3d.NewPerspectiveCamera(s.At.Add(s.From.Scale(dist)), 2*half, aspect, dist*0.02, dist*50)
	up := math3d.Vec3{Y: 1}
	if s.From.Y > 0.99 || s.From.Y < -0.99 {
		up = math3d.Vec3{Z: -1}
	}
	cam.LookAt(s.At, up)
	return cam
}
