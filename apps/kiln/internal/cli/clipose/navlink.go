package clipose

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/navarea"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/navlinks"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

var NavlinkCommand = &cliassemble2.Command{
	Name:    "navlink",
	Args:    "<level" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Extract Recast/Unity/Unreal off-mesh AI traversal links (jump-gap, drop-down, vault, climb-up) with an optional debug arc .glb, and write them as NSGo Game nav_link objects, Godot NavigationLink3D nodes, Unity NavMeshLinks or Unreal NavLinkProxies",
	Define:  defineNavlink,
}

// NavlinkResult is kiln navlink's report. Written lists the -engine files, and the input scene when -write-scene rewrote it; UnityPackage is the .unitypackage -unitypackage wrote.
type NavlinkResult struct {
	clicore.JSONResult
	Input        string                     `json:"input"`
	Output       string                     `json:"output,omitempty"`
	DebugMesh    string                     `json:"debugMesh,omitempty"`
	Links        int                        `json:"links"`
	Stats        scenelighting.NavLinkStats `json:"stats"`
	NavLinks     *scenelighting.NavLinkSet  `json:"navLinks,omitempty"`
	Written      []string                   `json:"written,omitempty"`
	UnityPackage string                     `json:"unityPackage,omitempty"`
}

func defineNavlink(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath       string
		debugMeshPath string
		cellSize      float64
		maxDrop       float64
		maxJumpDist   float64
		maxJumpHeight float64
		maxClimb      float64
		minSpacing    float64
		maxSlope      float64
		agentHeight   float64
		assetRoot     string
		jsonOut       bool
		engineStr     string
		outDir        string
		snapRadius    float64
		writeScene    bool
		unity         clikit.UnityPackage
		areaMap       clispatial.AreaMap
	)
	fs.StringVar(&outPath, "o", "", "output off-mesh navigation link table JSON `file`")
	fs.StringVar(&debugMeshPath, "debug-mesh", "", "export color-coded 3D parabolic arc ribbons and endpoint markers .glb `file`")
	fs.Float64Var(&cellSize, "cell-size", scenelighting.DefaultNavLinkCellSize, "walkable surface sampling cell size in `metres`")
	fs.Float64Var(&maxDrop, "max-drop", scenelighting.DefaultNavLinkMaxDrop, "maximum one-way drop-down height in `metres`")
	fs.Float64Var(&maxJumpDist, "max-jump-dist", scenelighting.DefaultNavLinkMaxJumpDist, "maximum horizontal jump-gap distance in `metres`")
	fs.Float64Var(&maxJumpHeight, "max-jump-height", scenelighting.DefaultNavLinkMaxJumpHeight, "maximum vertical elevation delta for a jump-gap in `metres`")
	fs.Float64Var(&maxClimb, "max-climb", scenelighting.DefaultNavLinkMaxClimb, "maximum vertical climb-up / mantle height in `metres`")
	fs.Float64Var(&minSpacing, "min-spacing", scenelighting.DefaultNavLinkMinSpacing, "minimum spacing in `metres` between deduplicated parallel links of the same type")
	fs.Float64Var(&maxSlope, "max-slope", scenelighting.DefaultNavLinkMaxSlopeDeg, "maximum walkable slope angle from +Y in `degrees` (0-89.9)")
	fs.Float64Var(&agentHeight, "agent-height", scenelighting.DefaultNavLinkAgentHeight, "agent standing headroom clearance in `metres`")
	fs.StringVar(&engineStr, "engine", "", "`engines`, separated by commas, to write the links for: nsgo (<stem>.navlinks.scene.yaml of nav_link objects, placing the level for game navmesh to bake with them), godot (<stem>.navlinks.tscn of NavigationLink3D nodes), unity (JSON and an editor script adding NavMeshLink components) or unreal (JSON and a Python script spawning NavLinkProxy actors)")
	fs.StringVar(&outDir, "out-dir", "", "`directory` for the -engine files (default: the -o file's directory, else the input's)")
	fs.Float64Var(&snapRadius, "snap-radius", navlinks.DefaultSnapRadius, "how far in `metres` an engine may move a link endpoint onto its navigation mesh, which keeps an agent radius back from the ledges the endpoints stand on")
	fs.BoolVar(&writeScene, "write-scene", false, "add the links to the input scene itself as nav_link objects, replacing the ones an earlier run added")
	unity.Define(fs, "-engine unity: also pack the Unity links and their editor script into this .unitypackage `file`", "-unitypackage: project `folder` the assets go in (default Assets/Kiln/<-o or input name>)")
	areaMap.Define(fs)
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("expected one level or model path, got %d", len(args))
		}
		if math.IsNaN(cellSize) || math.IsInf(cellSize, 0) || cellSize <= 0 {
			return clicore.Usagef("-cell-size must be positive and finite, got %v", cellSize)
		}
		if math.IsNaN(maxDrop) || math.IsInf(maxDrop, 0) || maxDrop < 0 {
			return clicore.Usagef("-max-drop must be >= 0 and finite, got %v", maxDrop)
		}
		if math.IsNaN(maxJumpDist) || math.IsInf(maxJumpDist, 0) || maxJumpDist < 0 {
			return clicore.Usagef("-max-jump-dist must be >= 0 and finite, got %v", maxJumpDist)
		}
		if math.IsNaN(maxJumpHeight) || math.IsInf(maxJumpHeight, 0) || maxJumpHeight < 0 {
			return clicore.Usagef("-max-jump-height must be >= 0 and finite, got %v", maxJumpHeight)
		}
		if math.IsNaN(maxClimb) || math.IsInf(maxClimb, 0) || maxClimb < 0 {
			return clicore.Usagef("-max-climb must be >= 0 and finite, got %v", maxClimb)
		}
		if math.IsNaN(minSpacing) || math.IsInf(minSpacing, 0) || minSpacing < 0 {
			return clicore.Usagef("-min-spacing must be >= 0 and finite, got %v", minSpacing)
		}
		if math.IsNaN(maxSlope) || math.IsInf(maxSlope, 0) || maxSlope < 0 || maxSlope >= 90 {
			return clicore.Usagef("-max-slope must be in [0, 90), got %v", maxSlope)
		}
		if math.IsNaN(agentHeight) || math.IsInf(agentHeight, 0) || agentHeight < 0 {
			return clicore.Usagef("-agent-height must be >= 0 and finite, got %v", agentHeight)
		}
		if debugMeshPath != "" && !strings.EqualFold(filepath.Ext(debugMeshPath), ".glb") {
			return clicore.Usagef("-debug-mesh expects a .glb output path, got %q", debugMeshPath)
		}
		if math.IsNaN(snapRadius) || math.IsInf(snapRadius, 0) || snapRadius < 0 {
			return clicore.Usagef("-snap-radius must be >= 0 and finite, got %v", snapRadius)
		}
		rules, err := areaMap.Rules()
		if err != nil {
			return err
		}
		var engines []string
		for e := range strings.SplitSeq(engineStr, ",") {
			if e = strings.ToLower(strings.TrimSpace(e)); e == "" || slices.Contains(engines, e) {
				continue
			}
			if !slices.Contains(navlinks.Engines, e) {
				return clicore.Usagef("-engine %q: want %s", e, strings.Join(navlinks.Engines, ", "))
			}
			engines = append(engines, e)
		}

		inPath := args[0]
		isModel := clispatial.IsModelFile(inPath)
		if writeScene && isModel {
			return clicore.Usagef("-write-scene needs a scene, got the model %q", inPath)
		}
		if len(engines) > 0 && outDir == "" {
			outDir = filepath.Dir(inPath)
			if outPath != "" {
				outDir = filepath.Dir(outPath)
			}
		}
		stem := strings.TrimSuffix(navmeshStem(inPath, outPath), ".navlinks")
		if err := unity.Check(slices.Contains(engines, "unity"), "-engine unity", "Assets/Kiln/"+stem); err != nil {
			return err
		}
		var (
			sc *sceneclothedit1.Scene
			ds []diag.Diagnostic
		)
		if isModel {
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
		rep := NavlinkResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "navlink", Diagnostics: ds},
			Input:      inPath,
			Output:     outPath,
			DebugMesh:  debugMeshPath,
		}
		if diag.HasErrors(ds) {
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}

		in, err := sceneobject.NavMeshInputOf(sc)
		if err != nil {
			return err
		}
		kinds, liquids := navarea.Ground(in, rules)
		rep.Diagnostics = append(rep.Diagnostics, clispatial.LiquidDiagnostics(inPath, liquids)...)
		set, err := scenelighting.BuildNavLinksGround(in.Tris, kinds, scenelighting.NavLinkOptions{
			CellSize:      cellSize,
			MaxDrop:       maxDrop,
			MaxJumpDist:   maxJumpDist,
			MaxJumpHeight: maxJumpHeight,
			MaxClimb:      maxClimb,
			MinSpacing:    minSpacing,
			MaxSlopeDeg:   maxSlope,
			AgentHeight:   agentHeight,
			AgentRadius:   scenelighting.DefaultNavLinkAgentRadius,
			MaxStep:       scenelighting.DefaultNavLinkMaxStep,
		})
		if err != nil {
			return err
		}

		if outPath != "" {
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(set); err != nil {
				return fmt.Errorf("encode navlink json: %w", err)
			}
			if err := mediaexr.WriteFile(outPath, buf.Bytes()); err != nil {
				return err
			}
		}

		if debugMeshPath != "" {
			glbBytes, err := scenelighting.EncodeNavLinksDebugGLB(set)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(debugMeshPath, glbBytes); err != nil {
				return err
			}
		}

		var unityFiles []string
		if len(engines) > 0 {
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}
			opt := navlinks.Options{Stem: stem, SnapRadius: snapRadius}
			// The NSGo Game scene draws the level so game navmesh bakes its geometry with the links: a model it reads (glTF; navbake3d's scene loader takes no OBJ or STL), or the input scene instanced.
			if ext := strings.ToLower(filepath.Ext(inPath)); !isModel || ext == ".glb" || ext == ".gltf" {
				scene := filepath.Join(outDir, stem+".navlinks.scene.yaml")
				opt.Level, opt.LevelIsScene = relativeRef(scene, inPath), !isModel
				if slices.Contains(engines, "nsgo") && assetRoot == "" {
					ref := climesh.SceneRef
					if !isModel {
						ref = climesh.SceneInstanceRef
					}
					if opt.Level, err = ref(scene, inPath); err != nil {
						return err
					}
				}
			}
			for _, e := range engines {
				files, err := navlinks.EngineFiles(set, opt, e)
				if err != nil {
					return err
				}
				for _, f := range files {
					p := filepath.Join(outDir, f.Name)
					if err := mediaexr.WriteFile(p, f.Data); err != nil {
						return err
					}
					rep.Written = append(rep.Written, p)
					if e == "unity" {
						unityFiles = append(unityFiles, f.Name)
					}
				}
			}
		}
		if unity.File != "" {
			if err := unity.Pack(outDir, unityFiles); err != nil {
				return fmt.Errorf("navlink: %w", err)
			}
			rep.UnityPackage = unity.File
		}
		if writeScene {
			raw, err := os.ReadFile(inPath)
			if err != nil {
				return err
			}
			doc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: inPath})
			if err != nil {
				return fmt.Errorf("parse scene %s: %w", inPath, err)
			}
			if err := navlinks.Apply(doc, set, snapRadius); err != nil {
				return clicore.Usagef("%v", strings.TrimPrefix(err.Error(), "navlink: "))
			}
			encoded, err := navlinks.Encode(doc, len(set.Links))
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(inPath, encoded); err != nil {
				return err
			}
			rep.Written = append(rep.Written, inPath)
		}

		rep.Links = len(set.Links)
		rep.Stats = set.Stats
		rep.NavLinks = set

		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "navlink: %d links (%d jump-gap, %d drop-down, %d vault, %d climb-up) from %d walkable cells (%d ledges)\n",
				set.Stats.TotalLinks, set.Stats.JumpGap, set.Stats.DropDown, set.Stats.Vault, set.Stats.ClimbUp,
				set.Stats.WalkableCells, set.Stats.LedgeCells)
			if outPath != "" {
				fmt.Fprintf(w, "wrote %s\n", outPath)
			}
			if debugMeshPath != "" {
				fmt.Fprintf(w, "wrote %s\n", debugMeshPath)
			}
			for _, p := range rep.Written {
				fmt.Fprintf(w, "wrote %s\n", p)
			}
			if rep.UnityPackage != "" {
				fmt.Fprintf(w, "wrote %s\n", rep.UnityPackage)
			}
		})
	}
}
