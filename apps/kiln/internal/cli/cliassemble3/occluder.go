package cliassemble3

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

var OccluderCommand = &cliassemble2.Command{
	Name:    "occluder",
	OutExts: []string{".glb", ""},
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Fit a conservative occluder inside each large object: an inscribed box, a clipped inner hull or a voxel mesh; for visibility between indoor rooms use kiln portal",
	Define:  defineOccluder,
}

func defineOccluder(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		mode       string
		shrink     float64
		minSize    float64
		cellSize   float64
		writeScene bool
		outPath    string
		assetRoot  string
		jsonOut    bool
	)
	fs.StringVar(&mode, "mode", sceneobject.ObjectOccluderBox, "occluder `shape`: box (largest box inside the object, in its own axes), inner-hull (convex hull shrunk inward and cut back to the inside) or voxel (greedy-meshed interior voxels)")
	fs.Float64Var(&shrink, "shrink", scenelighting.DefaultPortalShrink, "clearance in `metres` kept between the occluder and the object's surface")
	fs.Float64Var(&minSize, "min-size", sceneobject.DefaultObjectOccluderMinSize, "largest extent in `metres` below which an object gets no occluder")
	fs.Float64Var(&cellSize, "cell-size", 0, "voxel edge in `metres` for box and voxel modes (0 uses 1/32 of the object's largest side for box and 1/16 for voxel)")
	fs.BoolVar(&writeScene, "write-scene", false, "declare each occluder in the scene file: occluder {mode: box} on the object, or a child <id>_occluder drawing its -o model with occluder {mode: model}")
	fs.StringVar(&outPath, "o", "", "for a model, the `path` of the .glb written with the occluder as a child node; for a scene, the directory of the per-object occluder .glb files of inner-hull and voxel modes")
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("expected one model or scene path, got %d", len(args))
		}
		opts := sceneobject.ObjectOccluderOptions{Mode: mode, Shrink: shrink, MinSize: minSize, CellSize: cellSize}
		if err := sceneobject.NormalizeObjectOccluderOptions(opts); err != nil {
			return clicore.Usagef("%v", strings.TrimPrefix(err.Error(), "occluder: "))
		}
		inPath := args[0]
		isModel := clicore.IsMeshModel(inPath)
		meshMode := mode != sceneobject.ObjectOccluderBox
		switch {
		case isModel && writeScene:
			return clicore.Usagef("-write-scene needs a scene; for a model, -o writes the occluder into the .glb")
		case isModel && assetRoot != "":
			return clicore.Usagef("-asset-root needs a scene")
		case isModel && outPath != "" && !strings.EqualFold(filepath.Ext(outPath), ".glb"):
			return clicore.Usagef("-o expects a .glb output path for a model, got %q", outPath)
		case !isModel && outPath != "" && !meshMode:
			return clicore.Usagef("-o names the folder of occluder models, which -mode box does not write; give -mode inner-hull or voxel, or -write-scene for boxes")
		case !isModel && writeScene && meshMode && outPath == "":
			return clicore.Usagef("-mode %s with -write-scene needs -o, the directory of the occluder models the scene draws", mode)
		}
		if !isModel && outPath != "" {
			if err := clikit.CheckFolderFlag("o", outPath); err != nil {
				return err
			}
		}

		rep := clicore.OccluderResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "occluder"},
			Input:      inPath,
			Mode:       mode,
			Objects:    []clicore.OccluderObject{},
		}
		var (
			sc   *sceneclothedit1.Scene
			ds   []diag.Diagnostic
			doc  *sceneformat.SceneDoc
			root string
			err  error
		)
		if isModel {
			sc, ds, err = climesh.LoadMeshInput(inPath)
		} else {
			raw, rerr := os.ReadFile(inPath)
			if rerr != nil {
				return rerr
			}
			if doc, err = sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: inPath}); err != nil {
				return fmt.Errorf("parse scene %s: %w", inPath, err)
			}
			sc, ds, err = climesh.LoadProjectScene(inPath, "", assetRoot)
			root = filepath.Dir(inPath)
			if assetRoot != "" {
				root = assetRoot
			}
		}
		rep.Diagnostics = append(rep.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			if err != nil && !diag.HasErrors(ds) {
				return err
			}
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}

		var object, node string
		if isModel {
			object = clicore.SanitizeFilePart(strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath)))
			node = sceneobject.OccluderNodeName
			opts.Skip = func(id string) string {
				if clicore.HasNodeNamed(sc.Built.Objects[id], node) {
					return "already has an occluder node"
				}
				return ""
			}
		} else {
			opts.Skip = sceneobject.ExistingOccluder(doc)
		}
		occs, err := scenelighting.BuildObjectOccluders(sc, opts)
		if err != nil {
			return err
		}
		for _, oc := range occs {
			rep.Objects = append(rep.Objects, clicore.OccluderObject{ObjectOccluder: oc})
		}

		if isModel && outPath != "" {
			var oc *sceneobject.ObjectOccluder
			for i := range occs {
				if occs[i].Object == object && occs[i].Mesh != nil {
					oc = &occs[i]
				}
			}
			if oc == nil {
				rep.Diagnostics = append(rep.Diagnostics, noOccluder(rep.Objects, mode, outPath))
				return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
			}
			remove, err := sceneobject.AddOccluderNode(sc.Built, object, node, oc.Mesh)
			if err != nil {
				return err
			}
			data, _, err := sceneexportglb.ExportGLB(sc.Built, scenefbx.ModelAnimations(sc.Built))
			remove()
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(outPath, data); err != nil {
				return err
			}
			rep.Output, rep.Node = outPath, node
		}

		if !isModel && meshMode && outPath != "" && !slices.ContainsFunc(rep.Objects, func(o clicore.OccluderObject) bool { return o.Mesh != nil }) {
			rep.Diagnostics = append(rep.Diagnostics, noOccluder(rep.Objects, mode, outPath))
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}
		refs := map[string]string{}
		if !isModel && meshMode && outPath != "" {
			for i := range rep.Objects {
				o := &rep.Objects[i]
				if o.Mesh == nil {
					continue
				}
				path := filepath.Join(outPath, clicore.SanitizeFilePart(o.Object)+".occluder.glb")
				ref := ""
				if writeScene {
					rel, err := clicore.RelInside(root, path)
					if err != nil {
						return clicore.Usagef("-o %q must be inside the scene's project directory %q so the scene can draw its models", outPath, root)
					}
					ref = rel
				}
				data, err := sceneobject.EncodeObjectOccluderGLB(sceneobject.OccluderNodeName, o.Mesh)
				if err != nil {
					return err
				}
				if err := os.MkdirAll(outPath, 0o755); err != nil {
					return err
				}
				if err := mediaexr.WriteFile(path, data); err != nil {
					return err
				}
				o.Model = path
				refs[o.Object] = ref
			}
		}

		if writeScene {
			written, err := sceneobject.ApplyObjectOccluders(doc, occs, func(id string) string { return refs[id] })
			if err != nil {
				return clicore.Usagef("%v", strings.TrimPrefix(err.Error(), "occluder: "))
			}
			encoded, err := sceneformat.Encode(doc)
			if err != nil {
				return fmt.Errorf("encode scene: %w", err)
			}
			if _, err := sceneformat.ParseWith(encoded, sceneformat.ParseOptions{File: inPath}); err != nil {
				return fmt.Errorf("occluder: the rewritten scene does not validate: %w", err)
			}
			if err := mediaexr.WriteFile(inPath, encoded); err != nil {
				return err
			}
			rep.Scene = inPath
			done := map[string]bool{}
			for _, id := range written {
				done[id] = true
			}
			for i := range rep.Objects {
				rep.Objects[i].Written = done[rep.Objects[i].Object]
			}
		}

		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			for _, o := range rep.Objects {
				if o.Skipped != "" {
					fmt.Fprintf(w, "%s: none (%s)\n", o.Object, o.Skipped)
					continue
				}
				shape := fmt.Sprintf("%d tris", o.Triangles)
				if o.Size != nil {
					shape = fmt.Sprintf("%s x %s x %s", clicore.FmtLen(o.Size[0]), clicore.FmtLen(o.Size[1]), clicore.FmtLen(o.Size[2]))
				}
				fmt.Fprintf(w, "%s: %s %s, %.0f%% of its volume, %.0f%% of its area\n", o.Object, o.Mode, shape, o.VolumeRatio*100, o.AreaRatio*100)
			}
			for _, p := range []string{rep.Output, rep.Scene} {
				if p != "" {
					fmt.Fprintf(w, "wrote %s\n", p)
				}
			}
			for _, o := range rep.Objects {
				if o.Model != "" {
					fmt.Fprintf(w, "wrote %s\n", o.Model)
				}
			}
		})
	}
}

// noOccluder is the error of an -o left unwritten because no object got an occluder: why the first has none, and the flag that lets it have one.
func noOccluder(objects []clicore.OccluderObject, mode, out string) diag.Diagnostic {
	d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeBuildFailed, Stage: diag.StageBuild, Message: fmt.Sprintf("no occluder to write into %s: the input draws no object", out)}
	if len(objects) == 0 {
		return d
	}
	o := objects[0]
	d.Object = o.Object
	d.Message = fmt.Sprintf("no occluder to write into %s: %s: %s", out, o.Object, o.Skipped)
	switch {
	case strings.HasPrefix(o.Skipped, "smaller than"):
		d.Fix = "pass a lower -min-size"
	case o.Skipped == "no interior cells" || strings.Contains(o.Skipped, "could not be verified"):
		d.Fix = "pass a lower -cell-size or -shrink"
		if mode == sceneobject.ObjectOccluderInnerHull {
			d.Fix = "pass a lower -shrink, or -mode voxel"
		}
	}
	return d
}
