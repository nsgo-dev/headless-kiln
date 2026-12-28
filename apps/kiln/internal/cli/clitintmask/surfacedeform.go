package clitintmask

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/surface/scenesurfacedeform"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var SurfacedeformCommand = &cliassemble2.Command{
	Name:    "surfacedeform",
	Args:    "<mesh" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Blender-style Surface Deform: bind a mesh to a target surface at rest and follow the target's deformation, as moved geometry, same-named morph targets for each of the target's, or per-frame morph targets for a target clip",
	Define:  defineSurfaceDeform,
}

type SurfaceDeformResult struct {
	clicore.JSONResult
	Input          string  `json:"input"`
	Target         string  `json:"target"`
	TargetDeformed string  `json:"targetDeformed,omitempty"`
	Clip           string  `json:"clip,omitempty"`
	Mode           string  `json:"mode"`
	Falloff        float64 `json:"falloff"`
	Strength       float64 `json:"strength"`
	BindMaxDist    float64 `json:"bindMaxDist"`
	File           string  `json:"file,omitempty"`
	Bytes          int     `json:"bytes,omitempty"`
	scenesurfacedeform.SurfaceDeformReport
}

func defineSurfaceDeform(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		targetPath  string
		deformPath  string
		morphs      bool
		clip        string
		fps         int
		falloff     float64
		strength    float64
		bindMaxDist float64
		out         string
		asJSON      bool
	)
	fs.StringVar(&targetPath, "target", "", "target mesh `file` in its rest state ("+clicore.ModelArgExts+" or *.scene.yaml), required")
	fs.StringVar(&deformPath, "target-deformed", "", "deformed target `file` with the rest target's parts and vertex counts; the mesh's geometry follows it")
	fs.BoolVar(&morphs, "morphs", false, "write a same-named morph target onto the mesh for every morph target of the target")
	fs.StringVar(&clip, "clip", "", "embedded glTF `clip` of the target, a name or 0-based index, to bake into one morph target per frame and a same-named clip playing them")
	fs.IntVar(&fps, "fps", 30, "sampling `rate` in frames per second for -clip")
	fs.Float64Var(&falloff, "falloff", scenesurfacedeform.DefaultSurfaceDeformFalloff, "interpolation falloff `power`: higher binds each vertex more tightly to its nearest faces (> 0)")
	fs.Float64Var(&strength, "strength", 1, "displacement `factor`: 0 keeps the mesh, 1 follows the target")
	fs.Float64Var(&bindMaxDist, "bind-max-dist", 0, "leave vertices farther than this many `metres` from the target unbound and unmoved (0 binds all)")
	fs.StringVar(&out, "o", "", "output GLB `file` (default out/<name>-surfacedeform.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("surfacedeform takes one mesh file, got %d arguments", len(args))
		}
		inPath := args[0]
		targetPath = strings.TrimSpace(targetPath)
		if targetPath == "" {
			return clicore.Usagef("surfacedeform needs -target <rest target>")
		}
		modes := 0
		mode := ""
		if deformPath != "" {
			modes++
			mode = "deformed"
		}
		if morphs {
			modes++
			mode = "morphs"
		}
		if clip != "" {
			modes++
			mode = "clip"
		}
		if modes != 1 {
			return clicore.Usagef("choose exactly one of -target-deformed, -morphs or -clip")
		}
		if math.IsNaN(falloff) || math.IsInf(falloff, 0) || falloff <= 0 {
			return clicore.Usagef("-falloff must be finite and > 0, got %v", falloff)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) {
			return clicore.Usagef("-strength must be finite, got %v", strength)
		}
		if math.IsNaN(bindMaxDist) || math.IsInf(bindMaxDist, 0) || bindMaxDist < 0 {
			return clicore.Usagef("-bind-max-dist must be finite and >= 0, got %v", bindMaxDist)
		}
		if fps <= 0 {
			return clicore.Usagef("-fps must be positive, got %d", fps)
		}
		if out == "" {
			stem := clicore.SanitizeFilePart(strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath)))
			out = filepath.Join("out", stem+"-surfacedeform.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		doc := SurfaceDeformResult{
			JSONResult:     clicore.JSONResult{Version: clicore.JsonVersion, Command: "surfacedeform"},
			Input:          inPath,
			Target:         targetPath,
			TargetDeformed: deformPath,
			Clip:           clip,
			Mode:           mode,
			Falloff:        falloff,
			Strength:       strength,
			BindMaxDist:    bindMaxDist,
		}

		load := func(path, what string) (*scenemodel.Built, bool, error) {
			sc, ds, err := climesh.LoadMeshInput(path)
			if err != nil && sc == nil {
				return nil, false, fmt.Errorf("%s %s: %w", what, path, err)
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return nil, false, nil
			}
			return sc.Built, true, nil
		}
		bound, ok, err := load(inPath, "mesh")
		if err != nil || !ok {
			if err != nil {
				return err
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		target, ok, err := load(targetPath, "-target")
		if err != nil || !ok {
			if err != nil {
				return err
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		var deformed *scenemodel.Built
		if deformPath != "" {
			deformed, ok, err = load(deformPath, "-target-deformed")
			if err != nil || !ok {
				if err != nil {
					return err
				}
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		rep, err := scenesurfacedeform.SurfaceDeform(bound, target, scenesurfacedeform.SurfaceDeformOptions{
			Falloff:     falloff,
			Strength:    strength,
			BindMaxDist: bindMaxDist,
			Deformed:    deformed,
			Morphs:      morphs,
			Clip:        clip,
			FPS:         fps,
		})
		if err != nil {
			return err
		}
		doc.SurfaceDeformReport = rep

		var anims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(bound, 30)
		for _, mc := range clips {
			anims = append(anims, mc.Animation)
		}
		if rep.Animation != nil {
			anims = append(anims, *rep.Animation)
		}
		sceneface.PadMorphWeightChannels(bound, anims)
		outBytes, _, err := sceneexportglb.ExportGLB(bound, anims)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s, bound %d/%d, unbound %d, max displacement %.6g m, %d morph targets, %d bytes)\n",
				out, mode, rep.BoundVertices, rep.Vertices, rep.UnboundVertices, rep.MaxDisplacement, len(rep.Morphs), doc.Bytes)
			for _, w := range rep.Warnings {
				fmt.Fprintf(a.Stdout, "warning: %s\n", w)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
