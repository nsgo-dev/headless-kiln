package gnmesh

import (
	"errors"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Mesh Bevel's Affect Kind, as files saved from Blender 5.2 number it.
const bevelAffectEdges = 1

// meshBevel is Mesh Bevel on edges: the selected edges of each mesh, inside instances too, bevelled by blendgen.BevelMesh with the four offsets evaluated on each edge, its start and end its first and second vertex and its left face the one that runs from its start to its end, and Segments and Shape for the superellipse profile. The Vertex Face, Edge Face, Outer Edge and Mid Edge outputs mark the faces and edges BevelMesh marks. Affecting vertices, Miter and a custom Profile are errors, as are the meshes BevelMesh does not evaluate; the vertex and face order is not Blender's. Attributes carry over as the modifier carries them, but for each new vertex's point attributes, which are those of the vertex it is made from, as the node's are.
func meshBevel(x *gn.Exec) error {
	kind, err := x.Single("Affect Kind", gn.TMenu)
	if err != nil {
		return err
	}
	if kind.I[0] != bevelAffectEdges {
		return errors.New("Mesh Bevel affecting vertices is not evaluated")
	}
	keys := []string{"Selection", "Start Left Offset", "Start Right Offset", "End Left Offset", "End Right Offset", "Miter"}
	fs, err := fields(x, keys, []gn.Type{gn.TBool, gn.TFloat, gn.TFloat, gn.TFloat, gn.TFloat, gn.TBool})
	if err != nil {
		return err
	}
	segs, err := x.Single("Segments", gn.TInt)
	if err != nil {
		return err
	}
	shape, err := x.Single("Shape", gn.TFloat)
	if err != nil {
		return err
	}
	if profile, err := x.Geometry("Profile"); err != nil {
		return err
	} else if len(profile.Components()) > 0 {
		return errors.New("Mesh Bevel's custom profile is not evaluated")
	}
	names := [4]string{gn.NewAnonymous("Vertex Face"), gn.NewAnonymous("Edge Face"), gn.NewAnonymous("Outer Edge"), gn.NewAnonymous("Mid Edge")}
	err = meshOp(x, "Mesh", func(m *gn.Mesh) (*gn.Mesh, error) {
		sel, err := selected(m, gn.Edge, fs[0])
		if err != nil {
			return nil, err
		}
		miter, err := selected(m, gn.Edge, fs[5])
		if err != nil {
			return nil, err
		}
		var offs [4]*gn.Array
		for k := range offs {
			if offs[k], err = gn.NewContext(m, gn.Edge).EvalFull(fs[1+k]); err != nil {
				return nil, err
			}
		}
		opts := blendgen.BevelOptions{Segments: int(segs.I[0]), Shape: float64(shape.Float(0)), Material: -1, CopyPoints: true}
		for e, on := range sel {
			if !on {
				continue
			}
			if miter[e] {
				return nil, errors.New("Mesh Bevel's miter is not evaluated")
			}
			opts.Edges = append(opts.Edges, m.Edges[e])
			var w [4]float64
			for k := range w {
				w[k] = float64(offs[k].Float(e))
			}
			opts.Sides = append(opts.Sides, w)
		}
		bm := m.ToBlend()
		res, err := blendgen.BevelMesh(bm, opts)
		if err != nil {
			return nil, err
		}
		if w := res.Warning(); w != "" && x.Env.Differs != nil {
			x.Env.Differs("Mesh Bevel: " + w)
		}
		out := gn.FromBlend(res.Mesh)
		vf, ef := gn.NewArray(gn.TBool, out.Faces()), gn.NewArray(gn.TBool, out.Faces())
		for f, k := range res.Faces {
			vf.B[f], ef.B[f] = k == blendgen.BevelVertexFace, k == blendgen.BevelEdgeFace
		}
		oe, me := gn.NewArray(gn.TBool, len(out.Edges)), gn.NewArray(gn.TBool, len(out.Edges))
		copy(oe.B, res.Outer)
		copy(me.B, res.Mid)
		for k, a := range []*gn.Array{vf, ef, oe, me} {
			d := gn.Face
			if k >= 2 {
				d = gn.Edge
			}
			out.Set(&gn.Attribute{Name: names[k], Domain: d, DataType: gn.DBool, Data: a})
		}
		return out, nil
	})
	if err != nil {
		return err
	}
	for k, key := range []string{"Vertex Face", "Edge Face", "Outer Edge", "Mid Edge"} {
		x.SetField(key, gn.FromInput(gn.TBool, gn.NamedInput{Name: names[k], Type: gn.TBool}))
	}
	return nil
}
