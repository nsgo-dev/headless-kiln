package cmdsu

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorglb"
	_ "github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formats/unitypackage"
)

var SurfacetypeCommand = &clikit.Command{
	Name:    "surfacetype",
	Args:    "<model.glb>",
	Summary: "Tag each material with a physical surface type (metal, wood, grass...) for footsteps, impacts and friction, pass it to collision nodes and write engine physics materials",
	Define:  defineSurfacetype,
}

type surfacetypeResult struct {
	clikit.Result
	*authorglb.SurfaceTypeReport
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
}

func defineSurfacetype(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		auto      bool
		mapStr    string
		typesPath string
		engineStr string
		outDir    string
		out       string
		scenePath string
		assetRoot string
		unityPkg  string
		unityRoot string
		asJSON    bool
	)
	fs.BoolVar(&auto, "auto", false, "infer each material's surface from its name words and Kiln preset names, then from PBR values (metallic near 1 is metal, transmission glass); unknown materials get default with a warning")
	fs.StringVar(&mapStr, "map", "", "glob=surface `pairs` separated by commas, such as 'Metal_*=metal,Wood_*=wood', matched against material names ignoring case; they win over -auto")
	fs.StringVar(&typesPath, "types", "", "YAML `file` mapping surface names to friction, staticFriction, restitution, density (kg/m³), frictionCombine, bounceCombine (average, min, max or multiply) and keywords, overriding or adding to the built-in set")
	fs.StringVar(&engineStr, "engine", "", "`engines`, separated by commas, to write physics materials for: unreal (<model>_surfaces.py), unity (.physicMaterial assets), godot (PhysicsMaterial .tres) or nsgo (.physics.yaml), each with a <model>_surfaces.json mapping")
	fs.StringVar(&outDir, "out-dir", "", "`directory` for the engine files, one subdirectory per engine (default: the output model's directory)")
	fs.StringVar(&out, "o", "", "output `model.glb`")
	fs.StringVar(&scenePath, "scene", "", "with -engine nsgo, a scene `file` whose objects placing the model get the model's dominant surface as their body3d physicsMaterial, rewritten in place")
	fs.StringVar(&assetRoot, "asset-root", "", "`directory` the -scene's paths are relative to (default: the scene's directory)")
	fs.StringVar(&unityPkg, "unitypackage", "", "-engine unity: also pack the .physicMaterial assets and the surfaces mapping into this .unitypackage `file`")
	fs.StringVar(&unityRoot, "unity-root", "", "-unitypackage: project `folder` the assets go in (default Assets/Kiln/<output model name>)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("surfacetype takes one .glb file, got %d arguments", len(args))
		}
		if !strings.EqualFold(filepath.Ext(args[0]), ".glb") {
			return clikit.Usagef("surfacetype reads a .glb file, got %q", args[0])
		}
		if out == "" || !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must name the output .glb")
		}
		if !auto && mapStr == "" {
			return clikit.Usagef("give -auto, -map or both")
		}
		opts := authorglb.SurfaceTypeOptions{Auto: auto, OutDir: outDir, Scene: scenePath, AssetRoot: assetRoot, Types: authorglb.BuiltinSurfaceTypes()}
		if mapStr != "" {
			rules, err := authorglb.ParseSurfaceMap(mapStr)
			if err != nil {
				return clikit.Usagef("-map: %v", err)
			}
			opts.Map = rules
		}
		if typesPath != "" {
			data, err := os.ReadFile(typesPath)
			if err != nil {
				return err
			}
			if opts.Types, err = authorglb.ApplySurfaceTypesYAML(opts.Types, data); err != nil {
				return clikit.Usagef("-types %s: %v", typesPath, err)
			}
		}
		known := map[string]bool{}
		for _, t := range opts.Types {
			known[t.Name] = true
		}
		for _, r := range opts.Map {
			if !known[r.Surface] {
				names := make([]string, 0, len(opts.Types))
				for _, t := range opts.Types {
					names = append(names, t.Name)
				}
				return clikit.Usagef("-map %s=%s: unknown surface (known: %s)", r.Glob, r.Surface, strings.Join(names, ", "))
			}
		}
		for e := range strings.SplitSeq(engineStr, ",") {
			e = strings.ToLower(strings.TrimSpace(e))
			if e == "" || slices.Contains(opts.Engines, e) {
				continue
			}
			if !slices.Contains(authorglb.SurfaceEngines, e) {
				return clikit.Usagef("-engine must be among %s, got %q", strings.Join(authorglb.SurfaceEngines, ", "), e)
			}
			opts.Engines = append(opts.Engines, e)
		}
		if scenePath != "" && !slices.Contains(opts.Engines, authorglb.SurfaceEngineNSGo) {
			return clikit.Usagef("-scene needs -engine nsgo")
		}
		if assetRoot != "" && scenePath == "" {
			return clikit.Usagef("-asset-root needs -scene")
		}
		if unityPkg == "" && unityRoot != "" {
			return clikit.Usagef("-unity-root needs -unitypackage")
		}
		if unityPkg != "" {
			if !slices.Contains(opts.Engines, authorglb.SurfaceEngineUnity) {
				return clikit.Usagef("-unitypackage needs -engine unity")
			}
			if unityRoot == "" {
				unityRoot = "Assets/Kiln/" + strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
			}
			if err := unitypackage.CheckRoot(unityRoot); err != nil {
				return clikit.Usagef("-unity-root: %v", err)
			}
		}
		rep, err := authorglb.SurfaceTypeGLB(args[0], out, opts)
		if err != nil {
			return err
		}
		doc := surfacetypeResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "surfacetype"}, SurfaceTypeReport: &rep}
		if unityPkg != "" {
			// The unity engine directory: the .physicMaterial assets with their .meta and the mapping naming them by guid.
			dir := outDir
			if dir == "" {
				dir = filepath.Dir(out)
			}
			dir = filepath.Join(dir, authorglb.SurfaceEngineUnity)
			var files []string
			for _, w := range rep.Written {
				if rel, err := filepath.Rel(dir, w); err == nil && filepath.IsLocal(rel) {
					files = append(files, filepath.ToSlash(rel))
				}
			}
			if err := unitypackage.Pack(unityPkg, dir, unityRoot, files); err != nil {
				return fmt.Errorf("surfacetype: %w", err)
			}
			doc.UnityPackage = unityPkg
		}
		if !asJSON {
			printSurfacetype(a, rep, doc.UnityPackage)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func printSurfacetype(a *clikit.IO, rep authorglb.SurfaceTypeReport, unityPkg string) {
	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "MATERIAL\tSURFACE\tFROM\tCONFIDENCE\tEVIDENCE")
	for _, m := range rep.Materials {
		name := m.Name
		if name == "" {
			name = fmt.Sprintf("#%d", m.Index)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", name, m.Surface, m.From, m.Confidence, m.Evidence)
	}
	_ = tw.Flush()
	if len(rep.Colliders) > 0 {
		tw = tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "COLLIDER\tSURFACE\tSOURCE")
		for _, c := range rep.Colliders {
			fmt.Fprintf(tw, "%s\t%s\t%s\n", c.Name, c.Surface, c.Source)
		}
		_ = tw.Flush()
	}
	for _, w := range rep.Warnings {
		fmt.Fprintf(a.Stdout, "warning: %s\n", w)
	}
	for _, n := range rep.Notes {
		fmt.Fprintf(a.Stdout, "note: %s\n", n)
	}
	if rep.Scene != nil {
		fmt.Fprintf(a.Stdout, "scene: %s: %d object(s) use %s\n", rep.Scene.File, len(rep.Scene.Objects), rep.Scene.PhysicsMaterial)
	}
	fmt.Fprintf(a.Stdout, "surfacetype: %d material(s), %d collider(s), dominant %s, wrote %s and %d file(s)\n", len(rep.Materials), len(rep.Colliders), rep.Dominant, rep.Output, len(rep.Written))
	if unityPkg != "" {
		fmt.Fprintf(a.Stdout, "unitypackage: %s\n", unityPkg)
	}
}
