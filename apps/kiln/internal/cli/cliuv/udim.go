package cliuv

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var UdimCommand = &cliassemble2.Command{
	Name:    "udim",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Pack multi-tile UDIM UV layouts (1001..100N) by material or island area, audit UDIM integer boundary crossings, collapse a single tile or split multi-UDIM geometry into per-tile meshes",
	Define:  defineUDIM,
}

type UdimResult struct {
	clicore.JSONResult
	Input    string                       `json:"input"`
	File     string                       `json:"file,omitempty"`
	Format   string                       `json:"format,omitempty"`
	Bytes    int                          `json:"bytes,omitempty"`
	Pack     *authoruv.UDIMPackReport     `json:"pack,omitempty"`
	Audit    *authoruv.UDIMAuditReport    `json:"audit,omitempty"`
	Split    *authoruv.UDIMSplitReport    `json:"split,omitempty"`
	Collapse *authoruv.UDIMCollapseReport `json:"collapse,omitempty"`
}

func defineUDIM(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		packFlag     bool
		splitByStr   string
		maxTiles     int
		margin       float64
		equalizeTD   bool
		auditFlag    bool
		splitMeshes  bool
		collapseTile int
		out          string
		asJSON       bool
	)
	fs.BoolVar(&packFlag, "pack", false, "auto-assign and pack TEXCOORD_0 UV islands into UDIM tiles (1001..100N)")
	fs.StringVar(&splitByStr, "split-by", string(authoruv.UDIMSplitAuto), "island grouping `mode` for -pack: material, island or auto")
	fs.IntVar(&maxTiles, "max-tiles", authoruv.DefaultUDIMMaxTiles, "maximum number of UDIM `tiles` (1-100) for -pack")
	fs.Float64Var(&margin, "margin", authoruv.DefaultUDIMMargin, "UV-space `margin` in [0, 0.25) between packed islands and UDIM tile borders")
	fs.BoolVar(&equalizeTD, "equalize-td", false, "equalize texel density across all UDIM tiles during -pack")
	fs.BoolVar(&auditFlag, "audit", false, "audit TEXCOORD_0 UVs for UDIM tile occupancy, coverage and integer boundary crossings (exits non-zero when crossings exist)")
	fs.BoolVar(&splitMeshes, "split-meshes", false, "split multi-UDIM geometry into one mesh and material per UDIM tile with UVs normalized to [0,1]^2")
	fs.IntVar(&collapseTile, "collapse-tile", 0, "extract a single UDIM `tile` (e.g. 1001, 1002) and normalize its UVs back into [0,1]^2")
	fs.StringVar(&out, "o", "", "output GLB `file` when modifying geometry or UVs (default out/<name>-udim.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("udim takes one model or scene file, got %d arguments", len(args))
		}
		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		splitBy, err := authoruv.ParseUDIMSplitMode(splitByStr)
		if err != nil {
			return clicore.Usagef("-split-by: %v", err)
		}
		if maxTiles < 1 || maxTiles > 100 {
			return clicore.Usagef("-max-tiles must be between 1 and 100, got %d", maxTiles)
		}
		if math.IsNaN(margin) || math.IsInf(margin, 0) || margin < 0 || margin >= 0.25 {
			return clicore.Usagef("-margin must be in [0, 0.25), got %v", margin)
		}
		collapseSet := visited["collapse-tile"] || collapseTile != 0
		if collapseSet {
			if _, _, ok := authoruv.UDIMTileCoords(collapseTile); !ok {
				return clicore.Usagef("-collapse-tile must be a valid UDIM tile >= 1001, got %d", collapseTile)
			}
		}
		if splitMeshes && collapseSet {
			return clicore.Usagef("-split-meshes and -collapse-tile cannot be used together")
		}

		// Default to -audit when no operation flag is specified.
		if !packFlag && !auditFlag && !splitMeshes && !collapseSet {
			auditFlag = true
		}

		modifying := packFlag || splitMeshes || collapseSet
		inputPath := args[0]
		if modifying {
			if out == "" {
				out = filepath.Join("out", clicore.SceneBase(inputPath)+"-udim.glb")
			}
			if strings.ToLower(filepath.Ext(out)) != ".glb" {
				return clicore.Usagef("-o must end in .glb, got %q", out)
			}
		} else if out != "" {
			return clicore.Usagef("-o requires -pack, -split-meshes or -collapse-tile")
		}

		sc, ds, err := climesh.LoadMeshInput(inputPath)
		if err != nil && sc == nil {
			return err
		}
		doc := UdimResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "udim", Diagnostics: ds},
			Input:      inputPath,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		built := sc.Built
		if packFlag {
			packRep, err := authoruv.PackBuiltUDIMLayout(built, authoruv.UDIMPackOptions{
				SplitBy:    splitBy,
				MaxTiles:   maxTiles,
				Margin:     margin,
				EqualizeTD: equalizeTD,
			})
			if err != nil {
				return err
			}
			doc.Pack = &packRep
		}

		if auditFlag {
			auditRep, err := authoruv.AuditBuiltUDIM(built)
			if err != nil {
				return err
			}
			doc.Audit = &auditRep
			if !auditRep.Passed {
				doc.Error = fmt.Sprintf("UDIM audit failed: %d crossing triangle(s), %d out-of-range triangle(s)",
					auditRep.CrossingTriangles, auditRep.OutOfRangeTriangles)
			}
		}

		if collapseSet {
			collapsed, cRep, err := authoruv.CollapseBuiltUDIMTile(built, collapseTile)
			if err != nil {
				return err
			}
			built = collapsed
			doc.Collapse = &cRep
		} else if splitMeshes {
			splitBuilt, sRep, err := authoruv.SplitBuiltUDIMMeshes(built)
			if err != nil {
				return err
			}
			built = splitBuilt
			doc.Split = &sRep
		}

		if modifying {
			var modelAnims []scenemodel.GLBAnimation
			if !splitMeshes && !collapseSet {
				modelClips, _ := scenefbx.ModelClips(built, 30)
				for _, mc := range modelClips {
					modelAnims = append(modelAnims, mc.Animation)
				}
			}
			glbBytes, _, err := sceneexportglb.ExportGLB(built, modelAnims)
			if err != nil {
				return fmt.Errorf("udim export: %w", err)
			}
			if err := WriteBytesAtomic(out, glbBytes); err != nil {
				return err
			}
			doc.File = out
			doc.Format = "glb"
			doc.Bytes = len(glbBytes)
		}

		if !asJSON {
			if doc.File != "" {
				fmt.Fprintln(a.Stdout, doc.File)
			}
			if doc.Pack != nil {
				fmt.Fprintf(a.Stdout, "udim pack: split-by=%s, tiles=%v, islands=%d, triangles=%d, equalize-td=%v, td=%.1f..%.1f px/m\n",
					doc.Pack.SplitBy, doc.Pack.TileIDs, doc.Pack.TotalIslands, doc.Pack.TotalTriangles,
					doc.Pack.EqualizedTD, doc.Pack.MinTexelDensity, doc.Pack.MaxTexelDensity)
				for _, t := range doc.Pack.Tiles {
					matSuffix := ""
					if t.Material != "" {
						matSuffix = fmt.Sprintf(" material=%s", t.Material)
					}
					fmt.Fprintf(a.Stdout, "  tile %d (%d,%d): islands=%d triangles=%d coverage=%.1f%% td=%.1f px/m%s\n",
						t.Tile, t.TileU, t.TileV, t.Islands, t.Triangles, t.CoveragePct, t.TexelDensity, matSuffix)
				}
			}
			if doc.Audit != nil {
				fmt.Fprintf(a.Stdout, "udim audit: passed=%v, tiles=%v, islands=%d, triangles=%d, crossings=%d, out-of-range=%d\n",
					doc.Audit.Passed, doc.Audit.TileIDs, doc.Audit.TotalIslands, doc.Audit.TotalTriangles,
					doc.Audit.CrossingTriangles, doc.Audit.OutOfRangeTriangles)
				for _, t := range doc.Audit.Tiles {
					fmt.Fprintf(a.Stdout, "  tile %d (%d,%d): islands=%d triangles=%d coverage=%.1f%%\n",
						t.Tile, t.TileU, t.TileV, t.Islands, t.Triangles, t.CoveragePct)
				}
			}
			if doc.Split != nil {
				fmt.Fprintf(a.Stdout, "udim split-meshes: tiles=%v, meshes=%d, triangles=%d\n",
					doc.Split.TileIDs, len(doc.Split.Tiles), doc.Split.TotalTriangles)
			}
			if doc.Collapse != nil {
				fmt.Fprintf(a.Stdout, "udim collapse-tile: tile=%d (%d,%d), triangles=%d, vertices=%d, dropped=%d\n",
					doc.Collapse.Tile, doc.Collapse.TileU, doc.Collapse.TileV,
					doc.Collapse.Triangles, doc.Collapse.Vertices, doc.Collapse.DroppedTriangles)
			}
		}

		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
