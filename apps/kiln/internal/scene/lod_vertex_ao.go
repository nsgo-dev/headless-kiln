package scene

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// Sources of BakeLODVertexAO.
const (
	// LODAOSourceLOD0 bakes LOD0 once and gives every coarser vertex the AO of the closest point of LOD0's surface, so the shading does not jump where the levels switch.
	LODAOSourceLOD0 = "lod0"
	// LODAOSourceSelf bakes every level's own vertices, each against LOD0's geometry as the occluder, so a coarser level keeps its own normals while its shadows stay LOD0's.
	LODAOSourceSelf = "self"
)

// LODVertexAOOptions configures BakeLODVertexAO.
type LODVertexAOOptions struct {
	Samples int
	// Source is LODAOSourceLOD0 or LODAOSourceSelf.
	Source string
	// Attr is COLOR_0, which the AO multiplies into existing colors or creates, or a further attribute ValidateVertexColorAttribute accepts, which LODVertexAO.WriteAttr writes into an exported GLB.
	Attr string
	// Distance is the AO ray length; 0 uses a quarter of LOD0's bounding diagonal.
	Distance float64
	Seed     int64
}

// LODVertexAOReport summarizes BakeLODVertexAO; Means holds each level's mean AO, finest first.
type LODVertexAOReport struct {
	Source   string  `json:"source"`
	Attr     string  `json:"attr"`
	Samples  int     `json:"samples"`
	Distance float64 `json:"distance"`
	// MultipliedParts counts the level parts whose existing COLOR_0 the AO multiplied into rather than created.
	MultipliedParts int       `json:"multipliedParts,omitempty"`
	Means           []float64 `json:"-"`
}

// LODVertexAO is the AO BakeLODVertexAO baked; for a named attribute it keeps each level's values to write into the exported GLBs.
type LODVertexAO struct {
	Report  LODVertexAOReport
	lookups []*vbkLookup
}

// lodAOTri is a triangle of LOD0's surface for the transfer: its world corners, unit face normal, the drawable it belongs to and its corners' AO.
type lodAOTri struct {
	d   *scenemodel.Drawable
	nrm [3]float64
	ao  [3]float64
}

// BakeLODVertexAO bakes ambient occlusion into the vertices of every geometry level of chain, built from b by BuildLODChain, with vbake's AO: cosine-weighted rays from each vertex, the share that leaves without hitting LOD0's surface within the distance. With LODAOSourceLOD0 only LOD0 is baked and each coarser vertex takes the AO at the closest point of LOD0's surface of the same drawable and facing its way, interpolated across that triangle; with LODAOSourceSelf each coarser vertex casts its own rays from that closest point along its own normal, so a vertex the decimation sank below LOD0's surface is not buried in it. Samples are seeded by position and normal, so the bake does not depend on vertex order or worker count. For COLOR_0 it writes the levels' parts in chain, under MeshIDs of their own so no level or instance shares another's colors; b is left as it was.
func BakeLODVertexAO(b *scenemodel.Built, chain *LODGenChain, opts LODVertexAOOptions) (*LODVertexAO, error) {
	switch {
	case b == nil:
		return nil, errors.New("lodgen: built scene is nil")
	case chain == nil || len(chain.Levels) == 0:
		return nil, errors.New("lodgen: empty LOD chain")
	case opts.Samples < 1 || opts.Samples > MaxVertexBakeSamples:
		return nil, fmt.Errorf("lodgen: AO samples must be between 1 and %d, got %d", MaxVertexBakeSamples, opts.Samples)
	case math.IsNaN(opts.Distance) || math.IsInf(opts.Distance, 0) || opts.Distance < 0:
		return nil, fmt.Errorf("lodgen: AO distance must be a non-negative number, got %v", opts.Distance)
	case opts.Source != LODAOSourceLOD0 && opts.Source != LODAOSourceSelf:
		return nil, fmt.Errorf("lodgen: AO source must be %s or %s, got %q", LODAOSourceLOD0, LODAOSourceSelf, opts.Source)
	}
	colors := opts.Attr == "COLOR_0"
	if !colors {
		if err := ValidateVertexColorAttribute(opts.Attr); err != nil {
			return nil, fmt.Errorf("lodgen: %w", err)
		}
	}

	restore := SnapshotDrawableMeshes(b)
	defer restore()

	nextID := uint32(0)
	for _, d := range b.Drawables {
		if d != nil {
			for _, p := range d.Parts {
				nextID = max(nextID, p.MeshID)
			}
		}
	}
	for _, lv := range chain.Levels {
		for _, parts := range lv.Parts {
			for _, p := range parts {
				nextID = max(nextID, p.MeshID)
			}
		}
	}

	RestoreLODParts(chain.Levels[0].Parts)
	occluders, _, lo, hi := extractProbeGeometry(b)
	if len(occluders) == 0 {
		return nil, errors.New("lodgen: LOD0 has no visible triangles to bake AO against")
	}
	ctx := &vbkContext{bvh: newSurfaceBVH(occluders), typ: VertexBakeAO, samples: opts.Samples, aoDist: opts.Distance}
	if ctx.aoDist == 0 {
		ctx.aoDist = 0.25 * math.Sqrt(dot3(sub3(hi, lo), sub3(hi, lo)))
	}
	diagLen := math.Sqrt(dot3(sub3(hi, lo), sub3(hi, lo)))

	out := &LODVertexAO{Report: LODVertexAOReport{Source: opts.Source, Attr: opts.Attr, Samples: opts.Samples, Distance: round6(ctx.aoDist)}}
	var surf *surfaceBVH
	var surfTris []lodAOTri
	var surfCorners [][3][3]float64
	for li := range chain.Levels {
		lv := &chain.Levels[li]
		RestoreLODParts(lv.Parts)
		targets, _, err := vbkSelectTargets(b, nil, nil)
		if err != nil {
			return nil, fmt.Errorf("lodgen: LOD%d: %w", li, err)
		}
		type ref struct{ t, v int }
		var refs []ref
		for i := range targets {
			vbkPrepareTarget(&targets[i], false)
			for v := range targets[i].wPos {
				refs = append(refs, ref{i, v})
			}
		}
		parallelProbes(len(refs), func(start, end int) {
			for k := start; k < end; k++ {
				r := refs[k]
				t := &targets[r.t]
				pos, nrm := t.wPos[r.v], t.wNorm[r.v]
				var v float64
				switch {
				case li == 0:
					rng := newVbkRNG(opts.Seed, pos, nrm)
					v = ctx.ao(pos, nrm, &rng)
				default:
					ti := lodAOClosest(surf, surfTris, t.d, pos, nrm)
					c := &surfCorners[ti]
					q, bu, bv := closestPointOnTri(pos, c[0], c[1], c[2])
					if opts.Source == LODAOSourceLOD0 {
						a := &surfTris[ti].ao
						v = (1-bu-bv)*a[0] + bu*a[1] + bv*a[2]
					} else {
						rng := newVbkRNG(opts.Seed, q, nrm)
						v = ctx.ao(q, nrm, &rng)
					}
				}
				t.out[r.v] = [3]float64{v, v, v}
			}
		})

		sum := 0.0
		for _, r := range refs {
			sum += targets[r.t].out[r.v][0]
		}
		mean := 0.0
		if len(refs) > 0 {
			mean = sum / float64(len(refs))
		}
		out.Report.Means = append(out.Report.Means, round6(mean))

		if li == 0 {
			for i := range targets {
				t := &targets[i]
				m, _ := t.d.PosedMesh(t.pi)
				n := len(t.wPos)
				tri := func(a, b, c int) {
					if a >= n || b >= n || c >= n {
						return
					}
					p := [3][3]float64{t.wPos[a], t.wPos[b], t.wPos[c]}
					cr := cross3(sub3(p[1], p[0]), sub3(p[2], p[0]))
					l := math.Sqrt(dot3(cr, cr))
					if l < 1e-18 {
						return
					}
					surfCorners = append(surfCorners, p)
					surfTris = append(surfTris, lodAOTri{d: t.d, nrm: scale3(cr, 1/l), ao: [3]float64{t.out[a][0], t.out[b][0], t.out[c][0]}})
				}
				if len(m.Indices) >= 3 {
					for k := 0; k+2 < len(m.Indices); k += 3 {
						tri(int(m.Indices[k]), int(m.Indices[k+1]), int(m.Indices[k+2]))
					}
				} else {
					for k := 0; k+2 < n; k += 3 {
						tri(k, k+1, k+2)
					}
				}
			}
			if len(surfTris) == 0 {
				return nil, errors.New("lodgen: LOD0 has no visible triangles to transfer AO from")
			}
			surf = newSurfaceBVH(surfCorners)
		}

		if !colors {
			l := newVbkLookup(1e-5*diagLen + 1e-6)
			for i := range targets {
				t := &targets[i]
				for v := range t.wPos {
					l.add(t.wPos[v], t.wNorm[v], t.out[v])
				}
			}
			out.lookups = append(out.lookups, l)
			continue
		}
		for i := range targets {
			t := &targets[i]
			p := &t.d.Parts[t.pi]
			if _, had := readPartLinearColors(p, &p.Mesh); had {
				out.Report.MultipliedParts++
			}
			vbkWriteColors(t, VertexBakeMultiply)
			nextID++
			p.MeshID = nextID
		}
		for d := range lv.Parts {
			lv.Parts[d] = slices.Clone(d.Parts)
		}
	}
	for i, m := range out.Report.Means {
		v := m
		chain.Levels[i].Report.AOMean = &v
		chain.Reports[i].AOMean = &v
	}
	return out, nil
}

// lodAOClosest returns the triangle of LOD0's surface closest to pos among those of drawable d facing within 90 degrees of nrm, falling back to any of d's and then to any at all.
func lodAOClosest(surf *surfaceBVH, tris []lodAOTri, d *scenemodel.Drawable, pos, nrm [3]float64) int32 {
	if ti, _ := surf.closest(pos, func(ti int32) bool { return tris[ti].d == d && dot3(tris[ti].nrm, nrm) > 0 }); ti >= 0 {
		return ti
	}
	if ti, _ := surf.closest(pos, func(ti int32) bool { return tris[ti].d == d }); ti >= 0 {
		return ti
	}
	ti, _ := surf.closest(pos, nil)
	return ti
}

// WriteAttr writes the AO of level as the named attribute into glb, that level exported alone, and returns the new GLB.
func (a *LODVertexAO) WriteAttr(glb []byte, level int) ([]byte, error) {
	return a.writeAttr(glb, func(string) int { return level })
}

// WriteCombinedAttr writes the AO into glb, every level exported into one file (ExportCombinedLODGLB), telling a mesh's level by its node's _LOD<n> suffix. A mesh of no baked level, such as a far billboard card, gets no occlusion.
func (a *LODVertexAO) WriteCombinedAttr(glb []byte) ([]byte, error) {
	return a.writeAttr(glb, func(node string) int {
		if _, lv, ok := gltf.ParseLODNodeName(node); ok {
			return lv
		}
		return 0
	})
}

func (a *LODVertexAO) writeAttr(glb []byte, levelOf func(node string) int) ([]byte, error) {
	if len(a.lookups) == 0 {
		return nil, errors.New("lodgen: the AO was baked into COLOR_0, not a named attribute")
	}
	data, _, err := setVertexVec4AttributeGLBByNode(glb, a.Report.Attr, func(node string, pos, nrm [3]float64, hasNrm bool) [4]float32 {
		lv := levelOf(node)
		if lv < 0 || lv >= len(a.lookups) {
			return [4]float32{1, 1, 1, 1}
		}
		c, ok := a.lookups[lv].find(pos, nrm, hasNrm)
		if !ok {
			return [4]float32{1, 1, 1, 1}
		}
		return [4]float32{float32(c[0]), float32(c[1]), float32(c[2]), 1}
	})
	if err != nil {
		return nil, fmt.Errorf("lodgen: attribute %s: %w", a.Report.Attr, err)
	}
	return data, nil
}
