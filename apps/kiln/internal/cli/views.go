package cli

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenelighting"
)

// viewsCommand renders a Blender-style multi-angle orthographic + isometric turnaround sheet of a scene or target object.
var viewsCommand = &command{
	name:    "views",
	args:    "<scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | file.glb | file.gltf | file.obj | file.stl>",
	summary: "Render a labelled multi-angle turnaround sheet (front, right, back, left, top, iso)",
	define:  defineViews,
}

type viewTileResult struct {
	View        string `json:"view"`
	File        string `json:"file,omitempty"`
	PixelSHA256 string `json:"pixelSha256"`
	MS          int64  `json:"ms"`
}

type viewsResult struct {
	result
	Scene      string `json:"scene"`
	Target     string `json:"target,omitempty"`
	File       string `json:"file,omitempty"`
	TileWidth  int    `json:"tileWidth"`
	TileHeight int    `json:"tileHeight"`
	Cols       int    `json:"cols"`
	Shading    string `json:"shading,omitempty"`
	Fast       bool   `json:"fast,omitempty"`
	Wireframe  bool   `json:"wireframe,omitempty"`
	deviceDoc
	GOARCH      string           `json:"goarch"`
	PixelSHA256 string           `json:"pixelSha256,omitempty"`
	Views       []viewTileResult `json:"views,omitempty"`
}

func defineViews(a *app, fs *flag.FlagSet) func(args []string) error {
	c := addCommon(fs, true, true)
	c.size = size{W: 320, H: 240}
	sizeFlag := fs.Lookup("size")
	sizeFlag.Usage = "size `WxH` of each view tile; the sheet is -cols tiles wide and as many rows as the views need, with 2 px between tiles, and its labels grow with the tiles"
	sizeFlag.DefValue = c.size.String()
	fs.Var(&c.vars.params, "param", paramUsage)
	fs.BoolVar(&c.vars.noCache, "no-cache", false, noCacheUsage)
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
	fs.StringVar(&dir, "dir", "", "optional `directory` to also save each individual <view>.png tile")
	fs.StringVar(&viewsStr, "views", strings.Join(scenecore5.DefaultViews, ","), "comma-separated viewpoints to render (front, back, right, left, top, bottom, iso)")
	fs.StringVar(&target, "target", "", "optional object `id` (and descendants) to frame instead of the whole scene")
	fs.IntVar(&cols, "cols", 3, "number of grid columns `N` in the sheet")
	fs.StringVar(&shading, "shading", rendercore.ShadingLit, "shading `mode`: lit, anime, clay, unlit, depth, normal, id, face-orientation, uv, matcap, ao or weights")
	fs.StringVar(&matcap, "matcap", "", "MatCap `preset` (clay, pearl, chrome, normal) or PNG/JPEG sphere-map image file for -shading matcap")
	fs.BoolVar(&fast, "fast", false, "use the multi-core CPU fast high-poly preview rasterizer instead of the full software GPU pipeline")
	fs.BoolVar(&wireframe, "wireframe", false, "overlay depth-tested 1 px triangle edges on each view")
	fs.StringVar(&wireframeColor, "wireframe-color", "", "hex `#rrggbb` colour for -wireframe edges (default #141820; needs -wireframe)")
	fs.StringVar(&probes, "probes", "auto", "unbaked reflectionProbe and lightProbeGrid `mode`: auto or off")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to isolate")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to hide")
	fs.BoolVar(&studio, "studio", false, "override scene lighting with a calibrated 3-point studio lookdev rig")
	return func(args []string) error {
		if err := c.validate(fs); err != nil {
			return err
		}
		if len(args) != 1 {
			return usagef("views takes one scene file, got %d arguments", len(args))
		}
		if c.tSet && c.anim == "" {
			return usagef("-t needs -anim: without an animation nothing moves")
		}
		if cols < 1 {
			return usagef("-cols must be positive, got %d", cols)
		}
		shading = strings.ToLower(strings.TrimSpace(shading))
		if fast {
			if err := renderlookdev.ValidateFastShading(shading); err != nil {
				return usagef("-shading with -fast must be lit, anime, clay, matcap, normal, silhouette, unlit or depth, got %q", shading)
			}
		} else if _, err := rendercore.ParseShading(shading); err != nil {
			return usagef("-shading must be lit, anime, clay, unlit, depth, normal, id, face-orientation, uv, matcap, ao or weights, got %q", shading)
		}
		matcap = strings.TrimSpace(matcap)
		if renderlookdev.IsMatcapPreset(matcap) {
			matcap = strings.ToLower(matcap)
		}
		if matcap != "" {
			if shading != rendercore.ShadingMatcap {
				return usagef("-matcap needs -shading matcap")
			}
			if err := renderlookdev.ValidateMatcap(matcap); err != nil {
				return usagef("-%v", err)
			}
		}
		probes = strings.ToLower(strings.TrimSpace(probes))
		if probes != "auto" && probes != "off" {
			return usagef("-probes must be auto or off, got %q", probes)
		}
		wireCol := renderlookdev.DefaultWireframeColor
		if !wireframe && strings.TrimSpace(wireframeColor) != "" {
			return usagef("-wireframe-color needs -wireframe")
		}
		if strings.TrimSpace(wireframeColor) != "" {
			var err error
			if wireCol, err = parseHexColor(wireframeColor); err != nil {
				return err
			}
		}
		var viewList []string
		for _, raw := range strings.Split(viewsStr, ",") {
			v := strings.ToLower(strings.TrimSpace(raw))
			if !scenecore6.ValidView(v) {
				return usagef("-views: unknown view %q (want front, back, right, left, top, bottom or iso)", v)
			}
			viewList = append(viewList, v)
		}
		if len(viewList) == 0 {
			return usagef("-views must list at least one viewpoint")
		}

		scenePath := args[0]
		if err := requireModelVars(c.vars, scenePath); err != nil {
			return err
		}
		if out == "" {
			out = filepath.Join("out", sceneBase(scenePath)+"-views.png")
		}
		in, err := loadRenderInputs(scenePath, c)
		if err != nil {
			return err
		}
		doc := viewsResult{
			result:     result{Version: jsonVersion, Command: "views", BuildCache: in.buildCache, Diagnostics: in.ds},
			Scene:      scenePath,
			Target:     target,
			TileWidth:  c.size.W,
			TileHeight: c.size.H,
			Cols:       cols,
			Fast:       fast,
			Wireframe:  wireframe,
			GOARCH:     runtime.GOARCH,
		}
		if shading != rendercore.ShadingLit {
			doc.Shading = shading
		}
		if diag.HasErrors(in.ds) {
			return a.finish(c.json, &doc, &doc.result)
		}
		isoIDs, err := parseListFlag("-isolate", isolateStr)
		if err != nil {
			return err
		}
		hideIDs, err := parseListFlag("-hide", hideStr)
		if err != nil {
			return err
		}
		restoreVis, err := scenecore6.ApplyVisibility(in.sc.Built, isoIDs, hideIDs)
		if err != nil {
			return usagef("%v", err)
		}
		defer restoreVis()
		if studio {
			defer scenecore8.ApplyStudioLighting(in.sc.Built)()
		}
		blank := blankRenders{lit: litShading(shading)}
		doc.Diagnostics = append(doc.Diagnostics, noLightsDiags(in.sc, shading, studio)...)
		if in.clip != nil {
			t, err := c.poseTime(in.clip)
			if err != nil {
				return err
			}
			in.clip.Pose(t)
		}
		bounds, ok, err := scenecore8.TargetBounds(in.sc.Built, target)
		if err != nil {
			return usagef("-target: %v", err)
		}
		if !ok {
			doc.Diagnostics = append(doc.Diagnostics, emptyRenderDiag(scenePath, nil, renderlookdev.Stats{}))
			return a.finish(c.json, &doc, &doc.result)
		}
		var sess *renderanime.Session
		if !fast {
			if probes == "auto" {
				var pOpts scenelighting.ProbeBakeOptions
				if a.probeBakeOpts != nil {
					pOpts = *a.probeBakeOpts
				}
				doc.Diagnostics = append(doc.Diagnostics, scenelighting.BakeProbes(in.sc, pOpts)...)
				diag.Sort(doc.Diagnostics)
			}
			opts := c.renderOptions()
			opts.Shading = shading
			opts.Matcap = matcap
			sess, err = renderanime.NewSession(in.sc.Built, withParticles(opts, in.clip))
			if err != nil {
				return err
			}
			defer sess.Close()
			c.pinDevice(sess.DeviceInfo())
		} else {
			c.pinDevice(c.cpuDevice(reasonFast))
		}
		doc.deviceDoc = deviceDocOf(*c.pinned)
		a.warnDevice(*c.pinned)

		aspect := float32(c.size.W) / float32(c.size.H)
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
				img, st, ferr = renderanime.FastPreview(in.sc.Built, cam, renderlookdev.FastPreviewOptions{
					TerrainCache: &terrainCache,
					W:            c.size.W,
					H:            c.size.H,
					Shading:      shading,
					Matcap:       matcap,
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
				blank.add(0, v, cp)
			}
			if wireframe {
				renderlookdev.DrawWireframe(cp, in.sc.Built, cam, renderlookdev.WireframeOptions{Color: wireCol})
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

		doc.Diagnostics = append(doc.Diagnostics, blank.diags(scenePath)...)
		diag.Sort(doc.Diagnostics)
		sheet := mediacore.LabeledSheet(tiles, labels, cols)
		if err := writePNGFile(out, sheet); err != nil {
			return err
		}
		doc.File = out
		doc.PixelSHA256 = renderanime.PixelHash(sheet)
		if !c.json {
			fmt.Fprintln(a.stdout, out)
		}
		return a.finish(c.json, &doc, &doc.result)
	}
}
