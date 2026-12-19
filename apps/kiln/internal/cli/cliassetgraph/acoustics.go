package cliassetgraph

import (
	"flag"
	"fmt"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/acoustics"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

var acousticsCommand = &cliassemble2.Command{
	Name:    "acoustics",
	Args:    "<level.scene.yaml|model.glb>",
	Summary: "Prepare a level for game audio: an acoustic mesh with Steam Audio materials, rooms with their RT60, reverb zones and doorway portals for Steam Audio, Wwise, Godot, Unity and Unreal",
	Define:  defineAcoustics,
}

type acousticsResult struct {
	clicore.JSONResult
	*acoustics.Level
	Input  string   `json:"input"`
	OutDir string   `json:"outDir"`
	Files  []string `json:"files"`
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
}

func defineAcoustics(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	opts := acoustics.DefaultOptions()
	var (
		engineStr string
		mapStr    string
		outDir    string
		assetRoot string
		jsonOut   bool
		unity     clikit.UnityPackage
	)
	fs.StringVar(&engineStr, "engine", "", "`engines`, separated by commas, to write files for: steamaudio (the mesh as OBJ and its materials' absorption, scattering and transmission), wwise (AkRoom and AkPortal placements with reverb aux bus suggestions), godot (Area3D reverb zones and their audio bus layout), unity (AudioReverbZone settings and an editor script adding them) or unreal (ReverbEffect and AudioVolume settings and a script placing them)")
	fs.StringVar(&outDir, "out-dir", "out", "output `directory` for <level>.acoustics.json, the acoustic mesh <level>.acoustics.glb, the debug model <level>.acoustics-debug.glb and the engine files")
	fs.StringVar(&mapStr, "material-map", "", "`glob=preset` pairs separated by commas, such as 'Wall*=plaster,Rug*=carpet', that give the materials whose names match an acoustic preset ("+strings.Join(acoustics.PresetNames(), ", ")+"), ahead of their surface type")
	fs.Float64Var(&opts.Mesh.MaxError, "max-error", opts.Mesh.MaxError, "how far in `metres` simplifying the acoustic mesh may move a surface")
	fs.Float64Var(&opts.Mesh.DropSmallerThan, "drop-smaller-than", opts.Mesh.DropSmallerThan, "leave out of the acoustic mesh every connected piece whose bounds are under this many `metres` on all three axes (0 keeps all)")
	fs.Float64Var(&opts.Portal.CellSize, "cell-size", opts.Portal.CellSize, "voxel edge in `metres` the rooms and doorways are found at")
	fs.Float64Var(&opts.Portal.MinPortalWidth, "min-portal-width", opts.Portal.MinPortalWidth, "narrowest doorway in `metres`")
	fs.Float64Var(&opts.Portal.MaxPortalWidth, "max-portal-width", opts.Portal.MaxPortalWidth, "widest doorway in `metres`; a wider opening joins two spaces into one room")
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	unity.Define(fs, "-engine unity: also pack the Unity reverb zones and their editor script into this .unitypackage `file`", "-unitypackage: project `folder` the assets go in (default Assets/Kiln/<level name>)")
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("expected one scene or model path, got %d", len(args))
		}
		var engines []string
		for e := range strings.SplitSeq(engineStr, ",") {
			e = strings.ToLower(strings.TrimSpace(e))
			if e == "" || slices.Contains(engines, e) {
				continue
			}
			if !slices.Contains(acoustics.Engines, e) {
				return clicore.Usagef("-engine %q: want %s", e, strings.Join(acoustics.Engines, ", "))
			}
			engines = append(engines, e)
		}
		if mapStr != "" {
			rules, err := acoustics.ParseMap(mapStr)
			if err != nil {
				return clicore.Usagef("-material-map: %v", err)
			}
			opts.Map = rules
		}
		for _, c := range []struct {
			name string
			v    float64
			zero bool
		}{{"max-error", opts.Mesh.MaxError, false}, {"drop-smaller-than", opts.Mesh.DropSmallerThan, true}, {"cell-size", opts.Portal.CellSize, false}, {"min-portal-width", opts.Portal.MinPortalWidth, false}} {
			if math.IsNaN(c.v) || math.IsInf(c.v, 0) || c.v < 0 || (c.v == 0 && !c.zero) {
				return clicore.Usagef("-%s must be a finite number above 0, got %v", c.name, c.v)
			}
		}
		if math.IsNaN(opts.Portal.MaxPortalWidth) || math.IsInf(opts.Portal.MaxPortalWidth, 0) || opts.Portal.MaxPortalWidth < opts.Portal.MinPortalWidth {
			return clicore.Usagef("-max-portal-width (%v) must be >= -min-portal-width (%v)", opts.Portal.MaxPortalWidth, opts.Portal.MinPortalWidth)
		}
		inPath := args[0]
		isModel := clicore.IsMeshModel(inPath)
		if isModel && assetRoot != "" {
			return clicore.Usagef("-asset-root needs a scene")
		}
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		stem = strings.TrimSuffix(stem, ".scene")
		if err := unity.Check(slices.Contains(engines, "unity"), "-engine unity", "Assets/Kiln/"+stem); err != nil {
			return err
		}

		rep := acousticsResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "acoustics"}, Input: inPath, OutDir: outDir, Files: []string{}}
		var (
			sc  *sceneclothedit1.Scene
			ds  []diag.Diagnostic
			err error
		)
		if isModel {
			sc, ds, err = climesh.LoadMeshInput(inPath)
		} else {
			sc, ds, err = climesh.LoadProjectScene(inPath, "", assetRoot)
		}
		rep.Diagnostics = append(rep.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			if err != nil && !diag.HasErrors(ds) {
				return err
			}
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}

		lv, err := acoustics.Analyze(sc, authormeshdecimate.NavCollideSkips(sc.Doc), opts)
		if err != nil {
			return err
		}
		rep.Level = lv

		write := func(name string, data []byte) error {
			p := filepath.Join(outDir, name)
			if err := mediaexr.WriteFile(p, data); err != nil {
				return err
			}
			rep.Files = append(rep.Files, p)
			return nil
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		levelPath := filepath.Join(outDir, stem+".acoustics.json")
		if err := climesh.WriteJSONFile(levelPath, lv); err != nil {
			return err
		}
		rep.Files = append(rep.Files, levelPath)
		mesh, err := acoustics.MeshGLB(lv)
		if err != nil {
			return err
		}
		if err := write(acoustics.MeshFile(stem), mesh); err != nil {
			return err
		}
		debug, err := acoustics.DebugGLB(lv)
		if err != nil {
			return err
		}
		if err := write(acoustics.DebugFile(stem), debug); err != nil {
			return err
		}
		var unityFiles []string
		for _, e := range engines {
			files, err := acoustics.EngineFiles(lv, stem, e)
			if err != nil {
				return err
			}
			for _, f := range files {
				if err := write(f.Name, f.Data); err != nil {
					return err
				}
				if e == "unity" {
					unityFiles = append(unityFiles, f.Name)
				}
			}
		}
		if unity.File != "" {
			if err := unity.Pack(outDir, unityFiles); err != nil {
				return fmt.Errorf("acoustics: %w", err)
			}
			rep.UnityPackage = unity.File
		}

		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "acoustics: %d room(s), %d portal(s), %d -> %d triangles in %d material(s)\n", len(lv.Rooms), len(lv.Portals), lv.Triangles, lv.MeshTriangles, len(lv.Presets))
			if !lv.Enclosed {
				fmt.Fprintln(w, "no enclosed air: the level is open, so it has no rooms")
			}
			for _, r := range lv.Rooms {
				fmt.Fprintf(w, "  %s: %.1f m³, %.1f m², RT60 %.2f / %.2f / %.2f s (%s)\n", r.Name, r.Volume, r.SurfaceArea, r.RT60[0], r.RT60[1], r.RT60[2], r.Formula)
			}
			for _, f := range rep.Files {
				fmt.Fprintf(w, "wrote %s\n", f)
			}
			if rep.UnityPackage != "" {
				fmt.Fprintf(w, "wrote %s\n", rep.UnityPackage)
			}
		})
	}
}
