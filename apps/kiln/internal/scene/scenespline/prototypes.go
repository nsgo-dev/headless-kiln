package scenespline

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"path"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Prototype is one distinct thing a scene draws, exported once, and the nodes that place it.
type Prototype struct {
	// Name is file-safe and unique among the scene's prototypes: the model's file name, narrowed node or mesh and material file, the primitive and material, or for other geometry the object drawing it, with a numeric suffix on a name an earlier prototype took.
	Name string
	// Source is the model path (with #node= or #mesh=) or primitive (primitive:<mesh>), and @ the material file, or mesh:<hash> for other geometry, as kiln instancer names prototypes.
	Source string
	// Nodes place the prototype, in document order: object nodes, array copies or the nodes of other geometry. The GLB is the first one's drawables at its origin.
	Nodes []*scene3d.Node
	// Objects names the placement of each of Nodes: its object, array copy or node.
	Objects []string
	// GLB is the binary glTF of the first placement's drawables, written by ExportGLB with that node at identity.
	GLB []byte
	// Report is what ExportGLB wrote into GLB and left out.
	Report scenemodel.ExportReport
	// Triangles counts the triangles of one placement.
	Triangles int
}

// ScenePrototypes splits what sc draws into prototypes: placements group as kiln instancer groups them, by model, node or mesh, primitive and material file, and within those by geometry and surface, so a tinted, deformed or retextured copy is a prototype of its own. Each prototype is exported once as a .glb of its first placement, whose node ExportGLB writes at identity; hidden objects are left out.
func ScenePrototypes(sc *sceneclothedit1.Scene) ([]Prototype, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("scene: nil built scene")
	}
	type group struct {
		proto     Prototype
		drawables map[*scene3d.Node][]*scenemodel.Drawable
	}
	var groups []*group
	byKey := map[string]*group{}
	classify := newPrototypeClassifier(sc)
	// placements holds each placement's drawables, which its geometry key needs in full before it can be grouped.
	type placement struct {
		p         drawablePrototype
		drawables []*scenemodel.Drawable
	}
	var order []*placement
	byNode := map[*scene3d.Node]*placement{}
	for di, d := range sc.Built.Drawables {
		p, ok := classify.InternalDrawable(di, d)
		if !ok {
			continue
		}
		pl := byNode[p.node]
		if pl == nil {
			pl = &placement{p: p}
			byNode[p.node] = pl
			order = append(order, pl)
		}
		pl.drawables = append(pl.drawables, d)
	}
	for _, pl := range order {
		key := pl.p.key + "|" + placementSignature(pl.p.node, pl.drawables, classify)
		g := byKey[key]
		if g == nil {
			g = &group{proto: Prototype{Source: pl.p.uri}, drawables: map[*scene3d.Node][]*scenemodel.Drawable{}}
			byKey[key] = g
			groups = append(groups, g)
		}
		g.proto.Nodes = append(g.proto.Nodes, pl.p.node)
		g.proto.Objects = append(g.proto.Objects, pl.p.name)
		g.drawables[pl.p.node] = pl.drawables
	}
	if len(groups) == 0 {
		return nil, errors.New("scene: nothing visible to export")
	}
	used := map[string]bool{}
	out := make([]Prototype, 0, len(groups))
	for _, g := range groups {
		base := prototypeName(g.proto.Source, g.proto.Objects[0])
		name := base
		for i := 2; used[strings.ToLower(name)]; i++ {
			name = fmt.Sprintf("%s_%d", base, i)
		}
		used[strings.ToLower(name)] = true
		g.proto.Name = name
		first := g.proto.Nodes[0]
		glb, rep, err := exportPlacementGLB(first, g.drawables[first])
		if err != nil {
			return nil, fmt.Errorf("scene: prototype %s: %w", name, err)
		}
		g.proto.GLB, g.proto.Report = glb, rep
		for _, d := range g.drawables[first] {
			for pi := range d.Parts {
				g.proto.Triangles += scenecore2.TriangleCount(d.Parts[pi].Mesh)
			}
		}
		out = append(out, g.proto)
	}
	return out, nil
}

// exportPlacementGLB exports drawables, which node and its model nodes draw, with node at identity: ExportGLB writes the nodes under a layer root by their local transforms, so for the export node's own transform is set aside.
func exportPlacementGLB(node *scene3d.Node, drawables []*scenemodel.Drawable) ([]byte, scenemodel.ExportReport, error) {
	local := node.Local
	node.SetLocal(math3d.TransformIdentity())
	defer node.SetLocal(local)
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": node},
		Objects:   map[string]*scene3d.Node{},
		Drawables: drawables,
	}
	return sceneexportglb.ExportGLB(b, nil)
}

// placementSignature hashes what a placement draws in its own frame: the geometry and surface of each drawable and where the drawable's node sits under the placement's node, composed from local transforms so every placement of one model hashes alike.
func placementSignature(node *scene3d.Node, drawables []*scenemodel.Drawable, c *prototypeClassifier) string {
	h := sha256.New()
	var buf [4]byte
	for _, d := range drawables {
		h.Write([]byte(drawableGeometrySignature(d, c.partNames, c.texCache)))
		for n := d.Node; n != nil && n != node; n = n.Parent() {
			t := n.Local
			for _, v := range []float32{t.Pos.X, t.Pos.Y, t.Pos.Z, t.Rot.X, t.Rot.Y, t.Rot.Z, t.Rot.W, t.Scale.X, t.Scale.Y, t.Scale.Z} {
				binary.LittleEndian.PutUint32(buf[:], math.Float32bits(v+0))
				h.Write(buf[:])
			}
		}
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// prototypeName is the file-safe name of a prototype from its source, falling back to the object of its first placement for other geometry.
func prototypeName(source, object string) string {
	var parts []string
	rest, material, _ := strings.Cut(source, "@")
	switch {
	case strings.HasPrefix(rest, "primitive:"):
		parts = append(parts, strings.TrimPrefix(rest, "primitive:"))
	case strings.HasPrefix(rest, "mesh:"):
		parts = append(parts, object)
	default:
		file, narrow, _ := strings.Cut(rest, "#")
		base := path.Base(file)
		for _, ext := range []string{".cad.yaml", ".sculpt.yaml", ".assembly.yaml"} {
			base = strings.TrimSuffix(base, ext)
		}
		parts = append(parts, strings.TrimSuffix(base, path.Ext(base)))
		if _, v, ok := strings.Cut(narrow, "="); ok {
			parts = append(parts, v)
		}
	}
	if material != "" {
		m := path.Base(material)
		m = strings.TrimSuffix(strings.TrimSuffix(m, ".yaml"), ".material")
		parts = append(parts, m)
	}
	return sanitizeInstancerNodeName(strings.Join(parts, "_"))
}
