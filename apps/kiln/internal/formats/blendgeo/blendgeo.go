// Package blendgeo evaluates the Geometry Nodes modifiers of a .blend file: package gn reads the modifier's node tree and runs it on the object's mesh with Blender's field and attribute model, and the node packages under it evaluate the node types, each as Blender 5.2 does. A modifier whose tree has a node kiln does not evaluate is left to package blend, which recognises the Smooth by Angle asset, and is otherwise reported with the node it stopped at.
//
// Everything here was written from the Blender manual, its Python API and the values Blender itself evaluates for the fixtures testdata/gen makes, without reference to Blender's source code; the procedural functions come from package blendfunc's ports of Cycles (Apache-2.0).
package blendgeo

import (
	"errors"
	"maps"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gncurve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gnfunc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gngeom"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gngrease"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gnimage"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gnimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gnlist"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gnmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gnscene"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gnset"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gnstring"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gntool"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gnutil"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gnvolume"
)

// Nodes returns every node type kiln evaluates.
func Nodes() gn.Registry {
	all := gn.Nodes()
	for _, r := range []gn.Registry{gnfunc.Nodes(), gnutil.Nodes(), gngeom.Nodes(), gnmesh.Nodes(), gncurve.Nodes(), gnstring.Nodes(), gnlist.Nodes(), gnvolume.Nodes(), gnimport.Nodes(), gnimage.Nodes(), gntool.Nodes(), gnscene.Nodes(), gnset.Nodes(), gngrease.Nodes()} {
		maps.Copy(all, r)
	}
	return all
}

// env is the evaluation every modifier shares.
var env = &gn.Env{Nodes: Nodes()}

// Modifiers evaluates the Geometry Nodes modifier, by blend.Modifier.Kind as blend.Modifiers do the others.
var Modifiers = map[string]func(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error){
	"nodes": nodesModifier,
}

// timeNodes are the nodes whose output changes with the scene's frame: the Scene Time node, a simulation zone, which steps from frame to frame, and a Bake node, which reads its bake at the frame.
var timeNodes = map[string]bool{"GeometryNodeInputSceneTime": true, "GeometryNodeSimulationInput": true, "GeometryNodeSimulationOutput": true, "GeometryNodeBake": true}

// NextStep is gn.NextStep: the first frame a modifier with a simulation zone that has no bake must be evaluated at to reach its scene's frame.
func NextStep(o *blend.Object, md blend.Modifier) (int, bool) { return gn.NextStep(o, md) }

// UsesTime reports whether Geometry Nodes modifier md's node group, or a group it nests, holds a node whose output changes with the scene's frame (timeNodes), so the modifier can change from frame to frame by itself.
func UsesTime(md blend.Modifier) bool { return holds(md, timeNodes) }

// Cuts reports whether Geometry Nodes modifier md's node group, or a group it nests, holds a Mesh Boolean node.
func Cuts(md blend.Modifier) bool {
	return holds(md, map[string]bool{"GeometryNodeMeshBoolean": true})
}

// holds reports whether Geometry Nodes modifier md's node group, or a group it nests, holds a node of nodes that is not muted.
func holds(md blend.Modifier, nodes map[string]bool) bool {
	group := md.Value.Get("node_group")
	if !group.Valid() {
		return false
	}
	t, err := gn.ReadTree(group)
	if err != nil {
		return false
	}
	seen := map[*gn.Tree]bool{}
	var uses func(t *gn.Tree) bool
	uses = func(t *gn.Tree) bool {
		if t == nil || seen[t] {
			return false
		}
		seen[t] = true
		for _, n := range t.Nodes {
			if (!n.Muted && nodes[n.Idname]) || uses(n.Group) {
				return true
			}
		}
		return false
	}
	return uses(t)
}

// nodesModifier runs the modifier's node tree. A tree with a node kiln does not evaluate goes to package blend's evaluator, which knows the Smooth by Angle asset; when that does not know it either, the error names the node and wraps blend.ErrNodeGroup, as it does for a tree without a geometry output, which Blender evaluates to an empty mesh with a warning and kiln reports, keeping the mesh.
func nodesModifier(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	out, err := gn.EvalModifier(env, o, m, md)
	if errors.Is(err, gn.ErrNoGeometry) {
		return nil, unsupported{err}
	}
	if err == nil || !gn.IsUnsupported(err) {
		return out, err
	}
	if fallback := blend.Modifiers["nodes"]; fallback != nil {
		if out, ferr := fallback(o, m, md); ferr == nil {
			return out, nil
		}
	}
	return nil, unsupported{err}
}

// unsupported reads as the node kiln stopped at and is blend.ErrNodeGroup.
type unsupported struct{ err error }

func (u unsupported) Error() string   { return u.err.Error() }
func (u unsupported) Unwrap() []error { return []error{blend.ErrNodeGroup, u.err} }
