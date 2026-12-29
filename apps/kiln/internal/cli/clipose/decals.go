package clipose

import (
	"flag"
	"fmt"
	"io"
	"math"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/decalset"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

var DecalsCommand = &cliassemble2.Command{
	Name:    "decals",
	OutExts: []string{".scene.yaml"},
	Args:    "<level.scene.yaml|.glb|.gltf|.obj|.stl>",
	Summary: "Dress a level with projected decals by rules, as Unreal DecalActors, Unity URP DecalProjectors and Godot Decal nodes are placed: grime at wall bases, densest in concave corners, cracks on walls, puddles at low points of near-flat floors, leaks under overhangs and pipes, and scorch, blood or bullet holes at -impact points, keeping clear of keep-out boxes; textures come from kiln gen tex decalgen and procedural masks, one PNG per decal, and the decals are written as NSGo Game decal objects, Godot Decal nodes, or Unity and Unreal sidecars with editor scripts",
	Define:  defineDecals,
}

// DecalsResult is decals' -json document: the files written and the plan with its count per rule.
type DecalsResult struct {
	clicore.JSONResult
	Input    string           `json:"input"`
	Output   string           `json:"output,omitempty"`
	Textures []string         `json:"textures,omitempty"`
	Files    []string         `json:"files,omitempty"`
	Built    int              `json:"built,omitempty"`
	Decals   *decalset.Result `json:"decals,omitempty"`
}

func defineDecals(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	d := decalset.DefaultOptions()
	o := d
	var (
		outPath, engines, rules, density, sizes, impacts, keepOut, keepGroups, assetRoot string
		textureSize                                                                      int
		seed                                                                             uint64
		jsonOut                                                                          bool
	)
	fs.StringVar(&outPath, "o", "", "the NSGo Game scene `file` to write: the input scene with the decals added, or for a model a new scene of it with them (default <input>.decals.scene.yaml), which may be the input scene; the textures go in <input>_decals/ beside it and the other engines' files take its name")
	fs.StringVar(&engines, "engine", "nsgo", "comma-separated `engines` to write: nsgo (the scene), godot (a .tscn of Decal nodes), unity (a DecalProjector sidecar and editor script), unreal (a DecalActor sidecar and Python script), or all")
	fs.StringVar(&rules, "rules", strings.Join(d.Rules, ","), "comma-separated sampling `rules`: "+strings.Join(decalset.Rules, ", "))
	fs.StringVar(&density, "density", "1", "a `multiplier` of every rule's decals per square metre of the surface it accepts, or rule=n,... decals per square metre for each rule named")
	fs.StringVar(&sizes, "size", "", "rule=min:max,... decal width `ranges` in metres (defaults grime 0.8:1.6, cracks 0.4:0.9, puddles 0.7:1.5, leaks 0.3:0.6, impacts 0.6:1)")
	fs.IntVar(&o.Max, "max", d.Max, "most decals, `n`, each rule places")
	fs.Uint64Var(&seed, "seed", d.Seed, "random `seed`; the same level, flags and seed give the same decals")
	fs.StringVar(&impacts, "impact", "", "impact `points` x,y,z[,x,y,z...] that each get a mark on the surface nearest them")
	fs.StringVar(&o.ImpactType, "impact-type", d.ImpactType, "the `mark` impacts leave: "+strings.Join(decalset.ImpactTypes, ", "))
	fs.Float64Var(&o.ImpactReach, "impact-reach", d.ImpactReach, "how far in `metres` an impact point may be from its surface")
	fs.StringVar(&keepOut, "keep-out", "", "`boxes` minx,miny,minz,maxx,maxy,maxz that no sampled decal reaches into, several separated by ;")
	fs.StringVar(&keepGroups, "keep-out-groups", "decal_keepout", "comma-separated scene object `groups` whose boxes (an object's scale about its origin) are keep-outs too")
	fs.Float64Var(&o.BaseHeight, "base-height", d.BaseHeight, "how high in `metres` above the floor a wall's base, where grime goes, reaches")
	fs.Float64Var(&o.MaxSlope, "max-slope", d.MaxSlope, "steepest floor in `degrees` a puddle lies on")
	fs.Float64Var(&o.Overhang, "overhang", d.Overhang, "how high in `metres` above a floor an overhang may be for a leak under it")
	fs.IntVar(&o.Layers, "layers", 0, "render layer `mask` of the surfaces the decals project onto (0 for every layer)")
	fs.IntVar(&textureSize, "tex-size", 256, "decal texture size in `pixels`")
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("decals takes one level, a scene or model, got %d arguments", len(args))
		}
		inPath := args[0]
		isModel := clispatial.IsModelFile(inPath)
		o.Seed = seed
		o.Rules = splitNames(rules)
		var err error
		if o.Density, o.Densities, err = parseDensity(density); err != nil {
			return clicore.Usagef("-density: %v", err)
		}
		if o.Sizes, err = parseSizes(sizes); err != nil {
			return clicore.Usagef("-size: %v", err)
		}
		if o.Impacts, err = parsePoints(impacts); err != nil {
			return clicore.Usagef("-impact: %v", err)
		}
		if o.KeepOut, err = parseBoxes(keepOut); err != nil {
			return clicore.Usagef("-keep-out: %v", err)
		}
		if err := o.Validate(); err != nil {
			return clicore.Usagef("%v", err)
		}
		targets := splitNames(engines)
		if slices.Equal(targets, []string{"all"}) {
			targets = slices.Clone(decalset.Engines)
		}
		if len(targets) == 0 {
			return clicore.Usagef("-engine names no engine")
		}
		for _, e := range targets {
			if !slices.Contains(decalset.Engines, e) {
				return clicore.Usagef("-engine: unknown engine %q (want %s or all)", e, strings.Join(decalset.Engines, ", "))
			}
		}
		stemIn := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath)), ".scene")
		if outPath == "" {
			outPath = filepath.Join(filepath.Dir(inPath), stemIn+".decals.scene.yaml")
		}
		low := strings.ToLower(outPath)
		if !strings.HasSuffix(low, ".scene.yaml") && !strings.HasSuffix(low, ".scene.yml") {
			return clicore.Usagef("-o must be a .scene.yaml file, got %q", outPath)
		}
		outDir := filepath.Dir(outPath)
		stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(outPath), filepath.Ext(outPath)), ".scene")
		root := outDir
		if assetRoot != "" {
			root = assetRoot
		}
		texDir := filepath.Join(outDir, stemIn+"_decals")
		texRef, err := projectRef(root, texDir)
		if err != nil {
			return clicore.Usagef("%v", err)
		}

		rep := DecalsResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "decals", Diagnostics: []diag.Diagnostic{}}, Input: inPath}
		var (
			doc *sceneformat.SceneDoc
			sc  *sceneclothedit1.Scene
			ds  []diag.Diagnostic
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
				return clicore.Usagef("%s is a 2D scene; decals project onto 3D levels", inPath)
			}
			sc, ds, err = climesh.LoadProjectScene(inPath, "", assetRoot)
		}
		if err != nil {
			return err
		}
		rep.Diagnostics = append(rep.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}
		in, err := sceneobject.NavMeshInputOf(sc)
		if err != nil {
			return err
		}
		lvl := decalset.Level{Tris: in.Tris, Objects: in.TriObject}
		if !isModel {
			o.KeepOut = append(o.KeepOut, groupBoxes(sc, splitNames(keepGroups))...)
			if assetRoot == "" {
				if err := climesh.MoveSceneRefs(doc, inPath, outPath); err != nil {
					return err
				}
			}
			// The decals an earlier run added project no geometry, so the level stays the same; Prune drops them from the scene written.
			decalset.Prune(doc)
		}
		res, pds, err := decalset.Plan(lvl, o)
		if err != nil {
			return clicore.Usagef("%v", strings.TrimPrefix(err.Error(), "decals: "))
		}
		for i := range pds {
			pds[i].File = inPath
		}
		rep.Diagnostics = append(rep.Diagnostics, pds...)
		rep.Decals = res

		texs, err := decalset.MakeTextures(res.Textures(), textureSize, o.Seed)
		if err != nil {
			return clicore.Usagef("-tex-size: %v", err)
		}
		if len(texs) > 0 {
			if err := os.MkdirAll(texDir, 0o755); err != nil {
				return err
			}
		}
		for _, t := range texs {
			p := filepath.Join(texDir, t.Name+".png")
			if err := mediaexr.WritePNG(p, t.Albedo); err != nil {
				return err
			}
			rep.Textures = append(rep.Textures, p)
			if t.Normal != nil {
				p = filepath.Join(texDir, t.Name+"_normal.png")
				if err := mediaexr.WritePNG(p, t.Normal); err != nil {
					return err
				}
				rep.Textures = append(rep.Textures, p)
			}
		}

		if outDir != "." {
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}
		}
		if slices.Contains(targets, "nsgo") {
			if isModel {
				ref, err := projectRef(root, inPath)
				if err != nil {
					return clicore.Usagef("%v", err)
				}
				doc = decalset.NewScene(stemIn, ref)
			}
			if err := decalset.ApplyNSGo(doc, res, texRef); err != nil {
				return clicore.Usagef("%v", strings.TrimPrefix(err.Error(), "decals: "))
			}
			encoded, err := sceneformat.Encode(doc)
			if err != nil {
				return fmt.Errorf("encode scene: %w", err)
			}
			if err := mediaexr.WriteFile(outPath, encoded); err != nil {
				return err
			}
			rep.Output = outPath
			// The written scene must parse and build in NSGo Game with every decal resolved.
			built, bds, err := climesh.LoadProjectScene(outPath, "", assetRoot)
			if err != nil || diag.HasErrors(bds) || built == nil || built.Built == nil {
				rep.Diagnostics = append(rep.Diagnostics, bds...)
				if err == nil {
					err = fmt.Errorf("decals: NSGo Game cannot build the written scene %s", outPath)
				}
				return err
			}
			rep.Built = len(built.Built.Decals)
			if rep.Built < len(res.Decals) {
				return fmt.Errorf("decals: NSGo Game built %d of the %d decals written", rep.Built, len(res.Decals))
			}
		}
		model := ""
		if isModel {
			model = relativeRef(outPath, inPath)
		}
		for _, e := range targets {
			if e == "nsgo" {
				continue
			}
			files, err := decalset.EngineFiles(res, e, stem, model, filepath.ToSlash(stemIn+"_decals"))
			if err != nil {
				return err
			}
			for _, f := range files {
				p := filepath.Join(outDir, f.Name)
				if err := mediaexr.WriteFile(p, f.Data); err != nil {
					return err
				}
				rep.Files = append(rep.Files, p)
			}
		}
		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) { decalsText(w, &rep) })
	}
}

func decalsText(w io.Writer, rep *DecalsResult) {
	r := rep.Decals
	fmt.Fprintf(w, "decals: %s: %d decals on %d triangles\n", rep.Input, len(r.Decals), r.Triangles)
	for _, c := range r.Counts {
		extra := ""
		if c.Corners > 0 {
			extra += fmt.Sprintf(", %d in corners", c.Corners)
		}
		if c.KeptOut > 0 {
			extra += fmt.Sprintf(", %d kept out", c.KeptOut)
		}
		fmt.Fprintf(w, "  %s: %d of %d over %.3g m2%s\n", c.Rule, c.Placed, c.Wanted, c.Area, extra)
	}
	if rep.Output != "" {
		fmt.Fprintf(w, "wrote %s (%d decals built)\n", rep.Output, rep.Built)
	}
	if len(rep.Textures) > 0 {
		fmt.Fprintf(w, "wrote %d textures in %s\n", len(rep.Textures), filepath.Dir(rep.Textures[0]))
	}
	for _, f := range rep.Files {
		fmt.Fprintf(w, "wrote %s\n", f)
	}
}

// projectRef is target's slash-separated path from the project root, which it must lie under.
func projectRef(root, target string) (string, error) {
	ra, err1 := filepath.Abs(root)
	ta, err2 := filepath.Abs(target)
	if err1 != nil || err2 != nil {
		return "", fmt.Errorf("cannot resolve %s against %s", target, root)
	}
	rel, err := filepath.Rel(ra, ta)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s is outside the project root %s; write the scene beside it or give -asset-root", target, root)
	}
	return filepath.ToSlash(rel), nil
}

// groupBoxes are the world boxes of the scene objects in groups: each object's unit box under its world transform, as an axis-aligned box.
func groupBoxes(sc *sceneclothedit1.Scene, groups []string) []decalset.Box {
	var out []decalset.Box
	if len(groups) == 0 || sc.Doc == nil {
		return nil
	}
	for li := range sc.Doc.Layers {
		sceneformat.WalkObjects(sc.Doc.Layers[li].Objects, func(ob, _ *sceneformat.ObjectDoc) bool {
			in := false
			for _, g := range ob.Groups {
				in = in || slices.Contains(groups, g)
			}
			n := sc.Built.Objects[ob.ID]
			if !in || n == nil {
				return true
			}
			t := n.WorldTransform()
			b := decalset.Box{Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}}
			for c := range 8 {
				p := t.TransformPoint(math3d.Vec3{X: float32(c&1) - 0.5, Y: float32(c>>1&1) - 0.5, Z: float32(c>>2&1) - 0.5})
				for a, v := range [3]float64{float64(p.X), float64(p.Y), float64(p.Z)} {
					b.Min[a], b.Max[a] = math.Min(b.Min[a], v), math.Max(b.Max[a], v)
				}
			}
			out = append(out, b)
			return true
		})
	}
	return out
}

// parseDensity reads a multiplier, or rule=n pairs.
func parseDensity(s string) (float64, map[string]float64, error) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "=") {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, nil, fmt.Errorf("want a number or rule=n,..., got %q", s)
		}
		return v, nil, nil
	}
	m := map[string]float64{}
	for _, part := range splitNames(s) {
		k, vs, ok := strings.Cut(part, "=")
		v, err := strconv.ParseFloat(strings.TrimSpace(vs), 64)
		if !ok || err != nil {
			return 0, nil, fmt.Errorf("want rule=n, got %q", part)
		}
		m[strings.TrimSpace(k)] = v
	}
	return 1, m, nil
}

// parseSizes reads rule=min:max pairs.
func parseSizes(s string) (map[string]decalset.Range, error) {
	m := map[string]decalset.Range{}
	for _, part := range splitNames(s) {
		k, vs, ok := strings.Cut(part, "=")
		a, b, ok2 := strings.Cut(vs, ":")
		lo, err1 := strconv.ParseFloat(strings.TrimSpace(a), 64)
		hi, err2 := strconv.ParseFloat(strings.TrimSpace(b), 64)
		if !ok || !ok2 || err1 != nil || err2 != nil {
			return nil, fmt.Errorf("want rule=min:max, got %q", part)
		}
		m[strings.TrimSpace(k)] = decalset.Range{lo, hi}
	}
	return m, nil
}

// parseFloats reads a comma-separated list of n-tuples of finite numbers.
func parseFloats(s string, n int) ([]float64, error) {
	var vs []float64
	for _, part := range splitNames(s) {
		v, err := strconv.ParseFloat(part, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("%q is not a finite number", part)
		}
		vs = append(vs, v)
	}
	if len(vs)%n != 0 {
		return nil, fmt.Errorf("want groups of %d numbers, got %d numbers", n, len(vs))
	}
	return vs, nil
}

func parsePoints(s string) ([][3]float64, error) {
	vs, err := parseFloats(s, 3)
	if err != nil {
		return nil, err
	}
	var out [][3]float64
	for i := 0; i < len(vs); i += 3 {
		out = append(out, [3]float64{vs[i], vs[i+1], vs[i+2]})
	}
	return out, nil
}

func parseBoxes(s string) ([]decalset.Box, error) {
	var out []decalset.Box
	for part := range strings.SplitSeq(s, ";") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		vs, err := parseFloats(part, 6)
		if err != nil || len(vs) != 6 {
			return nil, fmt.Errorf("want minx,miny,minz,maxx,maxy,maxz, got %q", part)
		}
		out = append(out, decalset.Box{Min: [3]float64{vs[0], vs[1], vs[2]}, Max: [3]float64{vs[3], vs[4], vs[5]}})
	}
	return out, nil
}
