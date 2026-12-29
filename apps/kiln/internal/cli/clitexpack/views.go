package clitexpack

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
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
	Wireframe  bool   `json:"wireframe,omitempty"`
	clicore.DeviceDoc
	GOARCH      string `json:"goarch"`
	PixelSHA256 string `json:"pixelSha256,omitempty"`
	// DepthRange is the [near, far] view depths the tiles of -shading depth share, fitted to the views.
	DepthRange []float32        `json:"depthRange,omitempty"`
	Views      []viewTileResult `json:"views,omitempty"`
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
		in, err := cliassemble2.LoadRenderInputs(scenePath, c)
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
		}
		return a.Finish(c.Json, &doc, &doc.JSONResult)
	}
}
