package clitexpack

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

// viewsCommand renders a Blender-style multi-angle orthographic + isometric turnaround sheet of a scene or target object.
var ViewsCommand = &cliassemble2.Command{
	Name:    "views",
	Args:    "<scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | model" + clicore.ModelArgExts + ">",
	Summary: "Render a labelled multi-angle turnaround sheet (front, right, back, left, top, iso)",
	Define:  defineViews,
}

type viewTileResult struct {
	View        string `json:"view"`
	File        string `json:"file,omitempty"`
	PixelSHA256 string `json:"pixelSha256"`
	MS          int64  `json:"ms"`
}

// slowViewsMS is how long the full renderer may draw on the CPU before kiln views names the quicker -fast.
const slowViewsMS = 10_000

type ViewsResult struct {
	clicore.JSONResult
	Scene      string `json:"scene"`
	Target     string `json:"target,omitempty"`
	File       string `json:"file,omitempty"`
	TileWidth  int    `json:"tileWidth"`
	TileHeight int    `json:"tileHeight"`
	Cols       int    `json:"cols"`
	Shading    string `json:"shading,omitempty"`
	Fast       bool   `json:"fast,omitempty"`
	// Draft is whether -draft built the model, and DraftNote what such a build leaves out and does not check.
	Draft     bool   `json:"draft,omitempty"`
	DraftNote string `json:"draftNote,omitempty"`
	Wireframe bool   `json:"wireframe,omitempty"`
	clicore.DeviceDoc
	GOARCH      string `json:"goarch"`
	PixelSHA256 string `json:"pixelSha256,omitempty"`
	// DepthRange is the [near, far] view depths the tiles of -shading depth share, fitted to the views.
	DepthRange []float32        `json:"depthRange,omitempty"`
	Views      []viewTileResult `json:"views,omitempty"`
	// Reference is the -ref file and Compare the model's silhouette against each of its views, as kiln compare reports them.
	Reference string                    `json:"reference,omitempty"`
	Compare   []clibakemaps.CompareView `json:"compare,omitempty"`
}

func defineViews(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	c := clicore.AddCommon(fs, true, true)
	c.Size = clicore.Size{W: 320, H: 240}
	sizeFlag := fs.Lookup("size")
	sizeFlag.Usage = "size `N|WxH` of each view tile; the sheet is -cols tiles wide and as many rows as the views need, with 2 px between tiles, and its labels grow with the tiles"
	sizeFlag.DefValue = c.Size.String()
	fs.Var(&c.Vars.Params, "param", clicore.ParamUsage)
	fs.BoolVar(&c.Vars.NoCache, "no-cache", false, clicore.NoCacheUsage)
	var (
		out            string
		dir            string
		viewsStr       string
		target         string
		cols           int
		shading        string
		matcap         string
		fast           bool
		wireframe      bool
		wireframeColor string
		probes         string
		isolateStr     string
		hideStr        string
		studio         bool
		draft          bool
		ref            string
	)
	fs.StringVar(&out, "o", "", "output labelled sheet PNG `file` (default out/<scene name>-views.png)")
	fs.StringVar(&dir, "tiles-dir", "", "optional `directory` to also save each individual <view>.png tile")
	fs.StringVar(&viewsStr, "views", strings.Join(scenecore5.DefaultViews, ","), "comma-separated viewpoints to render (front, back, right, left, top, bottom, iso, isometric, dimetric)")
	fs.StringVar(&target, "target", "", "optional object `id` (and descendants) to frame instead of the whole scene")
	fs.IntVar(&cols, "cols", 3, "number of grid columns `N` in the sheet")
	fs.StringVar(&shading, "shading", rendercore.ShadingLit, "shading `mode`: lit, anime, clay, unlit, depth, normal, id, face-orientation, uv, matcap, ao, weights, texel-density or overdraw")
	fs.StringVar(&matcap, "matcap", "", "MatCap `preset` (clay, pearl, chrome, normal) or PNG/JPEG sphere-map image file for -shading matcap")
	fs.BoolVar(&fast, "fast", false, "use the multi-core CPU fast high-poly preview rasterizer instead of the full software GPU pipeline")
	fs.BoolVar(&wireframe, "wireframe", false, "overlay depth-tested 1 px triangle edges on each view")
	fs.StringVar(&wireframeColor, "wireframe-color", "", "hex `#rrggbb` colour for -wireframe edges (default #141820; needs -wireframe)")
	fs.StringVar(&probes, "probes", "auto", "unbaked reflectionProbe and lightProbeGrid `mode`: auto or off")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to isolate")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to hide")
	fs.BoolVar(&studio, "studio", false, "override scene lighting with a calibrated 3-point studio lookdev rig")
	fs.BoolVar(&draft, "draft", false, "for the edit loop: build a *.sculpt.yaml, *.cad.yaml or *.assembly.yaml file coarsely, without baked maps and in seconds, print the findings that need no full mesh and draw 480x480 tiles with the -fast rasterizer (or on -device gpu when given)")
	fs.StringVar(&ref, "ref", "", "a *.reference.yaml `file` whose views lead the sheet, each as a row of the reference, the model through the same camera and the silhouettes over each other, with the overlap and the worst regions printed as kiln compare finds them; without -views the other views follow")
	return func(args []string) error {
		if err := c.Validate(fs); err != nil {
			return err
		}
		if len(args) != 1 {
			return clicore.Usagef("views takes one scene file, got %d arguments", len(args))
		}
		if c.TSet && c.Anim == "" {
			return cliassemble2.NoAnimError(args[0])
		}
		if cols < 1 {
			return clicore.Usagef("-cols must be positive, got %d", cols)
		}
		shading = strings.ToLower(strings.TrimSpace(shading))
		if draft {
			if c.Anim != "" || c.Camera != "" {
				return clicore.Usagef("-draft shows the file's model at rest from the -views, so it takes no -anim or -camera")
			}
			if err := requireDraftFile(args[0]); err != nil {
				return err
			}
			if !clicore.FlagSet(fs, "size") {
				c.Size = clicore.Size{W: draftTile, H: draftTile}
			}
			// The rasterizer draws the same picture on every machine of a GOARCH, in about a second, so a GPU is used only on request or for a shading it lacks.
			if c.Device != rendercore.DeviceGPU && renderlookdev.ValidateFastShading(shading) == nil {
				fast = true
			}
		}
		if ref != "" {
			if clicore.FlagSet(fs, "cols") && cols != referenceCols {
				return clicore.Usagef("-ref lays its rows out %d tiles wide, so -cols must be %d or left out, got %d", referenceCols, referenceCols, cols)
			}
			cols = referenceCols
		}
		if fast {
			if err := renderlookdev.ValidateFastShading(shading); err != nil {
				return clicore.Usagef("-shading with -fast must be lit, anime, clay, matcap, normal, silhouette, unlit or depth, got %q", shading)
			}
		} else if _, err := rendercore.ParseShading(shading); err != nil {
			return clicore.Usagef("-shading must be lit, anime, clay, unlit, depth, normal, id, face-orientation, uv, matcap, ao, weights, texel-density or overdraw, got %q", shading)
		}
		matcap = strings.TrimSpace(matcap)
		if renderlookdev.IsMatcapPreset(matcap) {
			matcap = strings.ToLower(matcap)
		}
		if matcap != "" {
			if shading != rendercore.ShadingMatcap {
				return clicore.Usagef("-matcap needs -shading matcap")
			}
			if err := renderlookdev.ValidateMatcap(matcap); err != nil {
				return clicore.Usagef("-%v", err)
			}
		}
		probes = strings.ToLower(strings.TrimSpace(probes))
		if probes != "auto" && probes != "off" {
			return clicore.Usagef("-probes must be auto or off, got %q", probes)
		}
		wireCol := renderlookdev.DefaultWireframeColor
		if !wireframe && strings.TrimSpace(wireframeColor) != "" {
			return clicore.Usagef("-wireframe-color needs -wireframe")
		}
		if strings.TrimSpace(wireframeColor) != "" {
			var err error
			if wireCol, err = climesh.ParseHexColor(wireframeColor); err != nil {
				return err
			}
		}
		var viewList []string
		for _, raw := range strings.Split(viewsStr, ",") {
			v := strings.ToLower(strings.TrimSpace(raw))
			if !scenecore6.ValidView(v) {
				return clicore.Usagef("-views: unknown view %q (want front, back, right, left, top, bottom, iso, isometric or dimetric)", v)
			}
			viewList = append(viewList, v)
		}
		if len(viewList) == 0 {
			return clicore.Usagef("-views must list at least one viewpoint")
		}

		scenePath := args[0]
		if err := clibakemaps.RequireModelVars(c.Vars, scenePath); err != nil {
			return err
		}
		if out == "" {
			out = filepath.Join("out", clicore.SceneBase(scenePath)+"-views.png")
		}
		var (
			in        *climesh.RenderInputs
			draftNote string
			err       error
		)
		if draft {
			in, draftNote, err = loadDraft(scenePath, c.Vars)
		} else {
			in, err = cliassemble2.LoadRenderInputs(scenePath, c)
		}
		if err != nil {
			return err
		}
		doc := ViewsResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "views", BuildCache: in.BuildCache, Diagnostics: in.Ds},
			Scene:      scenePath,
			Target:     target,
			TileWidth:  c.Size.W,
			TileHeight: c.Size.H,
			Cols:       cols,
			Fast:       fast,
			Draft:      draft,
			DraftNote:  draftNote,
			Reference:  ref,
			Wireframe:  wireframe,
			GOARCH:     runtime.GOARCH,
		}
		if shading != rendercore.ShadingLit {
			doc.Shading = shading
		}
		if diag.HasErrors(in.Ds) {
			return a.Finish(c.Json, &doc, &doc.JSONResult)
		}
		isoIDs, err := climesh.ParseListFlag("-isolate", isolateStr)
		if err != nil {
			return err
		}
		hideIDs, err := climesh.ParseListFlag("-hide", hideStr)
		if err != nil {
			return err
		}
		restoreVis, err := scenecore6.ApplyVisibility(in.Sc.Built, isoIDs, hideIDs)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		defer restoreVis()
		if studio {
			defer scenecore8.ApplyStudioLighting(in.Sc.Built)()
		}
		blank := clicore.BlankRenders{Lit: clicore.LitShading(shading)}
		doc.Diagnostics = append(doc.Diagnostics, clicore.NoLightsDiags(in.Sc, shading, studio)...)
		if in.Clip != nil {
			t, err := c.PoseTime(in.Clip)
			if err != nil {
				return err
			}
			in.Clip.Pose(t)
		}
		bounds, ok, err := scenecore8.TargetBounds(in.Sc.Built, target)
		if err != nil {
			return clicore.Usagef("-target: %v", err)
		}
		if !ok {
			doc.Diagnostics = append(doc.Diagnostics, climesh.EmptyRenderDiag(scenePath, nil, renderlookdev.Stats{}))
			return a.Finish(c.Json, &doc, &doc.JSONResult)
		}
		aspect := float32(c.Size.W) / float32(c.Size.H)
		var depthNear, depthFar float32
		if shading == rendercore.ShadingDepth {
			var fit renderpasses.DepthFit
			for _, v := range viewList {
				cam, err := scenecore7.ViewCamera(bounds, v, aspect)
				if err != nil {
					return err
				}
				fit.Add(in.Sc.Built, cam, aspect)
			}
			if near, far, ok := fit.Range(); ok {
				depthNear, depthFar = near, far
				doc.DepthRange = []float32{near, far}
			}
		}
		var sess *renderanime.Session
		if !fast {
			if probes == "auto" {
				var pOpts scenelighting.ProbeBakeOptions
				if a.ProbeBakeOpts != nil {
					pOpts = *a.ProbeBakeOpts
				}
				doc.Diagnostics = append(doc.Diagnostics, scenelighting.BakeProbes(in.Sc, pOpts)...)
				diag.Sort(doc.Diagnostics)
			}
			opts := c.RenderOptions()
			opts.Shading = shading
			opts.Matcap = matcap
			opts.DepthNear, opts.DepthFar = depthNear, depthFar
			sess, err = renderanime.NewSession(in.Sc.Built, climesh.WithParticles(opts, in.Clip))
			if err != nil {
				return err
			}
			defer sess.Close()
			c.PinDevice(sess.DeviceInfo())
		} else {
			c.PinDevice(c.CpuDevice(clicore.ReasonFast))
		}
		doc.DeviceDoc = clicore.DeviceDocOf(*c.Pinned)
		a.WarnDevice(*c.Pinned)

		tiles := make([]*image.RGBA, 0, len(viewList))
		labels := make([]string, 0, len(viewList))
		if ref != "" {
			rows, rds, err := referenceRows(scenePath, target, ref, c.Vars, in.Sc, shading, fast, c.Size)
			doc.Diagnostics = append(doc.Diagnostics, rds...)
			if err != nil {
				return err
			}
			if rows == nil {
				diag.Sort(doc.Diagnostics)
				return a.Finish(c.Json, &doc, &doc.JSONResult)
			}
			doc.Compare, tiles, labels = rows.Views, append(tiles, rows.Tiles...), append(labels, rows.Labels...)
			if !clicore.FlagSet(fs, "views") {
				viewList = slices.DeleteFunc(viewList, func(v string) bool { return rows.Shown[v] })
			}
		}
		var terrainCache renderlookdev.TerrainTextureCache
		for _, v := range viewList {
			cam, err := scenecore7.ViewCamera(bounds, v, aspect)
			if err != nil {
				return err
			}
			var (
				img  *image.RGBA
				st   renderlookdev.Stats
				ferr error
			)
			if fast {
				img, st, ferr = renderanime.FastPreview(in.Sc.Built, cam, renderlookdev.FastPreviewOptions{
					TerrainCache: &terrainCache,
					W:            c.Size.W,
					H:            c.Size.H,
					Shading:      shading,
					Matcap:       matcap,
					DepthNear:    depthNear,
					DepthFar:     depthFar,
				})
			} else {
				img, st, ferr = sess.Frame(cam)
			}
			if ferr != nil && !errors.Is(ferr, rendercore.ErrEmptyRender) {
				return fmt.Errorf("view %s: %w", v, ferr)
			}
			cp := image.NewRGBA(img.Bounds())
			copy(cp.Pix, img.Pix)
			if ferr == nil {
				blank.Add(0, v, cp)
			}
			if wireframe {
				renderlookdev.DrawWireframe(cp, in.Sc.Built, cam, renderlookdev.WireframeOptions{Color: wireCol})
			}
			tiles = append(tiles, cp)
			labels = append(labels, strings.ToUpper(v))
			tr := viewTileResult{
				View:        v,
				PixelSHA256: renderanime.PixelHash(cp),
				MS:          st.Elapsed.Milliseconds(),
			}
			if dir != "" {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return err
				}
				tilePath := filepath.Join(dir, v+".png")
				if err := mediaexr.WritePNG(tilePath, cp); err != nil {
					return err
				}
				tr.File = tilePath
			}
			doc.Views = append(doc.Views, tr)
		}
		if sess != nil {
			if err := sess.Close(); err != nil {
				return err
			}
			var ms int64
			for _, v := range doc.Views {
				ms += v.MS
			}
			if ms >= slowViewsMS && c.Pinned.Device == rendercore.DeviceCPU && renderlookdev.ValidateFastShading(shading) == nil {
				fmt.Fprintf(a.Stderr, "kiln views: the views took %d s to draw on the cpu; -fast draws them with a preview rasterizer in about a second\n", ms/1000)
			}
		}

		doc.Diagnostics = append(doc.Diagnostics, blank.Diags(scenePath)...)
		diag.Sort(doc.Diagnostics)
		sheet := mediacore.LabeledSheet(tiles, labels, cols)
		if err := climesh.WritePNGFile(out, sheet); err != nil {
			return err
		}
		doc.File = out
		doc.PixelSHA256 = renderanime.PixelHash(sheet)
		if !c.Json {
			fmt.Fprintln(a.Stdout, out)
			if len(doc.Compare) > 0 {
				fmt.Fprintln(a.Stdout, "silhouettes: grey both, red the model sticks out, blue it falls short; the numbers are the regions, the largest first")
			}
			for _, v := range doc.Compare {
				fmt.Fprintln(a.Stdout, clibakemaps.CompareLine(v))
				for _, r := range v.Regions[:min(len(v.Regions), referenceWorst)] {
					fmt.Fprintln(a.Stdout, regionLine(r))
				}
			}
			if draftNote != "" {
				fmt.Fprintln(a.Stdout, draftNote)
			}
		}
		return a.Finish(c.Json, &doc, &doc.JSONResult)
	}
}
