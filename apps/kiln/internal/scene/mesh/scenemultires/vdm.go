package scenemultires

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// VDMSpace is the frame a vector displacement map stores its vectors in.
type VDMSpace string

const (
	// VDMTangent stores each vector along the subdivided cage's MikkTSpace tangent, bitangent and normal in R, G and B, as sculpting tools' tangent-space maps do.
	VDMTangent VDMSpace = "tangent"
	// VDMObject stores each vector in the part's own space.
	VDMObject VDMSpace = "object"
)

// ParseVDMSpace parses a VDMSpace name; empty means tangent.
func ParseVDMSpace(s string) (VDMSpace, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", string(VDMTangent):
		return VDMTangent, nil
	case string(VDMObject):
		return VDMObject, nil
	}
	return "", fmt.Errorf("unknown vector displacement space %q (valid: tangent, object)", s)
}

// VDMMargin is how many texels BakeVDM grows every UV chart by, so bilinear sampling near a chart's edge never reads an empty texel.
const VDMMargin = scenesculpt.ColorTextureDilation

// VDM is a vector displacement map: an offset per texel over the cage's UVs, from the cage subdivided Level times to the layer's surface at that level. Texel (x, y) is centred on UV ((x + 0.5) / Size, (y + 0.5) / Size), with V growing down the image.
type VDM struct {
	Size  int
	Space VDMSpace
	// Pix holds three values per texel, row by row.
	Pix []float32
	// Covered marks the texels a UV chart covers, grown by VDMMargin.
	Covered []bool
}

// VDMReport describes a baked vector displacement map.
type VDMReport struct {
	Level int      `json:"level"`
	Size  int      `json:"size"`
	Space VDMSpace `json:"space"`
	// Coverage is the share of texels whose centres a UV triangle covers, before the charts are grown.
	Coverage float64 `json:"coverage"`
	// MaxDisplacement is the longest vector in the map, in the part's units.
	MaxDisplacement float64 `json:"maxDisplacement"`
	// MeanRoundTripError and MaxRoundTripError are the mean and largest distance, in metres, between the level and the subdivided cage displaced by the map as ApplyVDM displaces it.
	MeanRoundTripError float64 `json:"meanRoundTripError"`
	MaxRoundTripError  float64 `json:"maxRoundTripError"`
}

// vertexFrames is the frame each vertex of the smooth level m stores its map vector in: MikkTSpace's tangent made orthogonal to the vertex normal, the bitangent signed by the tangent's handedness and the normal, for tangent space; the part's axes for object space.
func vertexFrames(m render3d.Mesh, space VDMSpace) (t, b, n [][3]float64, err error) {
	nv := len(m.Positions)
	t, b, n = make([][3]float64, nv), make([][3]float64, nv), make([][3]float64, nv)
	if space == VDMObject {
		for v := range nv {
			t[v], b[v], n[v] = [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}
		}
		return t, b, n, nil
	}
	tm := render3d.Mesh{Positions: m.Positions, Normals: m.Normals, UVs: m.UVs, Indices: m.Indices}
	if err := scenemesh.MikkTSpaceTangents(&tm); err != nil {
		return nil, nil, nil, err
	}
	if len(tm.Tangents) != nv {
		return nil, nil, nil, errors.New("tangent generation changed the vertex count")
	}
	for v := range nv {
		n[v] = scenecore3.V64(m.Normals[v])
		tg := tm.Tangents[v]
		e := [3]float64{float64(tg.X), float64(tg.Y), float64(tg.Z)}
		tt, ok := unit(scenecore3.Sub3(e, scale(n[v], scenecore3.Dot3(e, n[v]))))
		if !ok {
			tt = perpendicular(n[v])
		}
		t[v] = tt
		b[v] = scenecore3.Cross3(n[v], tt)
		if tg.W < 0 {
			b[v] = scale(b[v], -1)
		}
	}
	return t, b, n, nil
}

// vdmPart is one cage part's smooth level, the vertex frames of the map and its UVs.
type vdmPart struct {
	cp      cagePart
	smooth  render3d.Mesh
	t, b, n [][3]float64
}

// vdmParts subdivides every part of parts level times with no displacement and frames its vertices in space, refusing parts without UVs.
func vdmParts(parts []cagePart, level int, space VDMSpace) ([]vdmPart, error) {
	out := make([]vdmPart, len(parts))
	for i, cp := range parts {
		base := baseMesh(cp.part())
		if len(base.UVs) != len(base.Positions) {
			return nil, fmt.Errorf("multires: cage %s part %d has no UVs, which a vector displacement map is laid out over; unwrap the cage first (kiln mesh -unwrap-uv)", cp.d.Object, cp.pi)
		}
		smooth, err := smoothMesh(base, level, cp.d.Object, cp.pi)
		if err != nil {
			return nil, err
		}
		t, b, n, err := vertexFrames(smooth, space)
		if err != nil {
			return nil, fmt.Errorf("multires: tangents of %s part %d: %w", cp.d.Object, cp.pi, err)
		}
		out[i] = vdmPart{cp: cp, smooth: smooth, t: t, b: b, n: n}
	}
	return out, nil
}

// checkVDMLayout refuses cage UVs a map cannot hold one vector per point of the surface for: UVs outside 0 to 1, which sampling clamps to the map's edge, and UV triangles that overlap at a texel centre, such as mirrored halves or parts sharing one square, where the last triangle drawn would overwrite the others' vectors. A texel centre on an edge two triangles share is not an overlap. Loop subdivision interpolates UVs linearly within each cage triangle, so checking the cage's triangles checks every level's.
func checkVDMLayout(vps []vdmPart, size int) error {
	const uvEps, interiorEps = 1e-6, 1e-6
	fs := float64(size)
	owner := make([]int32, size*size)
	var ownerPart []int
	for i, vp := range vps {
		m := baseMesh(vp.cp.part())
		for _, uv := range m.UVs {
			if !(uv.X >= -uvEps && uv.X <= 1+uvEps && uv.Y >= -uvEps && uv.Y <= 1+uvEps) {
				return fmt.Errorf("multires: cage %s part %d has a UV (%g, %g) outside 0 to 1, which a vector displacement map cannot hold; lay the UVs out within 0 to 1 (kiln mesh -unwrap-uv)", vp.cp.d.Object, vp.cp.pi, uv.X, uv.Y)
			}
		}
		n := len(m.Positions) / 3
		if len(m.Indices) > 0 {
			n = len(m.Indices) / 3
		}
		for t := range n {
			at := scenesculpt.AtlasTri{Mesh: i, Tri: t}
			for k := range 3 {
				at.Idx[k] = 3*t + k
				if len(m.Indices) > 0 {
					at.Idx[k] = int(m.Indices[3*t+k])
				}
			}
			px, py, area := scenesculpt.AtlasTriUV(fs, &m, at)
			if math.Abs(area) < 1e-12 {
				continue
			}
			id := int32(len(ownerPart) + 1)
			ownerPart = append(ownerPart, i)
			x0 := max(int(math.Ceil(min(px[0], px[1], px[2])-0.5)), 0)
			x1 := min(int(math.Floor(max(px[0], px[1], px[2])-0.5)), size-1)
			y0 := max(int(math.Ceil(min(py[0], py[1], py[2])-0.5)), 0)
			y1 := min(int(math.Floor(max(py[0], py[1], py[2])-0.5)), size-1)
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					w, _ := scenesculpt.AtlasBary(px, py, area, x, y)
					if w[0] <= interiorEps || w[1] <= interiorEps || w[2] <= interiorEps {
						continue
					}
					o := y*size + x
					if prev := owner[o]; prev != 0 {
						pv := vps[ownerPart[prev-1]]
						return fmt.Errorf("multires: UV triangles of cage %s part %d and %s part %d overlap at texel (%d, %d) of a %d texel map, so a vector displacement map would hold only one of their displacements; give every part its own non-overlapping UV charts within 0 to 1 (kiln mesh -unwrap-uv)", pv.cp.d.Object, pv.cp.pi, vp.cp.d.Object, vp.cp.pi, x, y, size)
					}
					owner[o] = id
				}
			}
		}
	}
	return nil
}

// BakeVDM bakes level of layer over cage as a size x size vector displacement map in space: each texel holds the offset, interpolated across the UV triangle covering it, from the cage subdivided level times to the layer's surface. The map depends only on its inputs. cage is left unchanged.
func BakeVDM(cage *scenemodel.Built, layer *Layer, level, size int, space VDMSpace) (*VDM, VDMReport, error) {
	parts, err := cageParts(cage)
	if err != nil {
		return nil, VDMReport{}, err
	}
	if err := checkLayer(parts, layer); err != nil {
		return nil, VDMReport{}, err
	}
	if level < 1 || level > layer.Levels {
		return nil, VDMReport{}, fmt.Errorf("multires: a vector displacement map needs a level between 1 and %d, the layer's levels, got %d", layer.Levels, level)
	}
	if !scenecore5.IsValidBakeSize(size) {
		return nil, VDMReport{}, fmt.Errorf("multires: map size %d must be a power of two between 64 and %d", size, scenecore3.MaxTextureSize)
	}
	vps, err := vdmParts(parts, level, space)
	if err != nil {
		return nil, VDMReport{}, err
	}
	if err := checkVDMLayout(vps, size); err != nil {
		return nil, VDMReport{}, err
	}
	smooth := make([]render3d.Mesh, len(vps))
	vals := make([][][3]float64, len(vps))
	targets := make([]render3d.Mesh, len(vps))
	rep := VDMReport{Level: level, Size: size, Space: space}
	for i, vp := range vps {
		m, err := levelMesh(baseMesh(vp.cp.part()), &layer.Parts[i], level)
		if err != nil {
			return nil, VDMReport{}, err
		}
		if len(m.Positions) != len(vp.smooth.Positions) || !slices.Equal(m.Indices, vp.smooth.Indices) {
			return nil, VDMReport{}, fmt.Errorf("multires: level %d of %s part %d welded differently from the subdivided cage, so its displacement has no texel layout", level, vp.cp.d.Object, vp.cp.pi)
		}
		vals[i] = make([][3]float64, len(m.Positions))
		for v := range m.Positions {
			d := scenecore3.Sub3(scenecore3.V64(m.Positions[v]), scenecore3.V64(vp.smooth.Positions[v]))
			vals[i][v] = [3]float64{scenecore3.Dot3(d, vp.t[v]), scenecore3.Dot3(d, vp.b[v]), scenecore3.Dot3(d, vp.n[v])}
			rep.MaxDisplacement = max(rep.MaxDisplacement, length(d))
		}
		smooth[i] = vp.smooth
		targets[i] = m
	}
	owner, tris := scenesculpt.RasterizeAtlas(size, smooth)
	lin := make([]float32, 3*size*size)
	scenesculpt.Parallel(size, func(y int) {
		for x := range size {
			o := y*size + x
			bw, t, ok := scenesculpt.AtlasTexelBary(size, smooth, tris, owner[o], x, y)
			if !ok {
				continue
			}
			var sum [3]float64
			for k, vi := range t.Idx {
				val := vals[t.Mesh][vi]
				for c := range 3 {
					sum[c] += bw[k] * val[c]
				}
			}
			for c := range 3 {
				lin[3*o+c] = float32(sum[c])
			}
		}
	})
	covered := 0
	for _, own := range owner {
		if own != scenesculpt.AtlasUncovered {
			covered++
		}
	}
	rep.Coverage = float64(covered) / float64(size*size)
	vdm := &VDM{Size: size, Space: space, Pix: lin, Covered: scenesculpt.DilateAtlasN(size, lin, owner, VDMMargin)}

	var errSum float64
	count := 0
	for i, vp := range vps {
		got := vp.apply(vdm)
		for v := range got.Positions {
			a := xformPoint(vp.cp.world, scenecore3.V64(got.Positions[v]))
			b := xformPoint(vp.cp.world, scenecore3.V64(targets[i].Positions[v]))
			e := length(scenecore3.Sub3(a, b))
			errSum += e
			rep.MaxRoundTripError = max(rep.MaxRoundTripError, e)
			count++
		}
	}
	if count > 0 {
		rep.MeanRoundTripError = errSum / float64(count)
	}
	return vdm, rep, nil
}

// apply displaces the part's smooth level by vdm, sampled bilinearly at each vertex's UV; the vertices of a welded vertex, split along UV seams, move by the mean of their samples so the surface stays closed.
func (vp *vdmPart) apply(vdm *VDM) render3d.Mesh {
	fr := buildFrames(vp.smooth)
	off := make([][3]float64, len(fr.first))
	count := make([]int, len(fr.first))
	for v, uv := range vp.smooth.UVs {
		s := vdm.sample(float64(uv.X), float64(uv.Y))
		g := fr.group[v]
		for k := range 3 {
			off[g][k] += vp.t[v][k]*s[0] + vp.b[v][k]*s[1] + vp.n[v][k]*s[2]
		}
		count[g]++
	}
	for g := range off {
		if count[g] > 0 {
			off[g] = scale(off[g], 1/float64(count[g]))
		}
	}
	return displaceBy(vp.smooth, fr, off)
}

// sample reads the map bilinearly at UV (u, v), clamped to its edges.
func (vdm *VDM) sample(u, v float64) [3]float64 {
	size := vdm.Size
	fx := min(max(u*float64(size)-0.5, 0), float64(size-1))
	fy := min(max(v*float64(size)-0.5, 0), float64(size-1))
	x0, y0 := int(math.Floor(fx)), int(math.Floor(fy))
	x1, y1 := min(x0+1, size-1), min(y0+1, size-1)
	tx, ty := fx-float64(x0), fy-float64(y0)
	at := func(x, y, c int) float64 { return float64(vdm.Pix[3*(y*size+x)+c]) }
	var out [3]float64
	for c := range 3 {
		top := at(x0, y0, c)*(1-tx) + at(x1, y0, c)*tx
		bot := at(x0, y1, c)*(1-tx) + at(x1, y1, c)*tx
		out[c] = top*(1-ty) + bot*ty
	}
	return out
}

// ApplyVDM replaces every visible part of cage with the part subdivided level times and displaced by vdm, read in vdm.Space at each vertex's UV, as a renderer applies a vector displacement map to a subdivided cage.
func ApplyVDM(cage *scenemodel.Built, vdm *VDM, level int) (Report, error) {
	if vdm == nil || vdm.Size < 1 || len(vdm.Pix) != 3*vdm.Size*vdm.Size {
		return Report{}, errors.New("multires: the vector displacement map is empty or not square")
	}
	for _, v := range vdm.Pix {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return Report{}, errors.New("multires: the vector displacement map holds a value that is not finite")
		}
	}
	if level < 1 || level > MaxLevels {
		return Report{}, fmt.Errorf("multires: a vector displacement map needs a level between 1 and %d, got %d", MaxLevels, level)
	}
	parts, err := cageParts(cage)
	if err != nil {
		return Report{}, err
	}
	vps, err := vdmParts(parts, level, vdm.Space)
	if err != nil {
		return Report{}, err
	}
	meshes := make([]render3d.Mesh, len(vps))
	for i := range vps {
		meshes[i] = vps[i].apply(vdm)
	}
	return writeParts(cage, parts, meshes, level)
}
