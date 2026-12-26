package cmdl

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

type hrbrResult struct {
	clikit.Result
	Type        string         `json:"type"`
	Style       string         `json:"style"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	File        string         `json:"file"`
	SceneFile   string         `json:"sceneFile,omitempty"`
	Bytes       int            `json:"bytes"`
	Meshes      int            `json:"meshes"`
	Materials   []string       `json:"materials"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
	HasEmissive bool           `json:"hasEmissive"`
}

// hrbrTypes are the -type values of kiln gen kit lighthouse that build the coastal assets kiln harbor built before it was merged into lighthouse, each naming the harbor type it builds.
var hrbrTypes = map[string]string{
	"lighthouse-tower":     sceneprop.HarborTypeLighthouseTower,
	"granite-foghorn-shed": sceneprop.HarborTypeFoghornShed,
	"buoy-bell":            sceneprop.HarborTypeBuoyBell,
	"sea-wall":             sceneprop.HarborTypeSeaWall,
	"gooseneck-davit":      sceneprop.HarborTypeLifeboatDavit,
	"harbor-crane":         sceneprop.HarborTypeHarborCrane,
	"anchor-monument":      sceneprop.HarborTypeAnchorMonument,
	"coastal-headland":     sceneprop.HarborTypeCoastalHeadland,
}

// hrbrTypeNames lists hrbrTypes in help order.
var hrbrTypeNames = []string{"lighthouse-tower", "granite-foghorn-shed", "buoy-bell", "sea-wall", "gooseneck-davit", "harbor-crane", "anchor-monument", "coastal-headland"}

// hrbrArgs are the lighthouse flags the harbor types read.
type hrbrArgs struct {
	assetType, style     string
	width, depth, height float64
	sceneOut             string
	seed                 int64
	out                  string
	asJSON               bool
}

// hrbrRun builds a harbor type with its own builder: -finish takes the harbor styles, and -width, -depth, -height, -scene and -seed keep their names, each taking harbor's default when unset.
func hrbrRun(a *clikit.IO, set map[string]bool, v hrbrArgs) error {
	style := sceneprop.DefaultHarborStyle
	if set["finish"] {
		style = v.style
	}
	seed := sceneprop.DefaultHarborSeed
	if set["seed"] {
		seed = v.seed
	}
	width, depth, height, out := v.width, v.depth, v.height, v.out
	opts := sceneprop.HarborOptions{
		Type:   hrbrTypes[v.assetType],
		Style:  style,
		Width:  width,
		Depth:  depth,
		Height: height,
		Seed:   seed,
	}
	built, report, err := sceneprop.BuildHarbor(opts)
	if err != nil {
		return clikit.Usagef("%v", err)
	}
	glbBytes, expReport, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := mediaexr.WriteFile(out, glbBytes); err != nil {
		return err
	}

	sceneFile := strings.TrimSpace(v.sceneOut)
	if sceneFile != "" {
		if err := os.MkdirAll(filepath.Dir(sceneFile), 0o755); err != nil {
			return err
		}
		relGLB, relErr := filepath.Rel(filepath.Dir(sceneFile), out)
		if relErr != nil || relGLB == "" {
			relGLB = filepath.Base(out)
		}
		sceneYAML, err := sceneprop.BuildHarborSceneYAML(filepath.ToSlash(relGLB), report)
		if err != nil {
			return err
		}
		if err := mediaexr.WriteFile(sceneFile, sceneYAML); err != nil {
			return err
		}
	}

	doc := hrbrResult{
		Result: clikit.Result{
			Version:     clikit.JSONVersion,
			Command:     "lighthouse",
			Diagnostics: []diag.Diagnostic{},
		},
		Type:        report.Type,
		Style:       report.Style,
		Width:       report.Width,
		Depth:       report.Depth,
		Height:      report.Height,
		Seed:        report.Seed,
		File:        out,
		SceneFile:   sceneFile,
		Bytes:       len(glbBytes),
		Meshes:      expReport.Meshes,
		Materials:   report.Materials,
		Vertices:    report.Vertices,
		Triangles:   report.Triangles,
		Bounds:      report.Bounds,
		HasUVs:      report.HasUVs,
		HasTangents: report.HasTangents,
		HasEmissive: report.HasEmissive,
	}
	return a.FinishReport(v.asJSON, &doc, &doc.Result, func(w io.Writer) {
		extra := ""
		if sceneFile != "" {
			extra = fmt.Sprintf(", scene -> %s", sceneFile)
		}
		fmt.Fprintf(w, "generated %s lighthouse asset [style %s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
			v.assetType, report.Style, report.Width, report.Depth, report.Height, report.Seed,
			report.Vertices, report.Triangles, out, len(glbBytes), extra)
	})
}
