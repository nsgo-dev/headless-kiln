// Package meshnodes runs a node graph written in YAML (package geonodes) on a model, or by itself: the model becomes one mesh, the graph runs on it as Blender's Geometry Nodes modifier does, and what comes out goes back to the meshes of the model it came from, with their materials, skeleton, skin weights and morph targets. What the graph makes beside them, and its instances and points, become nodes of their own.
package meshnodes

import (
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/geonodes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Options are what a graph runs with.
type Options struct {
	// Name names the node of what the graph makes itself, and Set and Frame are those of geonodes.Options.
	Name  string
	Set   map[string]string
	Frame int
	// Part limits the graph to the parts of the model whose node, object or material has this name or matches this glob pattern; "" is all of them.
	Part string
	// Files holds the graph's directory, which the images it names are read from.
	Files fs.FS
	// Model loads the model file of an object the graph names.
	Model func(name string) (*scenemodel.Built, error)
}

// Note is something of the model or the graph that did not come through as it was, or does nothing.
type Note struct {
	Target string
	Detail string
}

// Report is what a run made.
type Report struct {
	// Vertices and Triangles count the model after the graph, instances counted once each.
	Vertices  int `json:"vertices"`
	Triangles int `json:"triangles"`
	// Edited names the nodes of the model whose meshes the graph changed, and Added the nodes it added; Instances and Points count what it placed.
	Edited    []string `json:"edited,omitempty"`
	Added     []string `json:"added,omitempty"`
	Instances int      `json:"instances,omitempty"`
	Points    int      `json:"points,omitempty"`
	Skinned   bool     `json:"skinned,omitempty"`
	// MorphTargets counts the morph targets the graph was run for.
	MorphTargets int    `json:"morphTargets,omitempty"`
	Notes        []Note `json:"-"`
}

// Run runs the graph file data on model, or by itself when model is nil, and returns the model it makes: model itself, edited, unless it was nil. An error leaves model as it was.
func Run(data []byte, model *scenemodel.Built, opts Options) (*scenemodel.Built, Report, error) {
	r := &runner{opts: opts, model: model, lib: newLibrary()}
	if opts.Name == "" {
		r.opts.Name = "graph"
	}
	var slots []string
	if model != nil {
		// The names the materials have in the graph are those join gives them, in its order.
		plan, err := join(model, opts.Part, &blend.Mesh{}, r.lib)
		if err != nil {
			return nil, r.rep, err
		}
		if len(plan.sources) == 0 {
			if opts.Part != "" {
				return nil, r.rep, fmt.Errorf("-part %q matches no part of the model", opts.Part)
			}
			return nil, r.rep, errors.New("the model has no visible mesh for the graph")
		}
		for _, mt := range plan.mesh.Materials {
			slots = append(slots, mt.Name)
		}
	}
	g, err := geonodes.Compile(data, geonodes.Options{Set: opts.Set, Materials: slots, Frame: opts.Frame})
	if err != nil {
		return nil, r.rep, err
	}
	switch {
	case g.Takes && model == nil:
		return nil, r.rep, errors.New("the graph takes geometry: name the model it runs on")
	case !g.Takes && model != nil:
		return nil, r.rep, errors.New("the graph has no geometry input, so it cannot take a model: add one under inputs, such as \"model: {type: geometry}\", or leave the model out")
	}
	r.objects = g.Objects
	files := opts.Files
	if files == nil {
		files = fstest.MapFS{}
	}
	glb, imported, err := sceneimport.ConvertBlend(g.Blend, files, ".", sceneimport.BlendOptions{Pose: sceneimport.PoseCurrent, Prepare: r.prepare})
	if err != nil {
		return nil, r.rep, trim(err)
	}
	for _, w := range g.Warnings {
		r.rep.Notes = append(r.rep.Notes, Note{Detail: w})
	}
	for _, d := range imported.Dropped {
		target := d.Target
		if target == geonodes.ObjectName {
			target = ""
		}
		r.rep.Notes = append(r.rep.Notes, Note{Target: target, Detail: d.Detail})
	}
	r.rep.Points = imported.Points
	var added *scenemodel.Built
	if imported.Draws() {
		if added, err = r.load(glb); err != nil {
			return nil, r.rep, err
		}
	}
	if added == nil && !r.leaves() {
		return nil, r.rep, errors.New("the graph leaves nothing to draw: make its nodes the output one at a time to see where the geometry goes")
	}
	if err := r.write(); err != nil {
		return nil, r.rep, err
	}
	out := model
	if out == nil {
		out = added
	} else if added != nil {
		if err := attach(out, added); err != nil {
			return nil, r.rep, err
		}
	}
	seen := map[*scene3d.Node]bool{}
	for _, d := range out.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			r.rep.Vertices += len(d.Parts[i].Mesh.Positions)
			r.rep.Triangles += meshfaces.Triangles(&d.Parts[i].Mesh)
		}
		if d.Node != nil && r.added[d.Node] && !seen[d.Node] {
			seen[d.Node] = true
			r.rep.Added = append(r.rep.Added, d.Node.Name)
		}
	}
	return out, r.rep, nil
}

// leaves reports whether the model still has a mesh after the edits.
func (r *runner) leaves() bool {
	if r.model == nil {
		return false
	}
	for _, d := range r.model.Drawables {
		if d == nil {
			continue
		}
		left := len(d.Parts)
		for _, e := range r.edits {
			if e.s.d == d {
				left += len(e.parts) - len(e.s.parts)
			}
		}
		if left > 0 {
			return true
		}
	}
	return len(r.model.PointClouds)+len(r.model.Lines) > 0
}

// trim takes the words off err that speak of a .blend file, which the user has none of.
func trim(err error) error {
	return errors.New(strings.TrimPrefix(err.Error(), "scene: "))
}

type runner struct {
	opts    Options
	model   *scenemodel.Built
	lib     *library
	objects []geonodes.Object
	rep     Report
	edits   []edit
	added   map[*scene3d.Node]bool
}

// edit is what a drawable of the model becomes.
type edit struct {
	s     *source
	parts []newPart
}

// prepare gives the scene of a compiled graph its meshes, runs the graph and leaves on the graph's object only what does not go back to the model's meshes.
func (r *runner) prepare(sc *blend.Scene) error {
	var graph *blend.Object
	for _, o := range sc.Objects {
		if o.Name == geonodes.ObjectName {
			graph = o
		}
	}
	if graph == nil || graph.Mesh == nil || len(graph.Modifiers) != 1 {
		return errors.New("the compiled graph lost its object")
	}
	if err := r.fill(sc, graph.Mesh); err != nil {
		return err
	}
	md := graph.Modifiers[0]
	warned := map[string]bool{}
	md.Scene = sc
	md.Warn = func(detail string) {
		if !warned[detail] {
			warned[detail] = true
			r.rep.Notes = append(r.rep.Notes, Note{Detail: detail})
		}
	}
	given := graph.Mesh
	var j *joined
	if r.model != nil {
		var err error
		if j, err = join(r.model, r.opts.Part, graph.Mesh, r.lib); err != nil {
			return err
		}
		r.rep.Notes = append(r.rep.Notes, j.notes...)
		given = j.mesh
		// The slots of the file's mesh are the model's materials and then the graph's.
		given.Materials = graph.Mesh.Materials
	}
	res, err := blendgeo.Modifiers["nodes"](graph, given, md)
	if err != nil {
		return fmt.Errorf("the graph stops: %w", err)
	}
	graph.Modifiers = nil
	r.rep.Instances = len(res.Instances)
	rest := *res
	rest.Name = r.opts.Name
	if j != nil {
		res = withGroups(res, j.mesh)
		by := facesOf(res, len(j.sources))
		sh := newShape(res)
		r.rep.MorphTargets = j.targets
		for t := range j.targets {
			quiet := md
			quiet.Warn = nil
			m, err := blendgeo.Modifiers["nodes"](graph, j.target(t), quiet)
			if err != nil {
				return fmt.Errorf("the graph stops on morph target %d: %w", t+1, err)
			}
			if !sh.addTarget(t, m) {
				r.rep.Notes = append(r.rep.Notes, Note{Detail: fmt.Sprintf("the graph makes other vertices of morph target %d than of the rest shape, so the target moves the new vertices as it moved the old ones around them", t+1)})
			}
		}
		same := newShape(j.mesh)
		for t := range j.targets {
			same.addTarget(t, j.target(t))
		}
		was := facesOf(j.mesh, len(j.sources))
		for i, s := range j.sources {
			r.rep.Skinned = r.rep.Skinned || s.skinned
			after, err := sh.parts(s, by[i+1], r.lib)
			if err != nil {
				return err
			}
			before, err := same.parts(s, was[i+1], r.lib)
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(before, after) {
				r.edits = append(r.edits, edit{s, after})
			}
		}
		carried := rest
		rest = *pick(res, by[0])
		rest.Name = carried.Name
		rest.Instances, rest.Points, rest.Curves, rest.LeftOut = carried.Instances, carried.Points, carried.Curves, carried.LeftOut
		if r.rep.Skinned && len(rest.Instances)+len(by[0]) > 0 {
			r.rep.Notes = append(r.rep.Notes, Note{Detail: "what the graph adds beside the skinned mesh stands still while the skeleton moves; send instances on the mesh through Realize Instances and join them to it to give them its weights"})
		}
	}
	for _, what := range rest.LeftOut {
		r.rep.Notes = append(r.rep.Notes, Note{Detail: "left out: " + what})
	}
	if c := rest.Curves; c != nil && len(c.Offsets) > 1 {
		r.rep.Notes = append(r.rep.Notes, Note{Detail: "the graph's output has curves (" + strconv.Itoa(len(c.Offsets)-1) + "), which draw nothing: give them a surface with Curve to Mesh and a Curve Circle as its profile"})
	}
	rest.LeftOut, rest.VertexGroups, rest.Weights, rest.Curves = nil, nil, nil, nil
	// The object's slots are those of its mesh, which the graph changes.
	graph.Mesh, graph.Materials = &rest, rest.Materials
	return nil
}

// fill gives the objects the graph names the meshes of their models.
func (r *runner) fill(sc *blend.Scene, shell *blend.Mesh) error {
	f := sc.Value.File()
	for _, o := range r.objects {
		if o.Model == "" {
			continue
		}
		if r.opts.Model == nil {
			return fmt.Errorf("line %d: object %s: no models can be read here", o.Line, o.Name)
		}
		b, err := r.opts.Model(o.Model)
		if err != nil {
			return fmt.Errorf("line %d: object %s: %w", o.Line, o.Name, err)
		}
		j, err := join(b, "", shell, r.lib)
		if err != nil {
			return fmt.Errorf("line %d: object %s: %w", o.Line, o.Name, err)
		}
		if len(j.sources) == 0 {
			return fmt.Errorf("line %d: object %s: %s has no mesh", o.Line, o.Name, o.Model)
		}
		for _, bl := range f.BlocksByCode("OB\x00\x00") {
			v := f.View(bl)
			if v.IDName() != o.Name {
				continue
			}
			ob := sc.Object(v)
			m := j.mesh
			m.Name = o.Name
			// The model's joints and the marks of its parts are its own.
			m.VertexGroups, m.Weights = nil, nil
			m.Attributes = slices.DeleteFunc(m.Attributes, func(a blend.Attribute) bool { return strings.HasPrefix(a.Name, blend.SkinGroup) })
			ob.Mesh, ob.Materials = m, m.Materials
		}
	}
	return nil
}

// withGroups returns m with the vertex groups of the mesh the graph was given, read from its attributes when the graph made it of another mesh.
func withGroups(m, given *blend.Mesh) *blend.Mesh {
	if len(given.VertexGroups) == 0 || slices.Equal(m.VertexGroups, given.VertexGroups) && m.Weights != nil {
		return m
	}
	out := *m
	out.VertexGroups = given.VertexGroups
	out.Weights = make([][]blend.Weight, len(m.Positions))
	for g, name := range given.VertexGroups {
		a := attribute(m, name)
		if a == nil || a.Domain != "point" || a.Components != 1 {
			continue
		}
		for v, w := range a.Values {
			if w > 0 {
				out.Weights[v] = append(out.Weights[v], blend.Weight{Group: g, Weight: w})
			}
		}
	}
	return &out
}

// pick returns the faces of m listed with the vertices they use.
func pick(m *blend.Mesh, faces []int32) *blend.Mesh {
	d := blend.Derived{FaceOffsets: []int32{0}, FaceSource: faces}
	to := map[int32]int32{}
	for _, f := range faces {
		a, b := m.Face(int(f))
		for c := a; c < b; c++ {
			v := m.CornerVerts[c]
			i, ok := to[v]
			if !ok {
				i = int32(len(d.Verts))
				to[v] = i
				d.Verts = append(d.Verts, v)
			}
			d.CornerVerts = append(d.CornerVerts, i)
			d.CornerSource = append(d.CornerSource, int32(c))
		}
		d.FaceOffsets = append(d.FaceOffsets, int32(len(d.CornerVerts)))
	}
	index := map[[2]int32]int32{}
	for e, v := range m.Edges {
		index[edgeKey(v[0], v[1])] = int32(e)
	}
	d.Edges = edges(&blend.Mesh{FaceOffsets: d.FaceOffsets, CornerVerts: d.CornerVerts})
	for _, e := range d.Edges {
		src := int32(-1)
		if i, ok := index[edgeKey(d.Verts[e[0]], d.Verts[e[1]])]; ok {
			src = i
		}
		d.EdgeSource = append(d.EdgeSource, src)
	}
	return m.Derive(d)
}

// write stores the edits in the model.
func (r *runner) write() error {
	for _, e := range r.edits {
		d := e.s.d
		weights := d.MorphWeights()
		if len(d.LODNodes) > 0 || slices.ContainsFunc(d.Parts, func(p scenemodel.Part) bool { return len(p.LODs) > 1 }) {
			r.rep.Notes = append(r.rep.Notes, Note{Target: d.Node.Name, Detail: "its coarser detail levels showed the shape before the graph and are left out; kiln lodgen makes new ones"})
			for _, ln := range d.LODNodes {
				if ln.Node != nil && ln.Node != d.Node && ln.Node.Parent() != nil {
					ln.Node.Parent().RemoveChild(ln.Node)
				}
			}
			d.LODNodes = nil
			for i := range d.Parts {
				d.Parts[i].LODs = nil
			}
		}
		var parts []scenemodel.Part
		for pi := range d.Parts {
			if !slices.Contains(e.s.parts, pi) {
				parts = append(parts, d.Parts[pi])
			}
		}
		first := len(parts)
		for _, np := range e.parts {
			parts = append(parts, np.part)
		}
		d.Parts = parts
		r.rep.Edited = append(r.rep.Edited, d.Node.Name)
		if len(parts) == 0 {
			r.model.Drawables = slices.DeleteFunc(r.model.Drawables, func(o *scenemodel.Drawable) bool { return o == d })
			continue
		}
		r.model.GeometryChanged(d)
		for i, np := range e.parts {
			if len(np.morphs) > 0 {
				if err := d.SetMorphTargets(first+i, np.morphs); err != nil {
					return fmt.Errorf("%s morph targets: %w", d.Node.Name, err)
				}
			}
		}
		if len(e.s.morphs) > 0 && weights != nil {
			if err := d.SetMorphWeights(weights); err != nil {
				return err
			}
		}
	}
	return nil
}

// load reads what the importer made of the graph's own geometry, its materials those of the models they came from.
func (r *runner) load(glb []byte) (*scenemodel.Built, error) {
	const id = "graph"
	sc, _, err := sceneclothedit1.LoadBytes("_kiln_graph.scene.yaml", scenecore8.WrapModelYAML(id, id, id+".glb"), scenecore2.LoadOptions{FS: fstest.MapFS{id + ".glb": {Data: glb}}})
	if err != nil {
		return nil, err
	}
	if sc == nil || sc.Built == nil {
		return nil, errors.New("what the graph makes cannot be read back")
	}
	b := sc.Built
	r.added = map[*scene3d.Node]bool{}
	fresh := map[uint32]uint32{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil {
			d.Node.Name = strings.Replace(d.Node.Name, geonodes.ObjectName, r.opts.Name, 1)
			d.MeshName = strings.Replace(d.MeshName, geonodes.ObjectName, r.opts.Name, 1)
			r.added[d.Node] = true
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			name := p.Material.Name
			if name == "" {
				name = p.SourceMaterialName()
			}
			if known, ok := r.lib.parts[name]; ok {
				p.Material, p.MaterialID, p.Variants = known.Material, known.MaterialID, known.Variants
				continue
			}
			nid, ok := fresh[p.MaterialID]
			if !ok {
				nid = r.lib.next
				r.lib.next++
				fresh[p.MaterialID] = nid
			}
			p.MaterialID = nid
		}
	}
	// The importer writes a mesh for every instance; those that are the same are one, as Blender's are.
	type size struct{ vertices, indices int }
	same := map[size][]*scenemodel.Part{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			k := size{len(p.Mesh.Positions), len(p.Mesh.Indices)}
			at := slices.IndexFunc(same[k], func(q *scenemodel.Part) bool {
				return reflect.DeepEqual(q.Mesh, p.Mesh) && slices.Equal(q.VertexColors, p.VertexColors)
			})
			if at >= 0 {
				p.MeshID, p.Mesh, p.VertexColors = same[k][at].MeshID, same[k][at].Mesh, same[k][at].VertexColors
			} else {
				same[k] = append(same[k], p)
			}
		}
	}
	return b, nil
}

// attach moves what from draws into b.
func attach(b, from *scenemodel.Built) error {
	root := b.Layers["main"]
	if root == nil {
		var names []string
		for name := range b.Layers {
			names = append(names, name)
		}
		if len(names) == 0 {
			return errors.New("the model has no layer to add to")
		}
		root = b.Layers[slices.Min(names)]
	}
	for _, name := range sortedKeys(from.Layers) {
		for _, n := range slices.Clone(from.Layers[name].Children()) {
			if err := n.SetParent(root, true); err != nil {
				return err
			}
		}
	}
	// IDs count from 0, and those of from go on after b's.
	var mesh uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			mesh = max(mesh, d.Parts[i].MeshID+1)
			for _, lv := range d.Parts[i].LODs {
				mesh = max(mesh, lv.MeshID+1)
			}
		}
	}
	for _, d := range from.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			d.Parts[i].MeshID += mesh
		}
		b.Drawables = append(b.Drawables, d)
	}
	for _, name := range sortedKeys(from.Objects) {
		if b.Objects != nil && b.Objects[name] == nil {
			b.Objects[name] = from.Objects[name]
		}
	}
	b.PointClouds = append(b.PointClouds, from.PointClouds...)
	b.Lines = append(b.Lines, from.Lines...)
	b.Meshes = max(b.Meshes, int(mesh)) + from.Meshes
	b.Materials += from.Materials
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
