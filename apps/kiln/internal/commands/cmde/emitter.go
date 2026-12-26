package cmde

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/particleexport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

// emitterCommand generates engine-neutral game particle emitter definitions and optional baked preview GLB meshes.
var EmitterCommand = &clikit.Command{
	Name:    "emitter",
	Summary: "Generate game particle emitter definitions, baked preview VFX meshes and Godot, Unity and NSGo Game particle systems",
	Define:  defineEmitter,
}

type emitterCLIResult struct {
	clikit.Result
	File            string                        `json:"file"`
	Bytes           int                           `json:"bytes"`
	MeshFile        string                        `json:"meshFile,omitempty"`
	MeshBytes       int                           `json:"meshBytes,omitempty"`
	Preset          string                        `json:"preset"`
	Name            string                        `json:"name"`
	Shape           string                        `json:"shape"`
	BlendMode       string                        `json:"blendMode"`
	Alignment       string                        `json:"alignment"`
	SnapshotTime    float64                       `json:"snapshotTime"`
	ActiveParticles int                           `json:"activeParticles"`
	Bounds          scenevfx.EmitterBounds        `json:"bounds"`
	Preview         *scenevfx.EmitterPreviewStats `json:"preview,omitempty"`
	// Engines are the engine files -engine wrote beside -o and, per engine, what it approximates or leaves out.
	Engines []emitterEngineReport `json:"engines,omitempty"`
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
}

type emitterEngineReport struct {
	Engine string   `json:"engine"`
	Files  []string `json:"files"`
	Notes  []string `json:"notes,omitempty"`
}

func defineEmitter(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		preset   string
		name     string
		shape    string
		simTime  float64
		count    int
		rate     float64
		lifetime float64
		speed    float64
		gravity  float64
		spread   float64
		scale    float64
		seed     int64
		out      string
		meshOut  string
		engines  string
		unity    clikit.UnityPackage
		asJSON   bool
	)

	fs.StringVar(&preset, "style", scenevfx.DefaultEmitterPreset,
		fmt.Sprintf("VFX emitter `style`: %s", strings.Join(scenevfx.EmitterPresets(), ", ")))
	fs.StringVar(&name, "name", "", "emitter definition and preview node `name` (defaults to emitter_<style>)")
	fs.StringVar(&shape, "shape", "",
		fmt.Sprintf("optional emitter `shape` override: %s", strings.Join(scenevfx.EmitterShapes(), ", ")))
	fs.Float64Var(&simTime, "time", 0, "snapshot simulation time in `seconds` (>= 0; defaults to style-calibrated peak time)")
	fs.IntVar(&count, "count", 0, "maximum live particle `count` (> 0; 0 uses style default)")
	fs.Float64Var(&rate, "rate", 0, "continuous emission `rate` in particles/sec (>= 0; defaults to style rate)")
	fs.Float64Var(&lifetime, "lifetime", 0, "mean particle `lifetime` in seconds (> 0; 0 uses style default)")
	fs.Float64Var(&speed, "speed", 0, "mean initial launch `speed` in metres/sec (>= 0; defaults to style speed)")
	fs.Float64Var(&gravity, "gravity", 0, "vertical `gravity` acceleration in m/s^2 (negative falls, positive rises; defaults to style gravity)")
	fs.Float64Var(&spread, "spread", 0, "emission cone `spread` angle in degrees in [0, 360] (defaults to style spread)")
	fs.Float64Var(&scale, "scale", scenevfx.DefaultEmitterScale, "spatial and particle size `scale` multiplier (> 0)")
	fs.Int64Var(&seed, "seed", scenevfx.DefaultEmitterSeed, "deterministic integer PRNG `seed`")
	fs.StringVar(&out, "o", "", "output engine-neutral particle emitter `.json` file (required)")
	fs.StringVar(&meshOut, "mesh", "", "optional output baked particle cloud preview `.glb` file")
	fs.StringVar(&engines, "engine", "", "comma-separated `engines` to write the emitter for beside -o: godot (<stem>.particles.tscn, a GPUParticles3D with its ParticleProcessMaterial), unity (<stem>.particles.unity.json and the editor script <stem>.particles.unity.cs, which builds a ParticleSystem prefab) or nsgo (<stem>.particles3d.yaml, NSGo Game's particles3d file)")
	unity.Define(fs, "-engine unity: also pack the Unity settings and editor script into this .unitypackage `file`", "-unitypackage: project `folder` the assets go in (default Assets/Kiln/<-o file name>)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("emitter takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("emitter needs -o <emitter.json>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".json") {
			return clikit.Usagef("-o must end in .json, got %q", out)
		}
		if meshOut != "" && !strings.EqualFold(filepath.Ext(meshOut), ".glb") {
			return clikit.Usagef("-mesh must end in .glb, got %q", meshOut)
		}

		if v := strings.ToLower(strings.TrimSpace(preset)); v != "" && !slices.Contains(scenevfx.EmitterPresets(), v) {
			return clikit.Usagef("-style %q: want %s", preset, strings.Join(scenevfx.EmitterPresets(), ", "))
		}
		if v := strings.ToLower(strings.TrimSpace(shape)); v != "" && !slices.Contains(scenevfx.EmitterShapes(), v) {
			return clikit.Usagef("-shape %q: want %s", shape, strings.Join(scenevfx.EmitterShapes(), ", "))
		}

		var engineList []string
		for _, e := range strings.Split(engines, ",") {
			e = strings.ToLower(strings.TrimSpace(e))
			if e == "" {
				continue
			}
			if !slices.Contains(particleexport.Engines, e) {
				return clikit.Usagef("-engine %q: want %s", e, strings.Join(particleexport.Engines, ", "))
			}
			if !slices.Contains(engineList, e) {
				engineList = append(engineList, e)
			}
		}
		stem := strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
		if err := unity.Check(slices.Contains(engineList, "unity"), "-engine unity", "Assets/Kiln/"+stem); err != nil {
			return err
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		spec := scenevfx.EmitterSpec{
			Preset: preset,
			Name:   name,
			Shape:  shape,
			Scale:  scale,
			Seed:   seed,
		}
		if set["time"] {
			v := simTime
			spec.Time = &v
		}
		if set["count"] {
			if count <= 0 {
				return clikit.Usagef("-count must be > 0, got %d", count)
			}
			spec.Count = count
		}
		if set["rate"] {
			v := rate
			spec.Rate = &v
		}
		if set["lifetime"] {
			if lifetime <= 0 {
				return clikit.Usagef("-lifetime must be > 0, got %v", lifetime)
			}
			spec.Lifetime = lifetime
		}
		if set["speed"] {
			v := speed
			spec.Speed = &v
		}
		if set["gravity"] {
			v := gravity
			spec.Gravity = &v
		}
		if set["spread"] {
			v := spread
			spec.Spread = &v
		}

		emRes, err := scenevfx.BuildEmitter(spec)
		if err != nil {
			return err
		}

		jsonBytes, err := json.MarshalIndent(emRes.Definition, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal emitter json: %w", err)
		}
		jsonBytes = append(jsonBytes, '\n')

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, jsonBytes); err != nil {
			return err
		}

		var (
			meshBytes    int
			previewStats *scenevfx.EmitterPreviewStats
		)
		if meshOut != "" {
			previewScene, stats, err := scenevfx.BuildEmitterPreviewMesh(emRes)
			if err != nil {
				return err
			}
			glbBytes, _, err := sceneexportglb.ExportGLB(previewScene.Built, nil)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(meshOut), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(meshOut, glbBytes); err != nil {
				return err
			}
			meshBytes = len(glbBytes)
			s := stats
			previewStats = &s
		}

		def := emRes.Definition
		var reports []emitterEngineReport
		var unityFiles []string
		if len(engineList) > 0 {
			eff := emitterEffect(def)
			for _, e := range engineList {
				files, notes, err := particleexport.Files(eff, stem, e)
				if err != nil {
					return err
				}
				r := emitterEngineReport{Engine: e, Files: []string{}, Notes: notes}
				for _, f := range files {
					p := filepath.Join(filepath.Dir(out), f.Name)
					if err := mediaexr.WriteFile(p, f.Data); err != nil {
						return err
					}
					r.Files = append(r.Files, p)
					if e == "unity" {
						unityFiles = append(unityFiles, f.Name)
					}
				}
				reports = append(reports, r)
			}
		}
		if unity.File != "" {
			if err := unity.Pack(filepath.Dir(out), unityFiles); err != nil {
				return fmt.Errorf("emitter: %w", err)
			}
		}
		doc := emitterCLIResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "emitter",
				Diagnostics: []diag.Diagnostic{},
			},
			File:            out,
			Bytes:           len(jsonBytes),
			MeshFile:        meshOut,
			MeshBytes:       meshBytes,
			Preset:          def.Preset,
			Name:            def.Name,
			Shape:           def.Shape.Type,
			BlendMode:       def.BlendMode,
			Alignment:       def.Alignment,
			SnapshotTime:    def.SnapshotTime,
			ActiveParticles: def.ActiveParticles,
			Bounds:          def.Bounds,
			Preview:         previewStats,
			Engines:         reports,
			UnityPackage:    unity.File,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			if meshOut != "" && previewStats != nil {
				fmt.Fprintf(w, "generated %s emitter (%s, %d active particles at t=%.3fs) -> %s (%d bytes) + preview %s (%d tris, %d bytes)\n",
					def.Preset, def.Shape.Type, def.ActiveParticles, def.SnapshotTime, out, len(jsonBytes), meshOut, previewStats.Triangles, meshBytes)
			} else {
				fmt.Fprintf(w, "generated %s emitter (%s, %d active particles at t=%.3fs) -> %s (%d bytes)\n",
					def.Preset, def.Shape.Type, def.ActiveParticles, def.SnapshotTime, out, len(jsonBytes))
			}
			for _, r := range reports {
				fmt.Fprintf(w, "%s: %s\n", r.Engine, strings.Join(r.Files, ", "))
				for _, n := range r.Notes {
					fmt.Fprintf(w, "  note: %s\n", n)
				}
			}
			if doc.UnityPackage != "" {
				fmt.Fprintf(w, "unitypackage: %s\n", doc.UnityPackage)
			}
		})
	}
}
