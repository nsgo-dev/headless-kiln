package blend

// The Data Transfer modifier. This file was written from the Blender manual (Modeling > Modifiers > Edit > Data Transfer) and from the weights, edges, faces and corners Blender's Python API reports for meshes evaluated with each setting, fitted numerically, without reference to Blender's source code.

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// The Data Transfer modifier's stored settings.
const (
	transferObjectSpace = 1
	transferMaxDistance = 2
	transferInvertGroup = 4
	transferVerts       = 1 << 28
	transferEdges       = 1 << 29
	transferCorners     = 1 << 30
	transferFaces       = 1 << 31

	transferGroupWeights = 1
	transferSharpEdges   = 1 << 8
	transferUV           = 1 << 24
	transferSmooth       = 1 << 25
	transferCornerColors = 3 << 28

	transferTopology      = 0xF000000
	transferNearestVertex = 0x1000110
	transferNearestEdge   = 0x2000120
	transferAllLayers     = -2
	transferLayersByName  = -2
	transferMixReplace    = 0
	transferMixAbove      = 1
	transferMixBelow      = 2
	transferMixMix        = 16
	transferMixAdd        = 17
	transferMixSub        = 18
	transferMixMul        = 19
)

// transferNames names the data types kiln does not transfer, by their bits, for the error that reports them. Seams, creases and bevel weights are not among them: kiln reads none of them, so transferring them changes nothing it makes.
var transferNames = []struct {
	bit  int64
	name string
}{{0x8010000, "vertex colours"}, {1 << 17, "custom normals"}}

// dataTransferModifier copies data from the source object's mesh, placed in the object's space unless Object Transform is off:
//
//   - vertex group weights, every source group into the object's group of the same name, by topology (vertex for vertex) or from the nearest source vertex, mixed into the weights by the mix mode and factor (times the vertex group's weight): replace, replace where the weight is at least or at most the factor, mix (towards the average), add, subtract and multiply;
//   - sharp edges, by topology or from the nearest source edge to each edge's midpoint, when the mesh has a sharp edge attribute;
//   - flat faces, UV maps and corner colour attributes (those of the same name) by topology;
//   - seams, edge creases and bevel weights, which kiln does not read, as nothing.
//
// Every other data type, mapping or option is an error.
func dataTransferModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	src := md.Objects["ob_source"]
	if src == nil || src.Mesh == nil || len(src.Mesh.Positions) == 0 {
		return m, nil
	}
	sm := src.Mesh
	flags, types := v.Int("flags"), v.Int("data_types")
	if flags&transferMaxDistance != 0 {
		return nil, errors.New("the maximum distance is not evaluated")
	}
	if v.Float("map_ray_radius") != 0 || v.Float("islands_precision") != 0 {
		return nil, errors.New("ray radius and island precision are not evaluated")
	}
	var unknown []string
	for _, t := range transferNames {
		if types&t.bit != 0 {
			unknown = append(unknown, t.name)
		}
	}
	if len(unknown) > 0 {
		return nil, fmt.Errorf("transferring %s is not evaluated", strings.Join(unknown, ", "))
	}
	xf := Identity()
	if flags&transferObjectSpace != 0 {
		inv, _ := o.World.Inverse()
		xf = inv.Mul(src.World)
	}
	srcPos := make([][3]float64, len(sm.Positions))
	for i := range srcPos {
		srcPos[i] = xf.Point(sm.pos(int32(i)))
	}
	mix, factor := v.Int("mix_mode"), v.Float("mix_factor")
	out := *m
	if flags&transferVerts != 0 && types&transferGroupWeights != 0 {
		vmap := v.Int("vmap_mode")
		var from []int32
		switch vmap {
		case transferTopology:
			if len(sm.Positions) != len(m.Positions) {
				return nil, errors.New("topology mapping needs as many source vertices")
			}
			from = make([]int32, len(m.Positions))
			for i := range from {
				from[i] = int32(i)
			}
		case transferNearestVertex:
			from = make([]int32, len(m.Positions))
			for i := range from {
				p, best := m.pos(int32(i)), math.Inf(1)
				for j, q := range srcPos {
					if d := len3(sub3(p, q)); d < best {
						best, from[i] = d, int32(j)
					}
				}
			}
		default:
			return nil, fmt.Errorf("vertex mapping %#x is not evaluated", vmap)
		}
		if !layersByName(v) {
			return nil, errors.New("only all source vertex groups by name are evaluated")
		}
		if mix != transferMixReplace && mix != transferMixAbove && mix != transferMixBelow && (mix < transferMixMix || mix > transferMixMul) {
			return nil, fmt.Errorf("mix mode %d is not evaluated", mix)
		}
		gw, _, hasGroup := groupMembers(o, m, v.String("defgrp_name"))
		t := m.weightTable()
		dst := groupNames(o, m)
		for sg, name := range groupNames(src, sm) {
			g := slices.Index(dst, name)
			if g < 0 {
				continue
			}
			for i := range m.Positions {
				var s float64
				if int(from[i]) < len(sm.Weights) {
					for _, w := range sm.Weights[from[i]] {
						if w.Group == sg {
							s = float64(w.Weight)
						}
					}
				}
				d, in := t.get(i, g)
				f := factor
				if hasGroup {
					x := gw[i]
					if flags&transferInvertGroup != 0 {
						x = 1 - x
					}
					f *= x
				}
				var r float64
				switch mix {
				case transferMixReplace:
					r = d + (s-d)*f
				case transferMixAbove:
					if !in || d < factor {
						continue
					}
					r = s
				case transferMixBelow:
					if d > factor {
						continue
					}
					r = s
				case transferMixMix:
					r = d + ((d+s)/2-d)*f
				case transferMixAdd:
					r = d + s*f
				case transferMixSub:
					r = d - s*f
				case transferMixMul:
					r = d + (d*s-d)*f
				}
				t.set(i, g, r)
			}
		}
		out.Weights = t
	}
	other := types & (transferSharpEdges | transferUV | transferSmooth | transferCornerColors)
	if other != 0 && (mix != transferMixReplace || factor < 1) {
		return nil, errors.New("mixing edge, face or corner data is not evaluated")
	}
	if flags&transferEdges != 0 && types&transferSharpEdges != 0 && m.SharpEdges != nil {
		emap := v.Int("emap_mode")
		sharp := make([]bool, len(m.Edges))
		switch emap {
		case transferTopology:
			if len(sm.Edges) != len(m.Edges) {
				return nil, errors.New("topology mapping needs as many source edges")
			}
			for e := range sharp {
				sharp[e] = sm.SharpEdges != nil && sm.SharpEdges[e]
			}
		case transferNearestEdge:
			for e, ev := range m.Edges {
				mid := scale3(add3(m.pos(ev[0]), m.pos(ev[1])), 0.5)
				best, at := math.Inf(1), -1
				for j, se := range sm.Edges {
					if d := len3(sub3(mid, closestOnSegment(mid, srcPos[se[0]], srcPos[se[1]]))); d < best {
						best, at = d, j
					}
				}
				sharp[e] = at >= 0 && sm.SharpEdges != nil && sm.SharpEdges[at]
			}
		default:
			return nil, fmt.Errorf("edge mapping %#x is not evaluated", emap)
		}
		out.SharpEdges = sharp
	}
	if flags&transferFaces != 0 && types&transferSmooth != 0 {
		if pmap := v.Int("pmap_mode"); pmap != transferTopology {
			return nil, fmt.Errorf("face mapping %#x is not evaluated", pmap)
		}
		if sm.Faces() != m.Faces() {
			return nil, errors.New("topology mapping needs as many source faces")
		}
		out.SharpFaces = nil
		if sm.SharpFaces != nil {
			out.SharpFaces = slices.Clone(sm.SharpFaces)
		}
	}
	if flags&transferCorners != 0 && types&(transferUV|transferCornerColors) != 0 {
		if lmap := v.Int("lmap_mode"); lmap != transferTopology {
			return nil, fmt.Errorf("corner mapping %#x is not evaluated", lmap)
		}
		if len(sm.CornerVerts) != len(m.CornerVerts) {
			return nil, errors.New("topology mapping needs as many source corners")
		}
		if types&transferUV != 0 {
			out.UVs = slices.Clone(m.UVs)
			for _, suv := range sm.UVs {
				if i := slices.IndexFunc(out.UVs, func(u UVMap) bool { return u.Name == suv.Name }); i >= 0 {
					out.UVs[i] = UVMap{Name: suv.Name, Data: slices.Clone(suv.Data)}
				}
			}
		}
		if types&transferCornerColors != 0 {
			out.Colors = slices.Clone(m.Colors)
			for _, sc := range sm.Colors {
				if !sc.Corner {
					continue
				}
				if i := slices.IndexFunc(out.Colors, func(c ColorAttribute) bool { return c.Name == sc.Name && c.Corner }); i >= 0 {
					out.Colors[i] = ColorAttribute{Name: sc.Name, Corner: true, Data: slices.Clone(sc.Data)}
				}
			}
		}
	}
	return &out, nil
}

// layersByName reports whether the modifier transfers every source vertex group into the group of the same name, the only layer selection kiln evaluates.
func layersByName(v Value) bool {
	src, dst := v.Floats("layers_select_src"), v.Floats("layers_select_dst")
	return len(src) > 0 && len(dst) > 0 && src[0] == transferAllLayers && dst[0] == transferLayersByName
}
