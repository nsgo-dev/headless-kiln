package cmdb

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
)

// buildingCommand generates procedural multi-story game buildings or NxM city blocks.
var BuildingCommand = &clikit.Command{
	Name:    "building",
	Summary: "Generate procedural multi-story game buildings or street-aligned city blocks",
	Define:  defineBuilding,
}

type buildingItemOutput struct {
	Col         int            `json:"col"`
	Row         int            `json:"row"`
	Node        string         `json:"node"`
	Style       string         `json:"style"`
	Roof        string         `json:"roof"`
	Floors      int            `json:"floors"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Seed        int64          `json:"seed"`
	Position    [3]float64     `json:"position"`
	File        string         `json:"file,omitempty"`
	Bytes       int            `json:"bytes,omitempty"`
	Meshes      int            `json:"meshes,omitempty"`
	Materials   []string       `json:"materials"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

type buildingResult struct {
	clikit.Result
	Style       string               `json:"style"`
	Roof        string               `json:"roof,omitempty"`
	Floors      int                  `json:"floors,omitempty"`
	Width       float64              `json:"width,omitempty"`
	Depth       float64              `json:"depth,omitempty"`
	FloorHeight float64              `json:"floorHeight,omitempty"`
	Seed        int64                `json:"seed"`
	Block       string               `json:"block,omitempty"`
	Spacing     float64              `json:"spacing,omitempty"`
	File        string               `json:"file,omitempty"`
	OutDir      string               `json:"outDir,omitempty"`
	Bytes       int                  `json:"bytes,omitempty"`
	Meshes      int                  `json:"meshes,omitempty"`
	Materials   []string             `json:"materials,omitempty"`
	Vertices    int                  `json:"vertices,omitempty"`
	Triangles   int                  `json:"triangles,omitempty"`
	Bounds      *scenecore4.Box      `json:"bounds,omitempty"`
	HasTangents bool                 `json:"hasTangents,omitempty"`
	Buildings   []buildingItemOutput `json:"buildings,omitempty"`
}

func parseBlockGrid(raw string) (cols, rows int, enabled bool, err error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "0x0" {
		return 0, 0, false, nil
	}
	cs, rs, ok := strings.Cut(s, "x")
	if !ok {
		return 0, 0, false, fmt.Errorf("-block must be NxM (such as 3x2) or 0x0, got %q", raw)
	}
	c, errC := strconv.Atoi(cs)
	r, errR := strconv.Atoi(rs)
	if errC != nil || errR != nil {
		return 0, 0, false, fmt.Errorf("-block must be NxM with whole numbers, got %q", raw)
	}
	if c == 0 && r == 0 {
		return 0, 0, false, nil
	}
	if c < 1 || r < 1 || c > scenespline.MaxCityBlockGrid || r > scenespline.MaxCityBlockGrid {
		return 0, 0, false, fmt.Errorf("-block dimensions must be between 1 and %d, got %dx%d", scenespline.MaxCityBlockGrid, c, r)
	}
	return c, r, true, nil
}

func defineBuilding(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		style       string
		floors      int
		width       float64
		depth       float64
		floorHeight float64
		roof        string
		seed        int64
		facadeColor string
		trimColor   string
		roofColor   string
		block       string
		spacing     float64
		out         string
		outDir      string
		asJSON      bool
	)
	fs.StringVar(&style, "style", scenespline.DefaultBuildingStyle, "building `style`: medieval, modern, scifi, warehouse, tower, or mixed (with -block); kiln gen mesh warehouse is the full version of warehouse")
	fs.IntVar(&floors, "floors", scenespline.DefaultBuildingFloors, fmt.Sprintf("number of stories `N` (%d-%d)", scenespline.MinBuildingFloors, scenespline.MaxBuildingFloors))
	fs.Float64Var(&width, "width", scenespline.DefaultBuildingWidth, "building footprint width along X in `metres`")
	fs.Float64Var(&depth, "depth", scenespline.DefaultBuildingDepth, "building footprint depth along Z in `metres`")
	fs.Float64Var(&floorHeight, "floor-height", scenespline.DefaultBuildingFloorHeight, "height per story in `metres`")
	fs.StringVar(&roof, "roof", "", "roof `type`: flat, gable, hip, or spire (empty uses the style default)")
	fs.Int64Var(&seed, "seed", scenespline.DefaultBuildingSeed, "deterministic RNG `seed` for facade, lighting, and block variations")
	fs.StringVar(&facadeColor, "facade-color", "", "facade material base sRGB `#rrggbb` color (empty uses style default)")
	fs.StringVar(&trimColor, "trim-color", "", "trim material base sRGB `#rrggbb` color (empty uses style default)")
	fs.StringVar(&roofColor, "roof-color", "", "roof material base sRGB `#rrggbb` color (empty uses style default)")
	fs.StringVar(&block, "block", "0x0", "city block grid `NxM` (e.g. 3x2) of varied seeded buildings; 0x0 generates a single building")
	fs.Float64Var(&spacing, "spacing", scenespline.DefaultBuildingSpacing, "street/alley spacing between buildings in -block mode in `metres`")
	fs.StringVar(&out, "o", "", "output `.glb` file (single building or combined city block)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for individual building .glb files in -block mode")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("building takes no positional arguments, got %d", len(args))
		}

		cols, rows, isBlock, err := parseBlockGrid(block)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if styleNorm == "" {
			styleNorm = scenespline.DefaultBuildingStyle
		}
		isMixed := styleNorm == "mixed"

		baseSpec := scenespline.BuildingSpec{
			Style:       styleNorm,
			Floors:      floors,
			Width:       width,
			Depth:       depth,
			FloorHeight: floorHeight,
			Roof:        roof,
			Seed:        seed,
			FacadeColor: facadeColor,
			TrimColor:   trimColor,
			RoofColor:   roofColor,
		}
		if isMixed {
			baseSpec.Style = scenespline.DefaultBuildingStyle
		}

		if isBlock {
			if out == "" && outDir == "" {
				return clikit.Usagef("building -block %dx%d needs -o <block.glb> or -out-dir <dir>", cols, rows)
			}
			if out != "" && outDir != "" {
				return clikit.Usagef("building -block uses either -o or -out-dir, not both")
			}

			blockSpec := scenespline.CityBlockSpec{
				Cols:    cols,
				Rows:    rows,
				Spacing: spacing,
				Mixed:   isMixed,
				Base:    baseSpec,
			}

			// Batch individual building GLBs into -out-dir.
			if outDir != "" {
				lots, resolvedSpacing, err := scenespline.PlanCityBlock(blockSpec)
				if err != nil {
					return clikit.Usagef("%v", err)
				}
				if err := os.MkdirAll(outDir, 0o755); err != nil {
					return err
				}
				items := make([]buildingItemOutput, 0, len(lots))
				totalBytes := 0
				totalVerts := 0
				totalTris := 0
				hasTangents := true

				for _, lot := range lots {
					builtScene, st, err := scenespline.BuildBuilding(lot.Spec)
					if err != nil {
						return clikit.Usagef("%v", err)
					}
					glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
					if err != nil {
						return err
					}
					filePath := filepath.Join(outDir, lot.Node+".glb")
					if err := mediaexr.WriteFile(filePath, glbBytes); err != nil {
						return err
					}
					if !st.HasTangents {
						hasTangents = false
					}
					totalBytes += len(glbBytes)
					totalVerts += st.Vertices
					totalTris += st.Triangles
					items = append(items, buildingItemOutput{
						Col:         lot.Col,
						Row:         lot.Row,
						Node:        lot.Node,
						Style:       st.Style,
						Roof:        st.Roof,
						Floors:      st.Floors,
						Width:       st.Width,
						Depth:       st.Depth,
						Seed:        st.Seed,
						Position:    lot.Position,
						File:        filePath,
						Bytes:       len(glbBytes),
						Meshes:      report.Meshes,
						Materials:   st.Materials,
						Vertices:    st.Vertices,
						Triangles:   st.Triangles,
						Bounds:      st.Bounds,
						HasTangents: st.HasTangents,
					})
				}

				doc := buildingResult{
					Result: clikit.Result{
						Version:     clikit.JSONVersion,
						Command:     "building",
						Diagnostics: []diag.Diagnostic{},
					},
					Style:       styleNorm,
					Seed:        seed,
					Block:       fmt.Sprintf("%dx%d", cols, rows),
					Spacing:     resolvedSpacing,
					OutDir:      outDir,
					Bytes:       totalBytes,
					Vertices:    totalVerts,
					Triangles:   totalTris,
					HasTangents: hasTangents,
					Buildings:   items,
				}
				return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
					fmt.Fprintf(w, "generated %dx%d city block (%d buildings, style %s, seed %d, %d total tris) -> %s (%d bytes)\n",
						cols, rows, len(items), styleNorm, seed, totalTris, outDir, totalBytes)
				})
			}

			// Combined city block GLB into -o.
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clikit.Usagef("-o must end in .glb, got %q", out)
			}
			builtScene, st, err := scenespline.BuildCityBlock(blockSpec)
			if err != nil {
				return clikit.Usagef("%v", err)
			}
			glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, glbBytes); err != nil {
				return err
			}

			items := make([]buildingItemOutput, 0, len(st.Buildings))
			for _, b := range st.Buildings {
				items = append(items, buildingItemOutput{
					Col:         b.Col,
					Row:         b.Row,
					Node:        b.Node,
					Style:       b.Stats.Style,
					Roof:        b.Stats.Roof,
					Floors:      b.Stats.Floors,
					Width:       b.Stats.Width,
					Depth:       b.Stats.Depth,
					Seed:        b.Stats.Seed,
					Position:    b.Position,
					Materials:   b.Stats.Materials,
					Vertices:    b.Stats.Vertices,
					Triangles:   b.Stats.Triangles,
					Bounds:      b.Stats.Bounds,
					HasTangents: b.Stats.HasTangents,
				})
			}
			bounds := st.Bounds
			doc := buildingResult{
				Result: clikit.Result{
					Version:     clikit.JSONVersion,
					Command:     "building",
					Diagnostics: []diag.Diagnostic{},
				},
				Style:       styleNorm,
				Seed:        st.Seed,
				Block:       fmt.Sprintf("%dx%d", st.Cols, st.Rows),
				Spacing:     st.Spacing,
				File:        out,
				Bytes:       len(glbBytes),
				Meshes:      report.Meshes,
				Materials:   st.Materials,
				Vertices:    st.Vertices,
				Triangles:   st.Triangles,
				Bounds:      &bounds,
				HasTangents: st.HasTangents,
				Buildings:   items,
			}
			return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
				fmt.Fprintf(w, "generated %dx%d city block (%d buildings, style %s, seed %d, %d tris) -> %s (%d bytes)\n",
					st.Cols, st.Rows, len(items), styleNorm, st.Seed, st.Triangles, out, len(glbBytes))
			})
		}

		// Single-building export.
		if isMixed {
			return clikit.Usagef("-style mixed is only valid with -block NxM")
		}
		if outDir != "" {
			return clikit.Usagef("-out-dir is only valid with -block NxM; use -o <out.glb> for a single building")
		}
		if out == "" {
			return clikit.Usagef("building needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		builtScene, st, err := scenespline.BuildBuilding(baseSpec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		bounds := st.Bounds
		doc := buildingResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "building",
				Diagnostics: []diag.Diagnostic{},
			},
			Style:       st.Style,
			Roof:        st.Roof,
			Floors:      st.Floors,
			Width:       st.Width,
			Depth:       st.Depth,
			FloorHeight: st.FloorHeight,
			Seed:        st.Seed,
			File:        out,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   st.Materials,
			Vertices:    st.Vertices,
			Triangles:   st.Triangles,
			Bounds:      &bounds,
			HasTangents: st.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s building (%d floors, %.1fx%.1fm, roof %s, %d tris, materials: %s) -> %s (%d bytes)\n",
				st.Style, st.Floors, st.Width, st.Depth, st.Roof, st.Triangles, strings.Join(st.Materials, ","), out, len(glbBytes))
		})
	}
}
