package clipose

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/playbounds"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var PlayboundsCommand = &cliassemble2.Command{
	Name:    "playbounds",
	Args:    "<level" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Seal a level's playable area with invisible blocking volumes where a player walks or jumps off it, place a kill-Z plane under the lowest floor and report walkable regions a player falls into but cannot leave",
	Define:  definePlaybounds,
}

type PlayboundsResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	GLB    string `json:"glb,omitempty"`
	// Scene is the scene file -write-scene rewrote, and Object the id of the volumes' object in it.
	Scene      string             `json:"scene,omitempty"`
	Object     string             `json:"object,omitempty"`
	Playbounds *playbounds.Result `json:"playbounds,omitempty"`
}

// playboundsSuffix names the -glb collision-only box nodes so that NSGo Game's glTF loader reads each as a box collider.
const playboundsSuffix = "-boxcolonly"

func definePlaybounds(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	d := playbounds.DefaultOptions()
	o := d
	var (
		outPath, glbPath, navPath, startStr, assetRoot string
		writeScene, jsonOut                            bool
	)
	fs.StringVar(&outPath, "o", "", "output report JSON `file`")
	fs.StringVar(&glbPath, "glb", "", "write a copy of the level to this `.glb` with the blocking volumes as collision-only box nodes (<name>-boxcolonly)")
	fs.BoolVar(&writeScene, "write-scene", false, "add the blocking volumes to the scene as one invisible object with a static body3d and a collider3d of boxes, replacing the one an earlier run added")
	fs.StringVar(&navPath, "navmesh", "", "navigation mesh JSON `file` from kiln navmesh -o to use instead of building one")
	fs.Float64Var(&o.AgentRadius, "agent-radius", d.AgentRadius, "player radius in `metres`: the built navigation mesh is eroded by it, and openings narrower than twice it stay unsealed")
	fs.Float64Var(&o.Nav.AgentHeight, "agent-height", d.Nav.AgentHeight, "player height in `metres` for the navigation mesh's headroom")
	fs.Float64Var(&o.Nav.MaxStep, "max-step", d.Nav.MaxStep, "tallest step in `metres` a player walks up")
	fs.Float64Var(&o.Nav.MaxSlopeDeg, "max-slope", d.Nav.MaxSlopeDeg, "steepest walkable slope in `degrees` from up (0-89.9)")
	fs.Float64Var(&o.Nav.MinArea, "min-area", d.Nav.MinArea, "smallest walkable region in `m2`; smaller islands are pruned")
	fs.Float64Var(&o.JumpHeight, "jump-height", d.JumpHeight, "how high in `metres` a player's feet rise in a jump; a barrier lower than it plus a step leaks")
	fs.Float64Var(&o.JumpDistance, "jump-distance", d.JumpDistance, "longest jump in `metres` across a gap between floors")
	fs.Float64Var(&o.MaxDrop, "max-drop", d.MaxDrop, "deepest fall in `metres` a player survives; a drop further down leaks like one into the void")
	fs.Float64Var(&o.VolumeHeight, "height", d.VolumeHeight, "height in `metres` of the blocking volumes above the floor edge")
	fs.Float64Var(&o.VolumeThickness, "thickness", d.VolumeThickness, "thickness in `metres` of the blocking volumes outward from the edge, also how far they reach below it")
	fs.Float64Var(&o.KillMargin, "kill-margin", d.KillMargin, "distance in `metres` from the lowest walkable floor down to the kill-Z plane")
	fs.Float64Var(&o.Spacing, "spacing", d.Spacing, "distance in `metres` between the probes along the walkable boundary")
	fs.StringVar(&startStr, "start", "", "player start `x,y,z` on the floor (default: the largest walkable region)")
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("expected one level or model path, got %d", len(args))
		}
		if startStr != "" {
			p, err := clispatial.ParseVec3CSV(startStr)
			if err != nil {
				return clicore.Usagef("-start: %v", err)
			}
			o.Start = &p
		}
		if err := o.Validate(); err != nil {
			return clicore.Usagef("%v", err)
		}
		inPath := args[0]
		isModel := clispatial.IsModelFile(inPath)
		switch {
		case isModel && writeScene:
			return clicore.Usagef("-write-scene needs a scene")
		case isModel && assetRoot != "":
			return clicore.Usagef("-asset-root needs a scene")
		case glbPath != "" && !strings.EqualFold(filepath.Ext(glbPath), ".glb"):
			return clicore.Usagef("-glb expects a .glb output path, got %q", glbPath)
		case outPath != "" && !strings.EqualFold(filepath.Ext(outPath), ".json"):
			return clicore.Usagef("-o expects a .json output path, got %q", outPath)
		}
		var nm *scenescatter.NavMeshData
		if navPath != "" {
			data, err := os.ReadFile(navPath)
			if err != nil {
				return err
			}
			nm = &scenescatter.NavMeshData{}
			if err := json.Unmarshal(data, nm); err != nil {
				return clicore.Usagef("-navmesh %s: %v", navPath, err)
			}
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
		rep := PlayboundsResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "playbounds", Diagnostics: ds}, Input: inPath}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}
		in, err := sceneobject.NavMeshInputOf(sc)
		if err != nil {
			return err
		}
		res, err := playbounds.Analyze(in.Tris, nm, o)
		if err != nil {
			return err
		}
		rep.Playbounds = res

		if outPath != "" {
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(res); err != nil {
				return fmt.Errorf("encode playbounds report: %w", err)
			}
			if err := mediaexr.WriteFile(outPath, buf.Bytes()); err != nil {
				return err
			}
			rep.Output = outPath
		}
		if glbPath != "" {
			if err := writePlayboundsGLB(inPath, glbPath, sc, res.Volumes); err != nil {
				return err
			}
			rep.GLB = glbPath
		}
		if writeScene {
			id, err := playbounds.ApplyScene(doc, res.Volumes)
			if err != nil {
				return clicore.Usagef("%v", strings.TrimPrefix(err.Error(), "playbounds: "))
			}
			encoded, err := sceneformat.Encode(doc)
			if err != nil {
				return fmt.Errorf("encode scene: %w", err)
			}
			if _, err := sceneformat.ParseWith(encoded, sceneformat.ParseOptions{File: inPath}); err != nil {
				return fmt.Errorf("playbounds: the rewritten scene does not validate: %w", err)
			}
			if err := mediaexr.WriteFile(inPath, encoded); err != nil {
				return err
			}
			// The scene must load in NSGo Game and build a body for the volumes; otherwise the original file comes back.
			if err := checkPlayboundsScene(inPath, assetRoot, id); err != nil {
				if rerr := mediaexr.WriteFile(inPath, raw); rerr != nil {
					return fmt.Errorf("%w; restoring the scene failed: %v", err, rerr)
				}
				return err
			}
			rep.Scene, rep.Object = inPath, id
		}

		for _, id := range res.Stuck {
			r := res.Regions[id]
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Stage: diag.StageInspect, File: inPath, Code: "playbounds-stuck",
				Message: fmt.Sprintf("walkable region %d (%.1f m2 at %.2f, %.2f, %.2f) is entered by a fall or jump but never left", id, r.Area, r.Centroid[0], r.Centroid[1], r.Centroid[2])})
		}
		if !res.Sealed && len(res.Volumes) > 0 {
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Stage: diag.StageInspect, File: inPath, Code: "playbounds-low",
				Message: fmt.Sprintf("-height %g does not stop a player who jumps %g m and steps %g m", o.VolumeHeight, o.JumpHeight, o.Nav.MaxStep)})
		}
		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			b := res.Boundary
			fmt.Fprintf(w, "playbounds: %d volumes sealing %.2f m walked off and %.2f m jumped over of %.2f m boundary (%.2f m walls, %.2f m drops, %.2f m pits)\n",
				len(res.Volumes), b.WalkOff, b.JumpOver, b.Total, b.Wall, b.Drop, b.Pit)
			fmt.Fprintf(w, "kill-Z %.3f, %.2f m under the lowest floor at %.3f\n", res.KillZ, o.KillMargin, res.LowestFloor)
			fmt.Fprintf(w, "%d regions from start region %d: %d stuck, %d unreachable, %d links\n", len(res.Regions), res.StartRegion, len(res.Stuck), len(res.Unreachable), len(res.Links))
			for _, p := range []string{rep.Output, rep.GLB, rep.Scene} {
				if p != "" {
					fmt.Fprintf(w, "wrote %s\n", p)
				}
			}
		})
	}
}

// writePlayboundsGLB writes the level, its own bytes for a .glb and an export otherwise, with vols added as collision-only box nodes.
func writePlayboundsGLB(inPath, outPath string, sc *sceneclothedit1.Scene, vols []playbounds.Volume) error {
	var (
		glb []byte
		err error
	)
	if strings.EqualFold(filepath.Ext(inPath), ".glb") {
		glb, err = os.ReadFile(inPath)
	} else {
		glb, _, err = sceneexportglb.ExportGLB(sc.Built, scenefbx.ModelAnimations(sc.Built))
	}
	if err != nil {
		return err
	}
	names, err := glbNodeNames(glb)
	if err != nil {
		return err
	}
	for _, n := range names {
		if strings.HasPrefix(n, "playbounds_") && strings.HasSuffix(n, playboundsSuffix) {
			return clicore.Usagef("-glb: %s already holds blocking volumes such as %q; give the level without them", inPath, n)
		}
	}
	nodes := make([]scenecore2.GLBColliderNode, len(vols))
	for i, v := range vols {
		// Yaw turns +X onto the edge, so the box's frame is that turn about +Y.
		cy, sy := math.Cos(v.Yaw), math.Sin(v.Yaw)
		shape := collision.Shape{
			Kind:   collision.Box,
			Center: cadcore.Vec3{X: v.Center[0], Y: v.Center[1], Z: v.Center[2]},
			Axes:   [3]cadcore.Vec3{{X: cy, Z: -sy}, {Y: 1}, {X: sy, Z: cy}},
			Half:   cadcore.Vec3{X: v.Size[0] / 2, Y: v.Size[1] / 2, Z: v.Size[2] / 2},
		}
		verts, tris := shape.LocalMesh()
		n := scenecore2.GLBColliderNode{Name: v.Name + playboundsSuffix, Translation: v.Center, Rotation: shape.Rotation()}
		for _, p := range verts {
			n.Positions = append(n.Positions, [3]float32{float32(p.X), float32(p.Y), float32(p.Z)})
		}
		for _, t := range tris {
			n.Indices = append(n.Indices, uint32(t[0]), uint32(t[1]), uint32(t[2]))
		}
		nodes[i] = n
	}
	if len(nodes) > 0 {
		if glb, err = scenecore4.AppendGLBColliders(glb, nodes); err != nil {
			return err
		}
	}
	return mediaexr.WriteFile(outPath, glb)
}

// glbNodeNames returns the names of a binary glTF's nodes.
func glbNodeNames(glb []byte) ([]string, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, fmt.Errorf("not a binary glTF with a JSON chunk")
	}
	n := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+n > len(glb) {
		return nil, fmt.Errorf("truncated glTF JSON chunk")
	}
	var doc struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(glb[20:20+n], &doc); err != nil {
		return nil, err
	}
	names := make([]string, len(doc.Nodes))
	for i, nd := range doc.Nodes {
		names[i] = nd.Name
	}
	return names, nil
}

// checkPlayboundsScene loads the rewritten scene and builds its physics, which must hold a body for object when there is one.
func checkPlayboundsScene(path, assetRoot, object string) error {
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
		return fmt.Errorf("playbounds: the rewritten scene does not load: %w", err)
	}
	phys, err := scenemodel.BuildPhysics(sc.Built, nil, nil)
	if err != nil {
		return fmt.Errorf("playbounds: the rewritten scene does not build its physics: %w", err)
	}
	if object != "" && phys.Bodies[object] == nil {
		return fmt.Errorf("playbounds: the rewritten scene has no body for %q", object)
	}
	return nil
}
