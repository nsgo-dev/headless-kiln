package cliassemble2

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepyramid"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// bakeReflectionProbes places and bakes the reflection probes of run into run.dir, writes pg there as the scene's light probe data, and with run.writeScene declares both in the scene at inPath and loads it back with NSGo Game.
func (a *App) BakeReflectionProbes(rep *climesh.ProbesResult, sc *sceneclothedit1.Scene, pg *scenepyramid.ProbeGridData, inPath, assetRoot string, run climesh.ReflectionRun) error {
	mode := run.Mode
	if mode == "auto" {
		mode = "cells"
		if run.RoomsFrom != "" {
			mode = "rooms"
		}
	}
	var (
		places []scenelighting.ReflectionProbePlacement
		err    error
	)
	if mode == "rooms" {
		var graph *scenelighting.PortalGraph
		if run.RoomsFrom != "" {
			raw, err := os.ReadFile(run.RoomsFrom)
			if err != nil {
				return err
			}
			graph = &scenelighting.PortalGraph{}
			if err := json.Unmarshal(raw, graph); err != nil {
				return clicore.Usagef("-rooms-from %s is not a kiln portal graph: %v", run.RoomsFrom, err)
			}
		} else if graph, err = scenelighting.BuildPortalGraph(sc, scenelighting.DefaultPortalOptions()); err != nil {
			return err
		}
		places, err = scenelighting.PlaceReflectionProbesInRooms(graph)
	} else {
		places, err = scenelighting.PlaceReflectionProbesInCells(sc, run.Cell, run.BoxProjection)
	}
	if err != nil {
		return err
	}

	root := filepath.Dir(inPath)
	if assetRoot != "" {
		root = assetRoot
	}
	ref := func(path string) (string, error) {
		if !run.WriteScene {
			return "", nil
		}
		rel, err := clicore.RelInside(root, path)
		if err != nil {
			return "", clicore.Usagef("-o %q must be inside the scene's project directory %q so the scene can name its cubemaps", run.Dir, root)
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
	gridPath := filepath.Join(run.Dir, scenelighting.LightProbeGridObjectID+".probes.yaml")
	gridRef, err := ref(gridPath)
	if err != nil {
		return err
	}

	var bakeOpts scenemodel.ProbeBakeOptions
	var bake func(*scenemodel.Built, *scenemodel.ReflectionProbe, scenemodel.ProbeBakeOptions) (*render3d.HDRCubemap, error)
	if a.ProbeBakeOpts != nil {
		bakeOpts = a.ProbeBakeOpts.BakeOptions
		bake = a.ProbeBakeOpts.BakeReflection
	}
	if err := os.MkdirAll(run.Dir, 0o755); err != nil {
		return err
	}
	baked := make([]scenelighting.BakedReflectionProbe, 0, len(places))
	for _, p := range places {
		cube, hdr, err := scenelighting.BakeReflectionProbeCubemap(sc, p, run.Size, bakeOpts, bake)
		if err != nil {
			return err
		}
		data := hdr
		if run.Format == "ktx2" {
			pref, err := scenelighting.PrefilterReflectionProbe(cube)
			if err != nil {
				return err
			}
			if data, err = scenelighting.EncodeReflectionProbeKTX2(pref); err != nil {
				return err
			}
		}
		path := filepath.Join(run.Dir, p.ID+"."+run.Format)
		cubeRef, err := ref(path)
		if err != nil {
			return err
		}
		if err := mediaexr.WriteFile(path, data); err != nil {
			return err
		}
		rep.ReflectionProbes = append(rep.ReflectionProbes, climesh.BakedReflectionProbe{ReflectionProbePlacement: p, File: path, Size: run.Size})
		baked = append(baked, scenelighting.BakedReflectionProbe{Placement: p, Size: run.Size, Cubemap: cubeRef})
	}
	if err := mediaexr.WriteFile(gridPath, gridBytes); err != nil {
		return err
	}
	rep.Reflection = mode
	rep.LightProbeData = gridPath
	if !run.WriteScene {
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
	return climesh.VerifyBakedProbes(inPath, assetRoot, ids)
}
