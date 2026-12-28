package clipose

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var NavcollideCommand = &cliassemble2.Command{
	Name:    "navcollide",
	Args:    "<level.scene.yaml|model" + clicore.ModelArgExts + ">",
	Summary: "Merge a level's static geometry into one simplified collision trimesh for physics and navmesh baking; for one model's colliders use kiln collision, and for the walkable mesh itself kiln navmesh",
	Define:  defineNavcollide,
}

type NavcollideResult struct {
	clicore.JSONResult
	authormeshdecimate.NavCollideReport
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	// Scene is the scene file -write-scene rewrote, and Object the id of the collision object in it.
	Scene  string `json:"scene,omitempty"`
	Object string `json:"object,omitempty"`
}

func defineNavcollide(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	opts := authormeshdecimate.DefaultNavCollideOptions()
	var (
		outPath    string
		writeScene bool
		assetRoot  string
		jsonOut    bool
	)
	fs.Float64Var(&opts.AgentRadius, "agent-radius", opts.AgentRadius, "agent radius in `metres`; -close-gaps bridges gaps narrower than twice it")
	fs.Float64Var(&opts.AgentHeight, "agent-height", opts.AgentHeight, "agent height in `metres`; no gap is bridged under less headroom")
	fs.Float64Var(&opts.MaxStep, "max-step", opts.MaxStep, "tallest step in `metres` an agent climbs; no gap is bridged where a surface already lies within it")
	fs.Float64Var(&opts.MaxSlopeDeg, "max-slope", opts.MaxSlopeDeg, "steepest walkable slope in `degrees` from up")
	fs.Float64Var(&opts.DropSmallerThan, "drop-smaller-than", opts.DropSmallerThan, "drop every connected piece whose bounds are under this many `metres` on all three axes (0 keeps all)")
	fs.Float64Var(&opts.MaxError, "max-error", opts.MaxError, "how far in `metres` simplification may move walkable surfaces; the rest may move twice as far")
	fs.BoolVar(&opts.CloseGaps, "close-gaps", false, "bridge gaps in the walkable floor narrower than 2 x -agent-radius")
	fs.StringVar(&outPath, "o", "", "output .glb `path` (default <input>.collision.glb beside the input)")
	fs.BoolVar(&writeScene, "write-scene", false, "add the collision mesh to the scene as one invisible object with a static body3d and a trimesh collider3d, replacing the one an earlier run added")
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("expected one scene or model path, got %d", len(args))
		}
		if err := authormeshdecimate.NormalizeNavCollideOptions(opts); err != nil {
			return clicore.Usagef("%v", strings.TrimPrefix(err.Error(), "navcollide: "))
		}
		inPath := args[0]
		isModel := clicore.IsMeshModel(inPath)
		switch {
		case isModel && writeScene:
			return clicore.Usagef("-write-scene needs a scene")
		case isModel && assetRoot != "":
			return clicore.Usagef("-asset-root needs a scene")
		}
		if outPath == "" {
			base := strings.TrimSuffix(inPath, filepath.Ext(inPath))
			base = strings.TrimSuffix(base, ".scene")
			outPath = base + ".collision.glb"
		} else if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clicore.Usagef("-o expects a .glb path, got %q", outPath)
		}
		root := filepath.Dir(inPath)
		if assetRoot != "" {
			root = assetRoot
		}
		modelRef := ""
		if writeScene {
			rel, err := clicore.RelInside(root, outPath)
			if err != nil {
				return clicore.Usagef("-o %q must be inside the scene's project directory %q so the scene can load it", outPath, root)
			}
			modelRef = rel
		}

		rep := NavcollideResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "navcollide"},
			Input:      inPath,
		}
		var (
			raw []byte
			doc *sceneformat.SceneDoc
		)
		if writeScene {
			var err error
			if raw, err = os.ReadFile(inPath); err != nil {
				return err
			}
			if doc, err = sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: inPath}); err != nil {
				return fmt.Errorf("parse scene %s: %w", inPath, err)
			}
		}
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

		built, err := authormeshdecimate.BuildNavCollide(sc, authormeshdecimate.NavCollideSkips(sc.Doc), opts)
		if err != nil {
			return err
		}
		rep.NavCollideReport = built
		data, err := authormeshdecimate.EncodeNavCollideGLB(built.Mesh)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(outPath, data); err != nil {
			return err
		}
		rep.Output = outPath

		if writeScene {
			id, err := authormeshdecimate.ApplyNavCollide(doc, modelRef)
			if err != nil {
				return clicore.Usagef("%v", strings.TrimPrefix(err.Error(), "navcollide: "))
			}
			encoded, err := sceneformat.Encode(doc)
			if err != nil {
				return fmt.Errorf("encode scene: %w", err)
			}
			if _, err := sceneformat.ParseWith(encoded, sceneformat.ParseOptions{File: inPath}); err != nil {
				return fmt.Errorf("navcollide: the rewritten scene does not validate: %w", err)
			}
			if err := mediaexr.WriteFile(inPath, encoded); err != nil {
				return err
			}
			// The scene must load in NSGo Game and build the collider from the written model; otherwise the original file comes back.
			if err := checkNavcollideScene(inPath, assetRoot, id, built.TrianglesAfter); err != nil {
				if rerr := mediaexr.WriteFile(inPath, raw); rerr != nil {
					return fmt.Errorf("%w; restoring the scene failed: %v", err, rerr)
				}
				return err
			}
			rep.Scene, rep.Object = inPath, id
		}

		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "%d objects, %d skipped: %d -> %d triangles, walkable %.2f -> %.2f m2\n", rep.Objects, len(rep.Skipped), rep.TrianglesBefore, rep.TrianglesAfter, rep.WalkableAreaBefore, rep.WalkableAreaAfter)
			if rep.PiecesDropped > 0 {
				fmt.Fprintf(w, "dropped %d pieces (%d triangles)\n", rep.PiecesDropped, rep.TrianglesDropped)
			}
			if rep.GapArea > 0 {
				fmt.Fprintf(w, "bridged %.2f m2 of gaps\n", rep.GapArea)
			}
			for _, p := range []string{rep.Output, rep.Scene} {
				if p != "" {
					fmt.Fprintf(w, "wrote %s\n", p)
				}
			}
		})
	}
}

// checkNavcollideScene loads the rewritten scene and builds its physics, which must hold a trimesh collider for object with tris triangles.
func checkNavcollideScene(path, assetRoot, object string, tris int) error {
	sc, ds, err := climesh.LoadProjectScene(path, "", assetRoot)
	if err == nil && diag.HasErrors(ds) {
		for _, d := range ds {
			if d.Severity == diag.Error {
				err = fmt.Errorf("%s", d.Message)
				break
			}
		}
	}
	if err == nil && (sc == nil || sc.Built == nil) {
		err = fmt.Errorf("nothing was built")
	}
	if err != nil {
		return fmt.Errorf("navcollide: the rewritten scene does not load: %w", err)
	}
	phys, err := scenemodel.BuildPhysics(sc.Built, nil, nil)
	if err != nil {
		return fmt.Errorf("navcollide: the rewritten scene does not build its physics: %w", err)
	}
	tm := phys.TriMeshes[object]
	if tm == nil || len(tm.Triangles) == 0 {
		return fmt.Errorf("navcollide: the rewritten scene has no trimesh collider for %q", object)
	}
	if len(tm.Triangles) > tris {
		return fmt.Errorf("navcollide: the collider of %q has %d triangles, the model %d", object, len(tm.Triangles), tris)
	}
	return nil
}
