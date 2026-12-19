package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenepyramid"
)

type reflectionRun struct {
	mode, roomsFrom string
	cell            float64
	boxProjection   bool
	size            int
	format, dir     string
	writeScene      bool
}

// bakeReflectionProbes places and bakes the reflection probes of run into run.dir, writes pg there as the scene's light probe data, and with run.writeScene declares both in the scene at inPath and loads it back with NSGo Game.
func (a *app) bakeReflectionProbes(rep *probesResult, sc *sceneclothedit1.Scene, pg *scenepyramid.ProbeGridData, inPath, assetRoot string, run reflectionRun) error {
	mode := run.mode
	if mode == "auto" {
		mode = "cells"
		if run.roomsFrom != "" {
			mode = "rooms"
		}
	}
	var (
		places []scenelighting.ReflectionProbePlacement
		err    error
	)
	if mode == "rooms" {
		var graph *scenelighting.PortalGraph
		if run.roomsFrom != "" {
			raw, err := os.ReadFile(run.roomsFrom)
			if err != nil {
				return err
			}
			graph = &scenelighting.PortalGraph{}
			if err := json.Unmarshal(raw, graph); err != nil {
				return usagef("-rooms-from %s is not a kiln portal graph: %v", run.roomsFrom, err)
			}
		} else if graph, err = scenelighting.BuildPortalGraph(sc, scenelighting.DefaultPortalOptions()); err != nil {
			return err
		}
		places, err = scenelighting.PlaceReflectionProbesInRooms(graph)
	} else {
		places, err = scenelighting.PlaceReflectionProbesInCells(sc, run.cell, run.boxProjection)
	}
	if err != nil {
		return err
	}

	root := filepath.Dir(inPath)
	if assetRoot != "" {
		root = assetRoot
	}
	ref := func(path string) (string, error) {
		if !run.writeScene {
			return "", nil
		}
		rel, err := relInside(root, path)
		if err != nil {
			return "", usagef("-o %q must be inside the scene's project directory %q so the scene can name its cubemaps", run.dir, root)
		}
		return rel, nil
	}

	grid, err := scenelighting.LightProbeGridFromProbeGrid(pg)
	if err != nil {
		return err
	}
	gridBytes, err := scenelighting.EncodeLightProbeGridData(grid)
	if err != nil {
		return err
	}
	gridPath := filepath.Join(run.dir, scenelighting.LightProbeGridObjectID+".probes.yaml")
	gridRef, err := ref(gridPath)
	if err != nil {
		return err
	}

	var bakeOpts scenemodel.ProbeBakeOptions
	var bake func(*scenemodel.Built, *scenemodel.ReflectionProbe, scenemodel.ProbeBakeOptions) (*render3d.HDRCubemap, error)
	if a.probeBakeOpts != nil {
		bakeOpts = a.probeBakeOpts.BakeOptions
		bake = a.probeBakeOpts.BakeReflection
	}
	if err := os.MkdirAll(run.dir, 0o755); err != nil {
		return err
	}
	baked := make([]scenelighting.BakedReflectionProbe, 0, len(places))
	for _, p := range places {
		cube, hdr, err := scenelighting.BakeReflectionProbeCubemap(sc, p, run.size, bakeOpts, bake)
		if err != nil {
			return err
		}
		data := hdr
		if run.format == "ktx2" {
			pref, err := scenelighting.PrefilterReflectionProbe(cube)
			if err != nil {
				return err
			}
			if data, err = scenelighting.EncodeReflectionProbeKTX2(pref); err != nil {
				return err
			}
		}
		path := filepath.Join(run.dir, p.ID+"."+run.format)
		cubeRef, err := ref(path)
		if err != nil {
			return err
		}
		if err := mediaexr.WriteFile(path, data); err != nil {
			return err
		}
		rep.ReflectionProbes = append(rep.ReflectionProbes, bakedReflectionProbe{ReflectionProbePlacement: p, File: path, Size: run.size})
		baked = append(baked, scenelighting.BakedReflectionProbe{Placement: p, Size: run.size, Cubemap: cubeRef})
	}
	if err := mediaexr.WriteFile(gridPath, gridBytes); err != nil {
		return err
	}
	rep.Reflection = mode
	rep.LightProbeData = gridPath
	if !run.writeScene {
		return nil
	}

	raw, err := os.ReadFile(inPath)
	if err != nil {
		return err
	}
	doc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: inPath})
	if err != nil {
		return fmt.Errorf("parse scene %s: %w", inPath, err)
	}
	ids, err := scenelighting.ApplyBakedProbes(doc, baked, grid, gridRef)
	if err != nil {
		return err
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return fmt.Errorf("encode scene: %w", err)
	}
	if _, err := sceneformat.ParseWith(encoded, sceneformat.ParseOptions{File: inPath}); err != nil {
		return fmt.Errorf("probes: the rewritten scene does not validate: %w", err)
	}
	if err := mediaexr.WriteFile(inPath, encoded); err != nil {
		return err
	}
	rep.Scene = inPath
	return verifyBakedProbes(inPath, assetRoot, ids)
}

// verifyBakedProbes loads the rewritten scene with NSGo Game and checks that every probe object it added came back baked.
func verifyBakedProbes(inPath, assetRoot string, ids []string) error {
	sc, ds, err := loadProjectScene(inPath, "", assetRoot)
	if err != nil {
		return fmt.Errorf("probes: reload %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return fmt.Errorf("probes: %s does not load after writing probes: %v", inPath, ds)
	}
	var loaded []string
	for _, rp := range sc.Built.ReflectionProbes {
		if rp != nil && rp.Prefiltered != nil {
			loaded = append(loaded, rp.Object)
		}
	}
	for _, g := range sc.Built.LightProbeGrids {
		if g != nil && g.Grid != nil {
			loaded = append(loaded, g.Object)
		}
	}
	for _, id := range ids {
		if !slices.Contains(loaded, id) {
			return fmt.Errorf("probes: %s loads without the baked data of %s", inPath, id)
		}
	}
	return nil
}
