package cli

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneobject"
)

var occluderCommand = &command{
	name:    "occluder",
	args:    "<model.glb|.gltf|.obj|.stl|.scene.yaml>",
	summary: "Fit a conservative occluder inside each large object: an inscribed box, a clipped inner hull or a voxel mesh",
	define:  defineOccluder,
}

type occluderObject struct {
	sceneobject.ObjectOccluder
	// Model is the occluder model written for the object, when one was.
	Model string `json:"model,omitempty"`
	// Written reports whether -write-scene declared the occluder in the scene.
	Written bool `json:"written,omitempty"`
}

type occluderResult struct {
	result
	Input string `json:"input"`
	Mode  string `json:"mode"`
	// Output is the model written with its occluder node.
	Output string `json:"output,omitempty"`
	// Node names the occluder node in Output, for an object's modelNode.
	Node string `json:"node,omitempty"`
	// Scene is the scene file -write-scene rewrote.
	Scene   string           `json:"scene,omitempty"`
	Objects []occluderObject `json:"objects"`
}

func defineOccluder(a *app, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&assetRoot, "asset-root", "", assetRootUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("expected one model or scene path, got %d", len(args))
		}
		opts := sceneobject.ObjectOccluderOptions{Mode: mode, Shrink: shrink, MinSize: minSize, CellSize: cellSize}
		if err := sceneobject.NormalizeObjectOccluderOptions(opts); err != nil {
			return usagef("%v", strings.TrimPrefix(err.Error(), "occluder: "))
		}
		inPath := args[0]
		isModel := isMeshModel(inPath)
		meshMode := mode != sceneobject.ObjectOccluderBox
		switch {
		case isModel && writeScene:
			return usagef("-write-scene needs a scene; for a model, -o writes the occluder into the .glb")
		case isModel && assetRoot != "":
			return usagef("-asset-root needs a scene")
		case isModel && outPath != "" && !strings.EqualFold(filepath.Ext(outPath), ".glb"):
			return usagef("-o expects a .glb output path for a model, got %q", outPath)
		case !isModel && outPath != "" && !meshMode:
			return usagef("-o names the directory of occluder models, which -mode box does not write")
		case !isModel && writeScene && meshMode && outPath == "":
			return usagef("-mode %s with -write-scene needs -o, the directory of the occluder models the scene draws", mode)
		}

		rep := occluderResult{
			result:  result{Version: jsonVersion, Command: "occluder"},
			Input:   inPath,
			Mode:    mode,
			Objects: []occluderObject{},
		}
		var (
			sc   *sceneclothedit1.Scene
			ds   []diag.Diagnostic
			doc  *sceneformat.SceneDoc
			root string
			err  error
		)
		if isModel {
			sc, ds, err = loadMeshInput(inPath)
		} else {
			raw, rerr := os.ReadFile(inPath)
			if rerr != nil {
				return rerr
			}
			if doc, err = sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: inPath}); err != nil {
				return fmt.Errorf("parse scene %s: %w", inPath, err)
			}
			sc, ds, err = loadProjectScene(inPath, "", assetRoot)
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
			return a.finishReport(jsonOut, &rep, &rep.result, nil)
		}

		var object, node string
		if isModel {
			object = sanitizeFilePart(strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath)))
			node = sceneobject.OccluderNodeName
			opts.Skip = func(id string) string {
				if hasNodeNamed(sc.Built.Objects[id], node) {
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
			rep.Objects = append(rep.Objects, occluderObject{ObjectOccluder: oc})
		}

		if isModel && outPath != "" {
			var oc *sceneobject.ObjectOccluder
			for i := range occs {
				if occs[i].Object == object && occs[i].Mesh != nil {
					oc = &occs[i]
				}
			}
			// The object's entry says why it has none, and -o is left unwritten.
			if oc != nil {
				remove, err := sceneobject.AddOccluderNode(sc.Built, object, node, oc.Mesh)
				if err != nil {
					return err
				}
				data, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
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
		}

		refs := map[string]string{}
		if !isModel && meshMode && outPath != "" {
			for i := range rep.Objects {
				o := &rep.Objects[i]
				if o.Mesh == nil {
					continue
				}
				path := filepath.Join(outPath, sanitizeFilePart(o.Object)+".occluder.glb")
				ref := ""
				if writeScene {
					rel, err := relInside(root, path)
					if err != nil {
						return usagef("-o %q must be inside the scene's project directory %q so the scene can draw its models", outPath, root)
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
				return usagef("%v", strings.TrimPrefix(err.Error(), "occluder: "))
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

		return a.finishReport(jsonOut, &rep, &rep.result, func(w io.Writer) {
			for _, o := range rep.Objects {
				if o.Skipped != "" {
					fmt.Fprintf(w, "%s: none (%s)\n", o.Object, o.Skipped)
					continue
				}
				shape := fmt.Sprintf("%d tris", o.Triangles)
				if o.Size != nil {
					shape = fmt.Sprintf("%s x %s x %s", fmtLen(o.Size[0]), fmtLen(o.Size[1]), fmtLen(o.Size[2]))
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

// fmtLen formats a length with three decimals, trimmed.
func fmtLen(v float64) string {
	s := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.3f", v), "0"), ".")
	if s == "-0" || math.Abs(v) < 5e-4 {
		return "0"
	}
	return s
}

// relInside returns path relative to root, slash-separated, or an error when it is not inside root.
func relInside(root, path string) (string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absRoot, absPath)
	if err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("%s is not inside %s", path, root)
	}
	return filepath.ToSlash(rel), nil
}

// hasNodeNamed reports whether n or a descendant is named name.
func hasNodeNamed(n *scene3d.Node, name string) bool {
	if n == nil {
		return false
	}
	if n.Name == name {
		return true
	}
	for _, c := range n.Children() {
		if hasNodeNamed(c, name) {
			return true
		}
	}
	return false
}
