package meshn

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/geonodes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/editkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshnodes"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// graphExt ends the name of a graph file.
const graphExt = ".geonodes.yaml"

var MeshnodesCommand = &clikit.Command{
	Name:    "meshnodes",
	Args:    "<graph" + graphExt + "> [model" + clikit.ModelArgExts + "]",
	Summary: "Make or edit a mesh with a node graph written in YAML: Blender's Geometry Nodes without Blender, on any model, keeping its materials, skeleton and morph targets",
	Note:    meshnodesExample,
	OutExts: []string{".glb", ".obj", ".stl", ".ply", ".3mf", ".step", ".fbx", ".dae", ".usda", ".usdc", ".usdz", ".yaml"},
	Define:  defineMeshnodes,
}

// meshnodesExample is a whole graph file and the commands an agent goes on with.
const meshnodesExample = `A graph that covers a model with cones, as spikes.geonodes.yaml:
  inputs: {model: geometry, density: {type: float, default: 40}}
  nodes:
    spots: {type: Distribute Points on Faces, in: {Mesh: input.model, Density: input.density}}
    spike: {type: Cone, in: {Vertices: 8, Radius Bottom: 0.03, Depth: 0.2}}
    placed: {type: Instance on Points, in: {Points: spots, Instance: spike, Rotation: spots.Rotation}}
    both: {type: Join Geometry, in: {Geometry: [input.model, placed]}}
  output: both
Run it: kiln meshnodes spikes.geonodes.yaml ball.glb -set density=80 -o out.glb
The file: kiln spec geonodes. Its nodes: -nodes distribute, -nodes 'Set Position', -nodes all. For one formula per vertex kiln meshformula is shorter.`

type meshnodesResult struct {
	clikit.Result
	Graph    string   `json:"graph,omitempty"`
	Input    string   `json:"input,omitempty"`
	Output   string   `json:"output,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	meshnodes.Report
	Nodes string `json:"nodes,omitempty"`
}

func defineMeshnodes(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out, part, from, nodes string
		frame                  int
		asJSON                 bool
	)
	set := map[string]string{}
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+"; with -from the graph file ending in .yaml, else stdout")
	fs.Func("set", "give an input of the graph a value, as `name=value`; repeat for more", func(v string) error {
		name, value, ok := strings.Cut(v, "=")
		if !ok || strings.TrimSpace(name) == "" {
			return fmt.Errorf("%q is not name=value", v)
		}
		set[strings.TrimSpace(name)] = strings.TrimSpace(value)
		return nil
	})
	fs.StringVar(&part, "part", "", "run the graph only on the parts whose node, object or material has this `name` or matches this glob pattern; with -from the object whose graph is written")
	fs.IntVar(&frame, "frame", 1, "`frame` at 24 a second that Scene Time reads and a Simulation zone, which starts at 1, is stepped to")
	fs.StringVar(&nodes, "nodes", "", "print the node types whose name holds this `word`, or everything about the one it names; all lists them")
	fs.StringVar(&from, "from", "", "write the Geometry Nodes graph of this .blend `file` as a graph file")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		doc := meshnodesResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "meshnodes"}}
		if nodes != "" {
			if len(args) > 0 || from != "" || out != "" {
				return clikit.Usagef("-nodes prints node types and goes without a graph or -o")
			}
			word := nodes
			if word == "all" {
				word = ""
			}
			text, ok := geonodes.Nodes(word)
			if !ok {
				return clikit.Usagef("-nodes: no node type has %q in its name; -nodes all lists them", nodes)
			}
			doc.Nodes = text
			if !asJSON {
				fmt.Fprint(a.Stdout, text)
			}
			return a.Finish(asJSON, &doc, &doc.Result)
		}
		if from != "" {
			if len(args) > 0 {
				return clikit.Usagef("-from takes the graph from the .blend file, so leave out %s", args[0])
			}
			if ext := strings.ToLower(filepath.Ext(out)); out != "" && ext != ".yaml" && ext != ".yml" {
				return clikit.Usagef("-from writes a graph file, so -o %q must end with .yaml", out)
			}
			return writeGraph(a, from, part, out, asJSON, &doc)
		}
		if len(args) == 0 || len(args) > 2 {
			return clikit.Usagef("meshnodes takes a graph file and, when the graph edits a model, the model, such as kiln meshnodes spikes%s ball.glb -o out.glb; kiln spec geonodes describes graph files", graphExt)
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("meshnodes needs -o <output.glb>")
		}
		if _, ok := clikit.MeshFormat(out); !ok {
			return clikit.Usagef("-o %q must end with %s", out, clikit.MeshFormatExts)
		}
		doc.Graph = args[0]
		data, err := os.ReadFile(args[0])
		if err != nil {
			return err
		}
		if ext := strings.ToLower(filepath.Ext(args[0])); ext != ".yaml" && ext != ".yml" {
			return clikit.Usagef("the first argument is the graph, a %s file, and %s is not one", graphExt, args[0])
		}
		dir, name := filepath.Split(args[0])
		if dir == "" {
			dir = "."
		}
		name, _, _ = strings.Cut(name, ".")
		load := func(path string) (*scenemodel.Built, error) {
			b, ds, err := editkit.Load(a, "meshnodes", path)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			return b, err
		}
		var model *scenemodel.Built
		if len(args) == 2 {
			doc.Input = args[1]
			if model, err = load(args[1]); err != nil {
				return err
			}
		}
		b, rep, err := meshnodes.Run(data, model, meshnodes.Options{Name: name, Set: set, Frame: frame, Part: strings.TrimSpace(part), Files: os.DirFS(dir), Model: func(path string) (*scenemodel.Built, error) {
			if !filepath.IsAbs(path) {
				path = filepath.Join(dir, filepath.FromSlash(path))
			}
			b, err := load(path)
			if errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("there is no file %s", path)
			}
			return b, err
		}})
		if err != nil {
			return clikit.Usagef("%s: %v", args[0], err)
		}
		doc.Report = rep
		for _, n := range rep.Notes {
			msg := n.Detail
			if n.Target != "" {
				msg = n.Target + ": " + msg
			}
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeModelDroppedContent, Stage: diag.StageBuild, File: args[0], Message: msg})
		}
		if doc.Output, doc.Sidecars, err = editkit.Save(a, b, out, &doc.Result); err != nil {
			return err
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d vertices, %d triangles", doc.Output, rep.Vertices, rep.Triangles)
			for _, c := range []struct {
				n         int
				one, many string
			}{{rep.Instances, "instance", "instances"}, {rep.Points, "point", "points"}} {
				if c.n == 1 {
					fmt.Fprintf(a.Stdout, ", 1 %s", c.one)
				} else if c.n > 1 {
					fmt.Fprintf(a.Stdout, ", %d %s", c.n, c.many)
				}
			}
			if model != nil && len(rep.Edited)+len(rep.Added) == 0 {
				fmt.Fprint(a.Stdout, ", nothing changed: the graph passes the model on as it is")
			}
			fmt.Fprintln(a.Stdout, ")")
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// writeGraph writes the graph of an object of the .blend file at path, the one part names when several have one.
func writeGraph(a *clikit.IO, path, part, out string, asJSON bool, doc *meshnodesResult) error {
	if !strings.EqualFold(filepath.Ext(path), ".blend") {
		return clikit.Usagef("-from takes a .blend file, not %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	doc.Input = path
	dir := filepath.Dir(path)
	sc, err := blend.ReadOptions(data, blend.Options{FileName: filepath.Base(path), Open: func(p string) ([]byte, error) {
		if rel, ok := strings.CutPrefix(p, "//"); ok {
			p = filepath.Join(dir, filepath.FromSlash(rel))
		}
		return os.ReadFile(p)
	}})
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	type graph struct {
		object string
		md     blend.Modifier
	}
	var graphs []graph
	var names []string
	for _, o := range sc.Objects {
		for _, md := range o.Modifiers {
			if md.Kind == "nodes" && md.Value.Get("node_group").Valid() && (part == "" || o.Name == part || md.Name == part) {
				graphs = append(graphs, graph{o.Name, md})
				if !slices.Contains(names, o.Name) {
					names = append(names, o.Name)
				}
			}
		}
	}
	switch {
	case len(graphs) == 0 && part != "":
		return clikit.Usagef("%s: no object or modifier %q has a Geometry Nodes graph", path, part)
	case len(graphs) == 0:
		return clikit.Usagef("%s: no object has a Geometry Nodes graph", path)
	case len(names) > 1:
		return clikit.Usagef("%s holds the graphs of several objects; name one with -part: %s", path, strings.Join(names, ", "))
	case len(graphs) > 1:
		var mods []string
		for _, g := range graphs {
			mods = append(mods, g.md.Name)
		}
		return clikit.Usagef("%s: %s has several graphs; name one with -part: %s", path, names[0], strings.Join(mods, ", "))
	}
	text, notes, err := geonodes.Decompile(graphs[0].md)
	if err != nil {
		return fmt.Errorf("%s: %s: %w", path, names[0], err)
	}
	for _, n := range notes {
		doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeModelDroppedContent, Stage: diag.StageBuild, File: path, Object: names[0], Message: n})
	}
	if out == "" {
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s", text)
		}
		doc.Graph = string(text)
		return a.Finish(asJSON, doc, &doc.Result)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(out, text, 0o644); err != nil {
		return err
	}
	doc.Output = out
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (the graph of %s)\n", out, names[0])
	}
	return a.Finish(asJSON, doc, &doc.Result)
}
