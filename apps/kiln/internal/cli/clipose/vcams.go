package clipose

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/levelscene"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/navarea"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/spawnwaves"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/vcams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

var VcamsCommand = &cliassemble2.Command{
	Name:    "vcams",
	OutExts: []string{".scene.yaml"},
	Args:    "<level" + clicore.ModelArgExts + "|scene.yaml|.tmx|.tmj|.ldtk>",
	Summary: "Place NSGo Game virtual cameras over a level as Cinemachine's per-room virtual cameras, confiners and trigger zones and Unreal's camera volumes do: split it into zones (zone objects, walkable regions or a grid), give each a vcam whose view fits the zone's walkable bounds, a confiner box keeping it there and a vcam_trigger volume activating it with a blend, warn of zones the camera cannot fit, tied triggers and zones no trigger reaches, and walk a target through NSGo Game's vcam system",
	Define:  defineVcams,
}

// VcamsResult is vcams' -json document: the scene written, whether it holds a placeholder for the target, the zones and the walk.
type VcamsResult struct {
	clicore.JSONResult
	Input       string        `json:"input"`
	Output      string        `json:"output,omitempty"`
	Preview     string        `json:"preview,omitempty"`
	Placeholder bool          `json:"placeholder,omitempty"`
	Vcams       *vcams.Result `json:"vcams,omitempty"`
	Walk        *vcams.Sim    `json:"walk,omitempty"`
}

func defineVcams(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	d := vcams.DefaultOptions()
	o := d
	var (
		outPath, previewPath, zoneGroups, cellStr, offsetStr, viewStr, level, solid, walkable, assetRoot string
		writeScene, jsonOut                                                                              bool
		areaMap                                                                                          clispatial.AreaMap
	)
	fs.StringVar(&outPath, "o", "", "the scene `file` to write: the input scene with the cameras added, or for a model or map a new scene of it with them (default <input>.vcams.scene.yaml); it may be the input scene, which is then rewritten")
	fs.BoolVar(&writeScene, "write-scene", false, "add the cameras to the input scene itself, replacing the ones an earlier run added")
	fs.StringVar(&previewPath, "preview", "", "write a top-down PNG `file` of the floor with each zone, its trigger dashed, its confiner and the walk's target and camera paths")
	fs.StringVar(&o.Split, "split", d.Split, "how the level becomes `zones`: auto (zone objects, else walkable regions when there are several, else a grid), zones, regions or grid")
	fs.StringVar(&zoneGroups, "zone-groups", strings.Join(d.ZoneGroups, ","), "comma-separated `groups` marking zone objects in a scene, or names, types or layers of Tiled and LDtk objects; a scene zone's scale is its box")
	fs.StringVar(&cellStr, "cell", "", "grid cell `size`, or width,depth (width,height in 2D), in metres or pixels (default twice the widest camera view)")
	fs.StringVar(&o.Target, "target", d.Target, "object `id` the cameras follow; when the scene has none, an empty one is added for the game's player")
	fs.StringVar(&o.Tag, "tag", d.Tag, "body tag, group or object `id` the triggers react to (empty for any body)")
	fs.IntVar(&o.Priority, "priority", d.Priority, "trigger `priority` of the largest zone; each smaller zone gets one more, so a room inside a hall wins")
	fs.Float64Var(&o.Blend, "blend", d.Blend, "`seconds` each vcam blends in over (0 cuts)")
	fs.StringVar(&o.BlendCurve, "blend-curve", d.BlendCurve, "blend `style`: "+strings.Join(vcams.BlendCurves, ", "))
	fs.Float64Var(&o.Damping, "damping", d.Damping, "follow smoothing `rate` per second (0 snaps)")
	fs.StringVar(&offsetStr, "offset", "", "target offset `x,y,z` the camera aims at (default 0,1,0 in 3D, 0,0,0 in 2D)")
	fs.Float64Var(&o.FOV, "fov", d.FOV, "3D vertical field of view in `degrees`")
	fs.Float64Var(&o.Pitch, "pitch", d.Pitch, "3D `degrees` the camera looks down at the target from; more than half -fov")
	fs.Float64Var(&o.Yaw, "yaw", d.Yaw, "3D `degrees` about +Y of the side the camera stands on (0 toward +Z)")
	fs.Float64Var(&o.Distance, "distance", d.Distance, "3D follow distance in `metres` of a zone whose view fits")
	fs.Float64Var(&o.MinDistance, "min-distance", d.MinDistance, "3D closest follow distance in `metres` a small zone may get to fit its view")
	fs.Float64Var(&o.TriggerHeight, "trigger-height", d.TriggerHeight, "3D height in `metres` a trigger reaches above the zone's highest floor")
	fs.Float64Var(&o.Sample, "sample", d.Sample, "3D spacing in `metres` of the floor samples")
	fs.StringVar(&viewStr, "view", "", "2D viewport `WxH` in pixels (default 320x180)")
	fs.Float64Var(&o.Zoom, "zoom", d.Zoom, "2D `zoom` of a zone whose view fits")
	fs.Float64Var(&o.MaxZoom, "max-zoom", d.MaxZoom, "2D most `zoom` a small zone may get to fit its view")
	fs.Float64Var(&o.DeadZone, "dead-zone", d.DeadZone, "2D drag margin each side as a `fraction` of the view, 0 to 0.5")
	fs.StringVar(&level, "level", "", "the LDtk project's level `name` to read (default the first)")
	fs.StringVar(&solid, "solid", "", "2D comma-separated `names` of tiles that are not floor, as kiln spawnwaves -solid takes them")
	fs.StringVar(&walkable, "walkable", "", "2D comma-separated `names` of the only floor tiles, as kiln spawnwaves -walkable takes them (default every tile that is not solid)")
	areaMap.Define(fs)
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(args) != 1 {
			return clicore.Usagef("vcams takes one level, a scene, model, Tiled map or LDtk project, got %d arguments", len(args))
		}
		inPath := args[0]
		ext := strings.ToLower(filepath.Ext(inPath))
		isMap := ext == ".tmx" || ext == ".tmj" || ext == ".ldtk" || ext == ".json"
		isModel := !isMap && clispatial.IsModelFile(inPath)
		isScene := !isMap && !isModel
		o.ZoneGroups = splitNames(zoneGroups)
		if cellStr != "" {
			c, err := parsePair(cellStr, ",", true)
			if err != nil {
				return clicore.Usagef("-cell: %v", err)
			}
			o.Cell = c
		}
		if offsetStr != "" {
			p, err := clispatial.ParseVec3CSV(offsetStr)
			if err != nil {
				return clicore.Usagef("-offset: %v", err)
			}
			o.Offset = &p
		}
		if viewStr != "" {
			v, err := parsePair(strings.ToLower(viewStr), "x", false)
			if err != nil {
				return clicore.Usagef("-view: %v", err)
			}
			o.ViewWidth, o.ViewHeight = v[0], v[1]
		}
		if err := o.Validate(); err != nil {
			return clicore.Usagef("%v", err)
		}
		switch {
		case writeScene && !isScene:
			return clicore.Usagef("-write-scene needs a scene")
		case writeScene && outPath != "":
			return clicore.Usagef("-write-scene rewrites the input scene; drop -o")
		case level != "" && ext != ".ldtk":
			return clicore.Usagef("-level picks a level of an LDtk project, not of %q", inPath)
		case !isMap && (set["view"] || set["zoom"] || set["max-zoom"] || set["dead-zone"] || set["solid"] || set["walkable"]):
			return clicore.Usagef("-view, -zoom, -max-zoom, -dead-zone, -solid and -walkable are for a 2D map")
		case isMap && (set["fov"] || set["pitch"] || set["yaw"] || set["distance"] || set["min-distance"] || set["trigger-height"] || set["sample"] || set["area-map"] || assetRoot != ""):
			return clicore.Usagef("-fov, -pitch, -yaw, -distance, -min-distance, -trigger-height, -sample, -area-map and -asset-root are for a 3D level")
		case previewPath != "" && !strings.EqualFold(filepath.Ext(previewPath), ".png"):
			return clicore.Usagef("-preview must end in .png, got %q", previewPath)
		}
		rules, err := areaMap.Rules()
		if err != nil {
			return err
		}
		if writeScene {
			outPath = inPath
		}
		if outPath == "" {
			stem := strings.TrimSuffix(inPath, filepath.Ext(inPath))
			stem = strings.TrimSuffix(stem, ".scene")
			outPath = stem + ".vcams.scene.yaml"
		}
		if !strings.HasSuffix(strings.ToLower(outPath), ".yaml") && !strings.HasSuffix(strings.ToLower(outPath), ".yml") {
			return clicore.Usagef("-o must be a .scene.yaml file, got %q", outPath)
		}
		rep := VcamsResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "vcams", Diagnostics: []diag.Diagnostic{}}, Input: inPath}
		name := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath)), ".scene")

		var (
			doc      *sceneformat.SceneDoc
			floor    *vcams.Floor
			areas    []vcams.Area
			existing []vcams.Volume
		)
		switch {
		case isMap:
			sel := spawnwaves.Selectors{}
			if set["solid"] {
				sel.Solid = splitNames(solid)
			}
			if set["walkable"] {
				sel.Walkable = splitNames(walkable)
			}
			m, err := vcams.LoadMap(inPath, level, sel, o.ZoneGroups)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			if floor, err = vcams.FloorFromMap(m.Map); err != nil {
				return clicore.Usagef("%v", err)
			}
			areas = m.Areas
			ref, err := climesh.SceneRef(outPath, inPath)
			if err != nil {
				return err
			}
			doc = vcams.NewScene2D(name, ref, level, o.ViewWidth, o.ViewHeight, m.Pixel)
		default:
			var (
				sc  *sceneclothedit1.Scene
				ds  []diag.Diagnostic
				err error
			)
			if isModel {
				sc, ds, _, err = clispatial.LoadModelFile(inPath, clicore.ModelVars{})
			} else {
				raw, rerr := os.ReadFile(inPath)
				if rerr != nil {
					return rerr
				}
				if doc, err = sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: inPath}); err != nil {
					return fmt.Errorf("parse scene %s: %w", inPath, err)
				}
				if !doc.Has3D() {
					return clicore.Usagef("%s is a 2D scene; give its Tiled map or LDtk project instead", inPath)
				}
				sc, ds, err = climesh.LoadProjectScene(inPath, "", assetRoot)
			}
			if err != nil {
				return err
			}
			if ds != nil {
				rep.Diagnostics = ds
			}
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
			}
			in, err := sceneobject.NavMeshInputOf(sc)
			if err != nil {
				return err
			}
			kinds, liquids := navarea.Ground(in, rules)
			rep.Diagnostics = append(rep.Diagnostics, clispatial.LiquidDiagnostics(inPath, liquids)...)
			nm, err := vcams.NavMesh(in.Tris, kinds)
			if err != nil {
				return err
			}
			if floor, err = vcams.FloorFromNavMesh(nm, o.Sample); err != nil {
				return clicore.Usagef("%v%s", err, navarea.Outside(liquids))
			}
			if isModel {
				box, _ := scenemesh.RestWorldBounds(sc.Built)
				if e := strings.ToLower(filepath.Ext(inPath)); e == ".glb" || e == ".gltf" {
					ref, err := climesh.SceneRef(outPath, inPath)
					if err != nil {
						return err
					}
					doc = levelscene.New(name, ref, box)
				} else {
					// NSGo Game loads glTF, so a level in another format is left for the game to place.
					doc = levelscene.New(name, "", box)
					l := &doc.Layers[0]
					l.Objects = slices.DeleteFunc(l.Objects, func(o sceneformat.ObjectDoc) bool { return o.ID == levelscene.Level })
				}
			} else {
				if assetRoot == "" {
					if err := climesh.MoveSceneRefs(doc, inPath, outPath); err != nil {
						return err
					}
				}
				vcams.Prune(doc)
				areas = vcams.AreasFromScene(doc, o.ZoneGroups)
				if existing, err = vcams.ExistingTriggers(doc, vcams.Dim3D); err != nil {
					return clicore.Usagef("%s: %v", inPath, err)
				}
			}
		}

		res, ds, err := vcams.Plan(floor, areas, existing, o)
		if err != nil {
			return clicore.Usagef("%v", strings.TrimPrefix(err.Error(), "vcams: "))
		}
		for i := range ds {
			ds[i].File = inPath
		}
		rep.Diagnostics = append(rep.Diagnostics, ds...)
		rep.Vcams = res
		if rep.Placeholder, err = vcams.Apply(doc, res); err != nil {
			return clicore.Usagef("%v", strings.TrimPrefix(err.Error(), "vcams: "))
		}
		encoded, err := sceneformat.Encode(doc)
		if err != nil {
			return fmt.Errorf("encode scene: %w", err)
		}
		// The written scene must parse in NSGo Game and build every vcam and trigger; the walk then steps them.
		parsed, err := sceneformat.ParseWith(encoded, sceneformat.ParseOptions{File: outPath})
		if err != nil {
			return fmt.Errorf("vcams: the written scene does not parse: %w", err)
		}
		if _, err := sceneformat.BuildVCamDirector(sceneformat.VCamBuildOptions{Doc: parsed, ViewWidth: float32(o.ViewWidth), ViewHeight: float32(o.ViewHeight)}); err != nil {
			return fmt.Errorf("vcams: NSGo Game cannot build the written cameras: %w", err)
		}
		if rep.Walk, err = vcams.Simulate(parsed, res, vcams.SimOptions{}); err != nil {
			return err
		}
		if dir := filepath.Dir(outPath); dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
		}
		if err := mediaexr.WriteFile(outPath, encoded); err != nil {
			return err
		}
		rep.Output = outPath
		if previewPath != "" {
			if dir := filepath.Dir(previewPath); dir != "." {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return err
				}
			}
			if err := mediaexr.WritePNG(previewPath, vcams.Preview(floor, res, rep.Walk, 0)); err != nil {
				return err
			}
			rep.Preview = previewPath
		}
		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) { vcamsText(w, &rep) })
	}
}

func vcamsText(w io.Writer, rep *VcamsResult) {
	r := rep.Vcams
	fmt.Fprintf(w, "vcams: %s: %s level, %d zones by %s, %d floor samples in %d regions\n", rep.Input, r.Dimension, len(r.Zones), r.Split, r.Floor.Cells, r.Floor.Regions)
	for _, z := range r.Zones {
		s := [2]float64{z.Walk.Max[0] - z.Walk.Min[0], z.Walk.Max[1] - z.Walk.Min[1]}
		cam := fmt.Sprintf("distance %g", z.Camera.Distance)
		if r.Dimension == vcams.Dim2D {
			cam = fmt.Sprintf("zoom %g", z.Camera.Zoom)
		}
		fit := ""
		if !z.Fits {
			fit = ", view does not fit"
		}
		fmt.Fprintf(w, "  %s (%s): walkable %.4g x %.4g, view %.4g x %.4g at %s, priority %d%s\n", z.Name, z.Source, s[0], s[1], z.Camera.View[0], z.Camera.View[1], cam, z.Priority, fit)
	}
	if s := rep.Walk; s != nil {
		fmt.Fprintf(w, "walk of %gs through %d zones: %d switches, %d settled steps outside the confiner\n", s.Seconds, len(s.Visits), len(s.Switches), s.Outside)
	}
	if rep.Placeholder {
		fmt.Fprintf(w, "added an empty %q for the game's player\n", r.Target)
	}
	for _, p := range []string{rep.Output, rep.Preview} {
		if p != "" {
			fmt.Fprintf(w, "wrote %s\n", p)
		}
	}
}

// relativeRef is the slash-separated path to target from the directory of out.
func relativeRef(out, target string) string {
	od, err1 := filepath.Abs(filepath.Dir(out))
	at, err2 := filepath.Abs(target)
	if err1 == nil && err2 == nil {
		if rel, err := filepath.Rel(od, at); err == nil {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(filepath.Base(target))
}

// parsePair reads a b separated by sep, or a single value for both when one is allowed.
func parsePair(s, sep string, single bool) ([2]float64, error) {
	as, bs, ok := strings.Cut(strings.TrimSpace(s), sep)
	if !ok && single {
		bs = as
	} else if !ok {
		return [2]float64{}, fmt.Errorf("want a%s b, got %q", sep, s)
	}
	a, errA := strconv.ParseFloat(strings.TrimSpace(as), 64)
	b, errB := strconv.ParseFloat(strings.TrimSpace(bs), 64)
	if errA != nil || errB != nil || !(a > 0 && b > 0) {
		return [2]float64{}, fmt.Errorf("want two positive numbers, got %q", s)
	}
	return [2]float64{a, b}, nil
}

// splitNames reads a comma-separated list.
func splitNames(s string) []string {
	out := []string{}
	for part := range strings.SplitSeq(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}
