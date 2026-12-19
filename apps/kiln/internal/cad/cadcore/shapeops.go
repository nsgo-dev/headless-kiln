package cadcore

import (
	"fmt"
	"math"
)

// DraftOptions tilts vertical faces for release from a mould pulled along +Y.
type DraftOptions struct {
	Faces FaceSelector
	// Angle in radians; a positive angle leans each face inward above Neutral and outward below it, so the part narrows upward.
	Angle float64
	// Neutral is the height (Y) at which the drafted faces keep their place.
	Neutral float64
}

// Draft tilts every selected vertical face about the line where it crosses the neutral plane, moving vertices only horizontally so top and bottom faces stay flat. A vertex shared with an unselected vertical face moves along that face, keeping it planar. It returns how many faces it tilted.
func Draft(m *PolyMesh, opts DraftOptions) (*PolyMesh, int, error) {
	sel := m.SelectFaces(opts.Faces)
	if len(sel) == 0 {
		return m, 0, nil
	}
	if math.Abs(opts.Angle) >= math.Pi/2-1e-6 {
		return nil, 0, fmt.Errorf("draft angle must be less than 90 degrees, got %g", opts.Angle*180/math.Pi)
	}
	norms := make([]Vec3, len(m.Faces))
	for fi, f := range m.Faces {
		norms[fi] = m.FaceNormalArea(f.Verts).Norm()
	}
	selected := make([]bool, len(m.Faces))
	for _, fi := range sel {
		if math.Abs(norms[fi].Y) > 1e-6 {
			c := m.faceCentroid(fi)
			return nil, 0, fmt.Errorf("draft tilts vertical faces, and the selected face at [%.4g, %.4g, %.4g] faces [%.3g, %.3g, %.3g]", c.X, c.Y, c.Z, norms[fi].X, norms[fi].Y, norms[fi].Z)
		}
		selected[fi] = true
	}
	canon := m.weldedVerts()
	incident := make(map[int][]int)
	touched := make(map[int]bool)
	for fi, f := range m.Faces {
		for _, vi := range f.Verts {
			cv := canon[vi]
			incident[cv] = append(incident[cv], fi)
			if selected[fi] {
				touched[cv] = true
			}
		}
	}
	tan := math.Tan(opts.Angle)
	out := m.Clone()
	moves := make(map[int]Vec3, len(touched))
	for cv := range touched {
		s := (m.Verts[cv].Y - opts.Neutral) * tan
		// Least squares in XZ: every incident vertical face's plane moves inward by s if selected and stays put if not.
		var a00, a01, a11, b0, b1 float64
		for _, fi := range incident[cv] {
			n := norms[fi]
			if math.Abs(n.Y) > 1e-6 {
				continue
			}
			t := 0.0
			if selected[fi] {
				t = -s
			}
			a00 += n.X * n.X
			a01 += n.X * n.Z
			a11 += n.Z * n.Z
			b0 += n.X * t
			b1 += n.Z * t
		}
		var d Vec3
		if det := a00*a11 - a01*a01; det > 1e-9*(a00+a11)*(a00+a11) {
			d = Vec3{(a11*b0 - a01*b1) / det, 0, (a00*b1 - a01*b0) / det}
		} else if tr := a00 + a11; tr > 0 {
			// Parallel faces only: move along their shared normal.
			d = Vec3{b0 / tr, 0, b1 / tr}
		}
		moves[cv] = d
	}
	for vi := range out.Verts {
		if d, ok := moves[canon[vi]]; ok {
			out.Verts[vi] = out.Verts[vi].Add(d)
		}
	}
	for fi, f := range out.Faces {
		moved := false
		for _, vi := range f.Verts {
			if _, ok := moves[canon[vi]]; ok {
				moved = true
				break
			}
		}
		if !moved {
			continue
		}
		out.Faces[fi].Surface = nil
		if n := out.FaceNormalArea(f.Verts); n.Dot(norms[fi]) <= 0 {
			c := m.faceCentroid(fi)
			return nil, 0, fmt.Errorf("draft folds the face at [%.4g, %.4g, %.4g] through itself", c.X, c.Y, c.Z)
		}
	}
	if rep := out.CheckTopology(); !rep.Watertight || rep.Volume <= 0 {
		return nil, 0, fmt.Errorf("draft produced invalid geometry (watertight=%v, volume=%g)", rep.Watertight, rep.Volume)
	}
	return out, len(sel), nil
}

// faceCentroid is the mean of face fi's vertices.
func (m *PolyMesh) faceCentroid(fi int) Vec3 {
	var c Vec3
	f := m.Faces[fi]
	for _, vi := range f.Verts {
		c = c.Add(m.Verts[vi])
	}
	return c.Scale(1 / float64(len(f.Verts)))
}

// OffsetSolid moves every face of m outward by d (inward when d < 0) along its normal, keeping the mesh's topology: each vertex moves to where its faces' offset planes meet. Faces keep no analytic surface, since their vertices leave it.
func OffsetSolid(m *PolyMesh, d float64) (*PolyMesh, error) {
	out := m.Clone()
	if d == 0 {
		return out, nil
	}
	canon := m.weldedVerts()
	norms := make([]Vec3, len(m.Faces))
	vertNorms := make(map[int][]Vec3)
	for fi, f := range m.Faces {
		n := m.FaceNormalArea(f.Verts).Norm()
		norms[fi] = n
		for _, vi := range f.Verts {
			vertNorms[canon[vi]] = append(vertNorms[canon[vi]], n)
		}
	}
	dirs := make(map[int]Vec3, len(vertNorms))
	for cv, ns := range vertNorms {
		dirs[cv] = planeOffsetDirection(ns)
	}
	for vi := range out.Verts {
		out.Verts[vi] = out.Verts[vi].Add(dirs[canon[vi]].Scale(d))
	}
	for fi, f := range out.Faces {
		out.Faces[fi].Surface = nil
		if n := out.FaceNormalArea(f.Verts); n.Dot(norms[fi]) <= 0 {
			return nil, fmt.Errorf("an offset of %g folds a face through itself; the part is thinner than that", d)
		}
	}
	if rep := out.CheckTopology(); rep.Volume <= 0 {
		return nil, fmt.Errorf("an offset of %g leaves no volume", d)
	}
	return out, nil
}

// hullSharpCos is the cosine of the dihedral angle past which a hull edge stays sharp under smooth shading.
var hullSharpCos = math.Cos(30 * math.Pi / 180)

// Hull returns the convex hull of every vertex of meshes as one watertight solid, its corners the input points themselves in double precision, however many there are. Faces are tagged top, bottom or sides by their normal, shaded smooth across edges flatter than 30 degrees.
func Hull(meshes []*PolyMesh) (*PolyMesh, error) {
	var pts []Vec3
	for _, m := range meshes {
		pts = append(pts, m.Verts...)
	}
	tris, err := QuickHull(pts)
	if err != nil {
		return nil, fmt.Errorf("hull: %v", err)
	}
	tri := NewPolyMesh()
	ids := make(map[int]int)
	vert := func(i int) int {
		if id, ok := ids[i]; ok {
			return id
		}
		id := tri.AddVert(pts[i])
		ids[i] = id
		return id
	}
	for _, t := range tris {
		tri.AddFace([]int{vert(t[0]), vert(t[1]), vert(t[2])}, "", true)
	}
	out := mergeCoplanarTriangles(tri)
	for fi, f := range out.Faces {
		n := out.FaceNormalArea(f.Verts).Norm()
		switch {
		case n.Y > 0.999:
			out.Faces[fi].Tag = "top"
		case n.Y < -0.999:
			out.Faces[fi].Tag = "bottom"
		default:
			out.Faces[fi].Tag = "sides"
		}
	}
	adj := buildAdjacency(out)
	for fi, f := range out.Faces {
		nv := len(f.Verts)
		for i := range nv {
			a, b := f.Verts[i], f.Verts[(i+1)%nv]
			for _, fj := range adj.edgeFaces[MakeEdgeKey(a, b)] {
				if fj > fi && adj.faceNorms[fi].Dot(adj.faceNorms[fj]) < hullSharpCos {
					out.SetEdgeSharp(a, b, 1.0)
				}
			}
		}
	}
	return out, nil
}
