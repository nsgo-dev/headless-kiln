package clitexpack

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/levelscene"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/spawns"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

var SpawnsCommand = &cliassemble2.Command{
	Name:    "spawns",
	Args:    "<level" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Place team spawn, respawn, pickup and objective socket markers on any level by navmesh reachability, cover, spacing, enemy sightlines and per-team path balance, with a JSON report, Godot, Unity and Unreal sidecars and an NSGo Game scene of grouped marker objects and trigger3d pickup and objective volumes",
	Define:  defineSpawns,
}

// spawnMarkerPrefixes are the socket names kiln spawns owns: a rerun, or a level from kiln gen kit arena, has them replaced rather than duplicated.
var spawnMarkerPrefixes = []string{"socket_spawn_", "socket_respawn_", "socket_pickup_", "socket_objective_"}

type SpawnsResult struct {
	clicore.JSONResult
	Input    string         `json:"input"`
	Output   string         `json:"output,omitempty"`
	Report   string         `json:"report,omitempty"`
	Files    []string       `json:"files,omitempty"`
	Replaced []string       `json:"replaced,omitempty"`
	Markers  int            `json:"markers"`
	Spawns   *spawns.Result `json:"spawns,omitempty"`
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
	// Scene is the NSGo Game scene -engine nsgo wrote, SceneReplaced the objects of an earlier run it replaced there, and NSGoNotes the kinds without a dedicated NSGo Game counterpart.
	Scene         string   `json:"scene,omitempty"`
	SceneReplaced int      `json:"sceneReplaced,omitempty"`
	NSGoNotes     []string `json:"nsgoNotes,omitempty"`
	Preview       string   `json:"preview,omitempty"`
}

func defineSpawns(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	d := spawns.DefaultOptions()
	o := d
	var (
		outPath, reportPath, engines, assetRoot, previewPath string
		jsonOut, writeScene                                  bool
		areaMap                                              clispatial.AreaMap
		unity                                                clikit.UnityPackage
	)
	fs.StringVar(&outPath, "o", "", "output `.glb` with the markers as socket empty nodes (default out/<name>-spawns.glb)")
	fs.StringVar(&reportPath, "report-out", "", "placement report JSON `file` (default <-o stem>.spawns.json)")
	fs.StringVar(&engines, "engine", "", "comma-separated `engines` to write marker files for beside -o: godot (<stem>.spawns.tscn of Marker3D nodes), unity (<stem>.spawns.unity.json and .cs placing GameObjects), unreal (<stem>.spawns.unreal.json and .py placing Player Start and Target Point actors) or nsgo (<input>.spawns.scene.yaml beside the input, or beside -o for a model NSGo Game cannot load, which it draws from -o: the input scene, or a new scene of the model with a camera over it and a sun, with a grouped object per marker and trigger3d cylinders on pickups and objectives)")
	fs.BoolVar(&writeScene, "write-scene", false, "-engine nsgo: add the markers to the input scene itself, replacing the ones an earlier run added (implies -engine nsgo)")
	fs.StringVar(&previewPath, "preview", "", "write a top-down PNG `file` of the walkable floor with spawns and respawns in team colours, pickups and objectives")
	unity.Define(fs, "-engine unity: also pack the Unity markers and their editor script into this .unitypackage `file`", "-unitypackage: project `folder` the assets go in (default Assets/Kiln/<-o file name>)")
	fs.IntVar(&o.Teams, "teams", d.Teams, fmt.Sprintf("number of `teams` (1-%d)", spawns.MaxTeams))
	fs.IntVar(&o.SpawnsPerTeam, "spawns", d.SpawnsPerTeam, "initial spawn points per team `N`")
	fs.IntVar(&o.RespawnsPerTeam, "respawns", d.RespawnsPerTeam, "respawn points per team `N`, nearer the objectives than the spawns")
	fs.IntVar(&o.Pickups, "pickups", d.Pickups, "pickup slots `N` along the main routes")
	fs.IntVar(&o.Objectives, "objectives", d.Objectives, "objective markers `N`, the first at the level's walkable centre")
	fs.Float64Var(&o.MinSpacing, "min-spacing", d.MinSpacing, "least distance between any two markers in `metres`")
	fs.Float64Var(&o.EyeHeight, "eye-height", d.EyeHeight, "height above the floor of the sightlines between enemy spawns, in `metres`")
	fs.Float64Var(&o.Tolerance, "tolerance", d.Tolerance, "largest accepted spread of the teams' mean spawn path distance to the objectives, as a `fraction` of the largest")
	fs.Int64Var(&o.Seed, "seed", d.Seed, "placement `seed`; the same level, flags and seed give the same markers")
	fs.Float64Var(&o.Tactical.CellSize, "cell-size", d.Tactical.CellSize, "walkable floor sampling cell size in `metres`")
	fs.Float64Var(&o.Tactical.MaxSlopeDeg, "max-slope", d.Tactical.MaxSlopeDeg, "maximum walkable slope from +Y in `degrees` (0-89.9)")
	fs.Float64Var(&o.Tactical.AgentHeight, "agent-height", d.Tactical.AgentHeight, "minimum headroom over a marker in `metres`")
	fs.Float64Var(&o.Tactical.MaxStep, "max-step", d.Tactical.MaxStep, "maximum step height between walkable cells in `metres`")
	fs.Float64Var(&o.Tactical.WaypointSpacing, "candidate-spacing", d.Tactical.WaypointSpacing, "spacing of the candidate positions on the walkable graph in `metres`")
	areaMap.Define(fs)
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("expected one level or model path, got %d", len(args))
		}
		for _, f := range []struct {
			name string
			v    float64
		}{{"cell-size", o.Tactical.CellSize}, {"candidate-spacing", o.Tactical.WaypointSpacing}} {
			if math.IsNaN(f.v) || math.IsInf(f.v, 0) || f.v <= 0 {
				return clicore.Usagef("-%s must be positive and finite, got %v", f.name, f.v)
			}
		}
		if s := o.Tactical.MaxSlopeDeg; math.IsNaN(s) || s < 0 || s >= 90 {
			return clicore.Usagef("-max-slope must be in [0, 90), got %v", s)
		}
		for _, f := range []struct {
			name string
			v    float64
		}{{"agent-height", o.Tactical.AgentHeight}, {"max-step", o.Tactical.MaxStep}, {"min-spacing", o.MinSpacing}, {"tolerance", o.Tolerance}} {
			if math.IsNaN(f.v) || math.IsInf(f.v, 0) || f.v < 0 {
				return clicore.Usagef("-%s must be >= 0 and finite, got %v", f.name, f.v)
			}
		}
		if math.IsNaN(o.EyeHeight) || math.IsInf(o.EyeHeight, 0) || o.EyeHeight <= 0 {
			return clicore.Usagef("-eye-height must be positive and finite, got %v", o.EyeHeight)
		}
		if o.Teams < 1 || o.Teams > spawns.MaxTeams {
			return clicore.Usagef("-teams must be 1-%d, got %d", spawns.MaxTeams, o.Teams)
		}
		if o.SpawnsPerTeam < 1 || o.SpawnsPerTeam > spawns.MaxPerKind {
			return clicore.Usagef("-spawns must be 1-%d, got %d", spawns.MaxPerKind, o.SpawnsPerTeam)
		}
		for _, f := range []struct {
			name string
			v    int
		}{{"respawns", o.RespawnsPerTeam}, {"pickups", o.Pickups}, {"objectives", o.Objectives}} {
			if f.v < 0 || f.v > spawns.MaxPerKind {
				return clicore.Usagef("-%s must be 0-%d, got %d", f.name, spawns.MaxPerKind, f.v)
			}
		}
		var engineList []string
		nsgo := writeScene
		for _, e := range clicore.SplitClipList(engines) {
			if e == "nsgo" {
				nsgo = true
				continue
			}
			if !slices.Contains(spawns.Engines, e) {
				return clicore.Usagef("-engine %q: want %s, nsgo", e, strings.Join(spawns.Engines, ", "))
			}
			if !slices.Contains(engineList, e) {
				engineList = append(engineList, e)
			}
		}
		var err error
		if o.AreaMap, err = areaMap.Rules(); err != nil {
			return err
		}
		inPath := args[0]
		isScene := !clispatial.IsModelFile(inPath)
		if writeScene && !isScene {
			return clicore.Usagef("-write-scene needs a scene")
		}
		if previewPath != "" && !strings.EqualFold(filepath.Ext(previewPath), ".png") {
			return clicore.Usagef("-preview must end in .png, got %q", previewPath)
		}
		var nsgoDoc *sceneformat.SceneDoc
		if nsgo && isScene {
			raw, err := os.ReadFile(inPath)
			if err != nil {
				return err
			}
			if nsgoDoc, err = sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: inPath}); err != nil {
				return fmt.Errorf("parse scene %s: %w", inPath, err)
			}
			if !nsgoDoc.Has3D() {
				return clicore.Usagef("%s is a 2D scene; -engine nsgo writes Y-up 3D markers", inPath)
			}
		}
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		stem = strings.TrimSuffix(stem, ".scene")
		if outPath == "" {
			outPath = filepath.Join("out", stem+"-spawns.glb")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", outPath)
		}
		outStem := strings.TrimSuffix(outPath, filepath.Ext(outPath))
		if reportPath == "" {
			reportPath = outStem + ".spawns.json"
		}
		if !strings.EqualFold(filepath.Ext(reportPath), ".json") {
			return clicore.Usagef("-report-out %q must end with .json", reportPath)
		}
		if err := unity.Check(slices.Contains(engineList, "unity"), "-engine unity", "Assets/Kiln/"+filepath.Base(outStem)); err != nil {
			return err
		}

		var (
			sc *sceneclothedit1.Scene
			ds []diag.Diagnostic
		)
		if !isScene {
			sc, ds, _, err = clispatial.LoadModelFile(inPath, clicore.ModelVars{})
		} else {
			sc, ds, err = climesh.LoadProjectScene(inPath, "", assetRoot)
		}
		if err != nil {
			return err
		}
		if ds == nil {
			ds = []diag.Diagnostic{}
		}
		rep := SpawnsResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "spawns", Diagnostics: ds}, Input: inPath}
		if diag.HasErrors(ds) {
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}

		res, err := spawns.Place(sc, o)
		if err != nil {
			return err
		}
		res.Source = filepath.Base(inPath)
		rep.Diagnostics = append(rep.Diagnostics, clispatial.LiquidDiagnostics(inPath, res.Liquids)...)

		// A .glb keeps its own bytes, so the markers add to it without a re-export; anything else is exported first.
		var glb []byte
		if strings.EqualFold(filepath.Ext(inPath), ".glb") {
			glb, err = os.ReadFile(inPath)
		} else {
			glb, _, err = sceneexportglb.ExportGLB(sc.Built, scenefbx.ModelAnimations(sc.Built))
		}
		if err != nil {
			return err
		}
		existing, err := authorcrowd.ListSockets(glb)
		if err != nil {
			return err
		}
		var stale []string
		for _, s := range existing {
			for _, p := range spawnMarkerPrefixes {
				if strings.HasPrefix(s.Name, p) {
					stale = append(stale, s.Name)
					break
				}
			}
		}
		if len(stale) > 0 {
			if glb, _, err = authorcrowd.RemoveSockets(glb, stale); err != nil {
				return err
			}
		}
		specs := make([]authormeshislands.SocketSpec, len(res.Markers))
		for i, m := range res.Markers {
			specs[i] = authormeshislands.SocketSpec{Name: m.Name, LocalPosition: m.Position, LocalRotation: m.Rotation, HasQuat: true}
		}
		if glb, _, err = authorcrowd.UpsertSockets(glb, specs); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(outPath, glb); err != nil {
			return err
		}
		reportJSON, err := spawns.JSON(res)
		if err != nil {
			return err
		}
		if err := mediaexr.WriteFile(reportPath, reportJSON); err != nil {
			return err
		}
		var unityFiles []string
		for _, e := range engineList {
			files, err := spawns.EngineFiles(res, filepath.Base(outStem), e)
			if err != nil {
				return err
			}
			for _, f := range files {
				p := filepath.Join(filepath.Dir(outPath), f.Name)
				if err := mediaexr.WriteFile(p, f.Data); err != nil {
					return err
				}
				rep.Files = append(rep.Files, p)
				if e == "unity" {
					unityFiles = append(unityFiles, f.Name)
				}
			}
		}
		if unity.File != "" {
			if err := unity.Pack(filepath.Dir(outPath), unityFiles); err != nil {
				return fmt.Errorf("spawns: %w", err)
			}
			rep.UnityPackage = unity.File
		}

		if nsgo {
			scenePath := inPath
			if !writeScene {
				scenePath = strings.TrimSuffix(strings.TrimSuffix(inPath, filepath.Ext(inPath)), ".scene") + ".spawns.scene.yaml"
			}
			if nsgoDoc == nil {
				// NSGo Game loads glTF, so an OBJ or STL level is referenced through the .glb written above.
				model := inPath
				if e := strings.ToLower(filepath.Ext(inPath)); e != ".glb" && e != ".gltf" {
					model = outPath
					scenePath = filepath.Join(filepath.Dir(outPath), filepath.Base(scenePath))
				}
				ref, err := climesh.SceneRef(scenePath, model)
				if err != nil {
					return err
				}
				box, _ := scenemesh.RestWorldBounds(sc.Built)
				nsgoDoc = levelscene.New(stem, ref, box)
			}
			n, err := spawns.ApplyNSGo(nsgoDoc, res)
			if err != nil {
				return clicore.Usagef("%v", strings.TrimPrefix(err.Error(), "spawns: "))
			}
			encoded, err := sceneformat.Encode(nsgoDoc)
			if err != nil {
				return fmt.Errorf("encode scene: %w", err)
			}
			if _, err := sceneformat.ParseWith(encoded, sceneformat.ParseOptions{File: scenePath}); err != nil {
				return fmt.Errorf("spawns: the written scene does not parse: %w", err)
			}
			if err := mediaexr.WriteFile(scenePath, encoded); err != nil {
				return err
			}
			rep.Scene, rep.SceneReplaced, rep.NSGoNotes = scenePath, n, spawns.NSGoNotes
		}
		if previewPath != "" {
			if dir := filepath.Dir(previewPath); dir != "." {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return err
				}
			}
			if err := mediaexr.WritePNG(previewPath, spawns.Preview(res, 0)); err != nil {
				return err
			}
			rep.Preview = previewPath
		}

		rep.Output, rep.Report, rep.Replaced, rep.Markers, rep.Spawns = outPath, reportPath, stale, len(res.Markers), res
		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			c := res.Checks
			fmt.Fprintf(w, "spawns: %d markers for %d team(s) on %d candidates; min spawn spacing %.2f m, %d enemy sightline(s), %d unreachable, balance spread %.1f%%\n",
				len(res.Markers), res.Teams, res.Candidates, c.MinSpawnSpacing, c.EnemySightlines, c.Unreachable, 100*c.BalanceSpread)
			for _, n := range res.Notes {
				fmt.Fprintf(w, "note: %s\n", n)
			}
			fmt.Fprintf(w, "wrote %s\nwrote %s\n", outPath, reportPath)
			for _, f := range rep.Files {
				fmt.Fprintf(w, "wrote %s\n", f)
			}
			if rep.UnityPackage != "" {
				fmt.Fprintf(w, "wrote %s\n", rep.UnityPackage)
			}
			if rep.Scene != "" {
				fmt.Fprintf(w, "wrote %s (%d NSGo Game objects, %d replaced)\n", rep.Scene, len(res.Markers), rep.SceneReplaced)
				for _, n := range rep.NSGoNotes {
					fmt.Fprintf(w, "nsgo: %s\n", n)
				}
			}
			if rep.Preview != "" {
				fmt.Fprintf(w, "wrote %s\n", rep.Preview)
			}
		})
	}
}
