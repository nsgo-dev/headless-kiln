package cliuv

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

var HlodCommand = &cliassemble2.Command{
	Name:    "hlod",
	Args:    "<level.scene.yaml>",
	Summary: "Cluster a level's static props per grid cell into one proxy mesh with one atlas material each, drawn at a distance in their place",
	Define:  defineHLOD,
}

type HlodResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	OutDir string `json:"outDir,omitempty"`
	// Scene is the scene file -write-scene rewrote.
	Scene string `json:"scene,omitempty"`
	// FOV is the vertical field of view, in degrees, the switch distances assume.
	FOV     float64                     `json:"fov"`
	Cells   []sceneperf.HLODProxyReport `json:"cells"`
	Skipped []sceneperf.HLODSkip        `json:"skipped"`
}

func defineHLOD(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		cellSize   float64
		levels     int
		modeFlag   string
		texSize    int
		screen     float64
		maxTris    int
		outDir     string
		writeScene bool
		asJSON     bool
	)
	fs.Float64Var(&cellSize, "cell", 64, "edge in `metres` of the XZ grid cells level 1 clusters by; each object falls in the cell of its bounds centre")
	fs.IntVar(&levels, "levels", 1, "HLOD `levels`: 1, or 2 to also cluster the level 1 proxies of each 2x2 block of cells")
	fs.StringVar(&modeFlag, "mode", string(sceneperf.HLODMerge), "proxy `mode`: merge joins the cell's objects, decimates them to -max-tris and rebakes their materials into one atlas; remesh voxel-remeshes them as one surface, unwraps it and bakes colour and normals from them")
	fs.IntVar(&texSize, "tex-size", 2048, fmt.Sprintf("width and height in `pixels` of each proxy's textures, a power of two from 64 to %d", scenecore3.MaxTextureSize))
	fs.Float64Var(&screen, "screen", 0.05, "screen-height `fraction` a proxy's bounding sphere covers where it replaces its objects, for the first perspective camera's field of view or 60 degrees")
	fs.IntVar(&maxTris, "max-tris", 0, "triangle `budget` of each proxy (0 keeps merge mode's joined triangles and remesh mode's extraction)")
	fs.StringVar(&outDir, "o", "", "output `directory` for the proxy .glb files (default out/<name>-hlod)")
	fs.BoolVar(&writeScene, "write-scene", false, "add to the scene one object per proxy drawing its .glb, and give each object it replaces the visibility range that hands it over, replacing what an earlier run wrote")
	visibleFrom := climesh.DefineVisibleFrom(fs, "from each proxy the triangles")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("hlod takes one scene file, got %d arguments", len(args))
		}
		mode, err := sceneperf.ParseHLODMode(modeFlag)
		switch {
		case err != nil:
			return clicore.Usagef("-mode: %v", err)
		case !(cellSize > 0) || math.IsInf(cellSize, 0):
			return clicore.Usagef("-cell must be positive and finite, got %v", cellSize)
		case levels != 1 && levels != 2:
			return clicore.Usagef("-levels must be 1 or 2, got %d", levels)
		case !scenecore5.IsValidBakeSize(texSize):
			return clicore.Usagef("-tex-size must be a power of two between 64 and %d, got %d", scenecore3.MaxTextureSize, texSize)
		case !(screen > 0 && screen < 1):
			return clicore.Usagef("-screen must be between 0 and 1, got %v", screen)
		case maxTris < 0:
			return clicore.Usagef("-max-tris must be at least 0, got %d", maxTris)
		}
		if err := visibleFrom.Validate(fs); err != nil {
			return err
		}
		inPath := args[0]
		if clicore.IsMeshModel(inPath) {
			return clicore.Usagef("hlod takes a scene file, not the model %q", inPath)
		}
		if strings.TrimSpace(outDir) == "" {
			outDir = filepath.Join("out", clicore.SceneBase(inPath)+"-hlod")
		}
		sceneDir := filepath.Dir(inPath)
		if writeScene {
			if _, err := clicore.RelInside(sceneDir, outDir); err != nil {
				return clicore.Usagef("-o %q must be inside the scene's directory %q so the scene can draw its proxies", outDir, sceneDir)
			}
		}

		rep := HlodResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "hlod"},
			Input:      inPath,
			Cells:      []sceneperf.HLODProxyReport{},
			Skipped:    []sceneperf.HLODSkip{},
		}
		var doc *sceneformat.SceneDoc
		if writeScene {
			raw, err := os.ReadFile(inPath)
			if err != nil {
				return err
			}
			if doc, err = sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: inPath}); err != nil {
				return fmt.Errorf("parse scene %s: %w", inPath, err)
			}
		}
		sc, ds, err := climesh.LoadProjectScene(inPath, "", "")
		rep.Diagnostics = append(rep.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			if err != nil && !diag.HasErrors(ds) {
				return err
			}
			return a.Finish(asJSON, &rep, &rep.JSONResult)
		}

		visible, err := visibleFrom.Options(sc)
		if err != nil {
			return err
		}
		res, err := sceneperf.BuildHLOD(sc, sceneperf.HLODOptions{CellSize: cellSize, Levels: levels, Mode: mode, TexSize: texSize, Screen: screen, MaxTris: maxTris, Visible: visible})
		if err != nil {
			return err
		}
		rep.Diagnostics = append(rep.Diagnostics, res.Diagnostics...)
		rep.FOV = res.FOV
		rep.Skipped = append(rep.Skipped, res.Skipped...)

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		refs := map[string]string{}
		for i := range res.Proxies {
			p := &res.Proxies[i]
			path := filepath.Join(outDir, p.Report.ID+".glb")
			data, _, err := sceneexportglb.ExportGLB(p.Built, nil)
			if err != nil {
				return fmt.Errorf("hlod export %s: %w", p.Report.ID, err)
			}
			if err := WriteBytesAtomic(path, data); err != nil {
				return err
			}
			p.Report.File = path
			if writeScene {
				if refs[p.Report.ID], err = clicore.RelInside(sceneDir, path); err != nil {
					return err
				}
			}
			rep.Cells = append(rep.Cells, p.Report)
			rep.Diagnostics = append(rep.Diagnostics, climesh.VisibleDiagnostics(inPath, "proxy "+p.Report.ID, p.Report.Visible)...)
		}
		rep.OutDir = outDir

		if writeScene {
			if err := sceneperf.ApplyHLOD(doc, res, func(id string) string { return refs[id] }); err != nil {
				return clicore.Usagef("%v", strings.TrimPrefix(err.Error(), "hlod: "))
			}
			if err := writeHLODScene(inPath, doc); err != nil {
				return err
			}
			rep.Scene = inPath
		}

		return a.FinishReport(asJSON, &rep, &rep.JSONResult, func(w io.Writer) {
			for _, c := range rep.Cells {
				fmt.Fprintf(w, "%s: %d objects, %d -> %d tris, %d -> %d materials, %d textures at %dpx, from %.1fm\n",
					c.File, len(c.SourceObjects), c.SourceTriangles, c.Triangles, c.SourceMaterials, c.Materials, c.Textures, c.TextureSize, c.Begin)
				if r := c.Visible; r != nil {
					fmt.Fprintf(w, "%s: visible from %d viewpoints, removed %d of %d triangles, %.2f m2\n", c.File, r.Viewpoints, r.RemovedTriangles, r.KeptTriangles+r.RemovedTriangles, r.RemovedArea)
				}
			}
			for _, s := range rep.Skipped {
				fmt.Fprintf(w, "%s: skipped (%s)\n", s.Object, s.Reason)
			}
			if rep.Scene != "" {
				fmt.Fprintf(w, "wrote %s\n", rep.Scene)
			}
		})
	}
}

// writeHLODScene encodes doc and replaces the scene at path with it once NSGo Game has loaded the encoded scene, beside path so its models resolve, without errors.
func writeHLODScene(path string, doc *sceneformat.SceneDoc) error {
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return fmt.Errorf("encode scene: %w", err)
	}
	check := filepath.Join(filepath.Dir(path), ".hlod-check-"+filepath.Base(path))
	if err := WriteBytesAtomic(check, encoded); err != nil {
		return err
	}
	sc, ds, err := sceneclothedit1.Load(check, scenecore2.LoadOptions{})
	_ = os.Remove(check)
	if err == nil && (sc == nil || sc.Built == nil) {
		err = fmt.Errorf("built nothing")
	}
	if err == nil && diag.HasErrors(ds) {
		for _, d := range ds {
			if d.Severity == diag.Error {
				err = fmt.Errorf("%s", d.Message)
				break
			}
		}
	}
	if err != nil {
		return fmt.Errorf("hlod: the rewritten scene does not load: %w", err)
	}
	return WriteBytesAtomic(path, encoded)
}
