package scenelighting

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepyramid"
	"github.com/nsgo-dev/nsgo-game/pkg/ktx2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// ProbesGroup tags the scene objects kiln probes -write-scene adds, so a later run replaces them instead of adding more.
	ProbesGroup = "kiln-probes"
	// LightProbeGridObjectID names the object carrying the baked lightProbeGrid.
	LightProbeGridObjectID = "kiln_light_probes"
	// DefaultReflectionCell is the edge in metres of the cells placement's grid.
	DefaultReflectionCell = 8.0
	// reflectionEyeHeight is how far above the floor a cell's probe captures, like a standing viewer.
	reflectionEyeHeight = 1.6
)

// ReflectionProbePlacement is one reflection probe placed in a room or cell: its capture point and world-space influence box.
type ReflectionProbePlacement struct {
	ID            string         `json:"id"`
	Source        string         `json:"source"`
	Position      [3]float64     `json:"position"`
	Bounds        scenecore4.Box `json:"bounds"`
	BoxProjection bool           `json:"boxProjection"`
}

// PlaceReflectionProbesInRooms places one box-projected probe per room of pg, capturing at the room's centroid and influencing its bounds.
func PlaceReflectionProbesInRooms(pg *PortalGraph) ([]ReflectionProbePlacement, error) {
	if pg == nil || len(pg.Rooms) == 0 {
		return nil, errors.New("scene: the portal graph has no rooms")
	}
	out := make([]ReflectionProbePlacement, 0, len(pg.Rooms))
	for _, r := range pg.Rooms {
		b := r.Bounds
		if b.Max[0] <= b.Min[0] || b.Max[1] <= b.Min[1] || b.Max[2] <= b.Min[2] {
			return nil, fmt.Errorf("scene: room %d has empty bounds", r.ID)
		}
		var pos [3]float64
		for a := range 3 {
			pos[a] = scenescatter.Round4(scenepyramid.ClampF64Probe(r.Center[a], b.Min[a], b.Max[a]))
		}
		out = append(out, ReflectionProbePlacement{
			ID:            fmt.Sprintf("kiln_reflection_room_%d", r.ID),
			Source:        fmt.Sprintf("room %d", r.ID),
			Position:      pos,
			Bounds:        roundBox(b),
			BoxProjection: true,
		})
	}
	return out, nil
}

// PlaceReflectionProbesInCells splits the scene's bounds into columns about cell metres wide on X and Z, skips the columns no geometry reaches, and places one probe per column at eye height above the first surface under its center.
func PlaceReflectionProbesInCells(sc *sceneclothedit1.Scene, cell float64, boxProjection bool) ([]ReflectionProbePlacement, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("scene: nil built scene")
	}
	if !(cell > 0) || math.IsInf(cell, 0) {
		return nil, fmt.Errorf("scene: reflection cell %v must be positive", cell)
	}
	tris, _, lo, hi := scenepyramid.ExtractProbeGeometry(sc.Built)
	if len(tris) == 0 {
		return nil, errors.New("scene: no visible geometry to place reflection probes around")
	}
	if hi[1]-lo[1] < 1e-3 {
		// A flat level still needs a volume to reflect.
		hi[1] = lo[1] + 2*reflectionEyeHeight
	}
	nx := max(1, int(math.Ceil((hi[0]-lo[0])/cell-1e-9)))
	nz := max(1, int(math.Ceil((hi[2]-lo[2])/cell-1e-9)))
	if nx*nz > scenepyramid.MaxProbeGridPoints {
		return nil, fmt.Errorf("scene: %dx%d reflection cells exceed the limit %d; increase -cell", nx, nz, scenepyramid.MaxProbeGridPoints)
	}
	stepX := (hi[0] - lo[0]) / float64(nx)
	stepZ := (hi[2] - lo[2]) / float64(nz)

	triLo := make([][3]float64, len(tris))
	triHi := make([][3]float64, len(tris))
	for i, t := range tris {
		for a := range 3 {
			triLo[i][a] = min(t[0][a], t[1][a], t[2][a])
			triHi[i][a] = max(t[0][a], t[1][a], t[2][a])
		}
	}
	bvh := scenecore8.NewSurfaceBVH(tris)

	var out []ReflectionProbePlacement
	for iz := range nz {
		for ix := range nx {
			bmin := [3]float64{lo[0] + float64(ix)*stepX, lo[1], lo[2] + float64(iz)*stepZ}
			bmax := [3]float64{lo[0] + float64(ix+1)*stepX, hi[1], lo[2] + float64(iz+1)*stepZ}
			if stepX <= 0 {
				bmin[0], bmax[0] = lo[0]-0.5*cell, lo[0]+0.5*cell
			}
			if stepZ <= 0 {
				bmin[2], bmax[2] = lo[2]-0.5*cell, lo[2]+0.5*cell
			}
			if !cellHasGeometry(bmin, bmax, triLo, triHi) {
				continue
			}
			cx, cz := 0.5*(bmin[0]+bmax[0]), 0.5*(bmin[2]+bmax[2])
			y := 0.5 * (bmin[1] + bmax[1])
			top := [3]float64{cx, bmax[1] + 1e-3, cz}
			if _, t, ok := bvh.ClosestHit(top, [3]float64{0, -1, 0}, 0, bmax[1]-bmin[1]+2e-3, -1); ok {
				floor := top[1] - t
				y = min(floor+reflectionEyeHeight, 0.5*(floor+bmax[1]))
			}
			out = append(out, ReflectionProbePlacement{
				ID:            fmt.Sprintf("kiln_reflection_cell_%d_%d", ix, iz),
				Source:        fmt.Sprintf("cell %d,%d", ix, iz),
				Position:      [3]float64{scenescatter.Round4(cx), scenescatter.Round4(y), scenescatter.Round4(cz)},
				Bounds:        roundBox(scenecore4.Box{Min: bmin, Max: bmax}),
				BoxProjection: boxProjection,
			})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("scene: no cell has geometry to reflect")
	}
	return out, nil
}

func cellHasGeometry(bmin, bmax [3]float64, triLo, triHi [][3]float64) bool {
	for i := range triLo {
		if triLo[i][0] <= bmax[0] && triHi[i][0] >= bmin[0] &&
			triLo[i][1] <= bmax[1] && triHi[i][1] >= bmin[1] &&
			triLo[i][2] <= bmax[2] && triHi[i][2] >= bmin[2] {
			return true
		}
	}
	return false
}

func roundBox(b scenecore4.Box) scenecore4.Box {
	return scenecore4.Box{
		Min: scenecore2.Vec{scenescatter.Round4(b.Min[0]), scenescatter.Round4(b.Min[1]), scenescatter.Round4(b.Min[2])},
		Max: scenecore2.Vec{scenescatter.Round4(b.Max[0]), scenescatter.Round4(b.Max[1]), scenescatter.Round4(b.Max[2])},
	}
}

// ReflectionProbeDoc returns the reflectionProbe definition of p for an object placed at p.Position, baking at size texels into cubemap.
func (p ReflectionProbePlacement) ReflectionProbeDoc(size int, cubemap string) *sceneformat.ReflectionProbeDoc {
	var center, extent [3]float32
	minSide := math.Inf(1)
	for a := range 3 {
		side := p.Bounds.Max[a] - p.Bounds.Min[a]
		minSide = min(minSide, side)
		extent[a] = float32(scenescatter.Round4(side))
		center[a] = float32(scenescatter.Round4(0.5*(p.Bounds.Min[a]+p.Bounds.Max[a]) - p.Position[a]))
	}
	boxProj := p.BoxProjection
	return &sceneformat.ReflectionProbeDoc{
		Center:        &center,
		Size:          &extent,
		BlendDistance: float32(scenescatter.Round4(min(1, 0.1*minSide))),
		BoxProjection: &boxProj,
		Resolution:    size,
		Cubemap:       cubemap,
	}
}

// BakeReflectionProbeCubemap renders the six faces seen from p in sc with NSGo Game's software probe baker and returns them as the runtime reads them back from a Radiance cubemap strip, together with that strip's bytes.
func BakeReflectionProbeCubemap(sc *sceneclothedit1.Scene, p ReflectionProbePlacement, size int, opts scenemodel.ProbeBakeOptions, bake func(*scenemodel.Built, *scenemodel.ReflectionProbe, scenemodel.ProbeBakeOptions) (*render3d.HDRCubemap, error)) (*render3d.HDRCubemap, []byte, error) {
	if sc == nil || sc.Built == nil {
		return nil, nil, errors.New("scene: nil built scene")
	}
	if bake == nil {
		bake = scenemodel.BakeReflectionProbe
	}
	node := scene3d.NewNode(p.ID)
	node.SetPosition(math3d.Vec3{X: float32(p.Position[0]), Y: float32(p.Position[1]), Z: float32(p.Position[2])})
	rp := &scenemodel.ReflectionProbe{Node: node, Object: p.ID, Doc: *p.ReflectionProbeDoc(size, "")}
	opts.Size = size
	raw, err := bake(sc.Built, rp, opts)
	if err != nil {
		return nil, nil, fmt.Errorf("scene: bake reflection probe %s: %w", p.ID, err)
	}
	var buf bytes.Buffer
	if err := render3d.EncodeCubemapHDR(&buf, raw); err != nil {
		return nil, nil, fmt.Errorf("scene: encode reflection probe %s: %w", p.ID, err)
	}
	cube, err := render3d.DecodeCubemapHDR(bytes.NewReader(buf.Bytes()))
	if err != nil {
		return nil, nil, fmt.Errorf("scene: decode reflection probe %s: %w", p.ID, err)
	}
	return cube, buf.Bytes(), nil
}

// PrefilterReflectionProbe returns the GGX specular mip chain NSGo Game builds from a reflection probe's cubemap when it loads one.
func PrefilterReflectionProbe(cube *render3d.HDRCubemap) (*render3d.HDRCubemap, error) {
	return prefilterReflectionProbe(cube)
}

const (
	vkFormatR16G16B16A16SFloat = 97
	dfdModelRGBSDA             = 1
	dfdChannelAlpha            = 15
	dfdQualifierFloatSigned    = 0xC0
	ktx2RGBA16FTexel           = 8
)

// EncodeReflectionProbeKTX2 writes a prefiltered cubemap as an uncompressed KTX2 cube texture in VK_FORMAT_R16G16B16A16_SFLOAT, one level per prefiltered mip with the faces in +X, -X, +Y, -Y, +Z, -Z order and alpha 1. NSGo Game's ktx2 encoder writes only 8-bit and block-compressed 2D images, so the container is assembled here (https://github.com/nsgo-dev/nsgo-game/issues/4085).
func EncodeReflectionProbeKTX2(pref *render3d.HDRCubemap) ([]byte, error) {
	if err := pref.Validate(); err != nil {
		return nil, err
	}
	levels := 1 + len(pref.Mips)
	faces := func(lvl int) [6][][3]float32 {
		if lvl == 0 {
			return pref.Faces
		}
		return pref.Mips[lvl-1]
	}

	const sampleCount = 4
	dfdLen := 4 + 24 + 16*sampleCount
	dfd := make([]byte, dfdLen)
	binary.LittleEndian.PutUint32(dfd[0:], uint32(dfdLen))
	binary.LittleEndian.PutUint32(dfd[4:], 0) // vendor Khronos, basic descriptor type
	binary.LittleEndian.PutUint32(dfd[8:], ktx2.DFDVersionNumber|uint32(24+16*sampleCount)<<16)
	dfd[12] = dfdModelRGBSDA
	dfd[13] = ktx2.DFDPrimariesBT709
	dfd[14] = ktx2.DFDTransferLinear
	dfd[20] = ktx2RGBA16FTexel
	for i, ch := range []uint8{0, 1, 2, dfdChannelAlpha} {
		off := 28 + 16*i
		binary.LittleEndian.PutUint16(dfd[off:], uint16(16*i))
		dfd[off+2] = 15
		dfd[off+3] = ch | dfdQualifierFloatSigned
		binary.LittleEndian.PutUint32(dfd[off+8:], math.Float32bits(-1))
		binary.LittleEndian.PutUint32(dfd[off+12:], math.Float32bits(1))
	}

	indexEnd := ktx2.HeaderSize + levels*ktx2.LevelIndexEntrySize
	dfdOff := indexEnd
	dataStart := align8(dfdOff + dfdLen)
	// Levels are stored smallest first, as the KTX2 specification recommends for streaming.
	offsets := make([]int, levels)
	lengths := make([]int, levels)
	pos := dataStart
	for lvl := levels - 1; lvl >= 0; lvl-- {
		w := max(1, pref.Size>>lvl)
		lengths[lvl] = 6 * w * w * ktx2RGBA16FTexel
		pos = align8(pos)
		offsets[lvl] = pos
		pos += lengths[lvl]
	}
	out := make([]byte, pos)
	copy(out[0:12], ktx2.Identifier[:])
	h := out[12:]
	binary.LittleEndian.PutUint32(h[0:], vkFormatR16G16B16A16SFloat)
	binary.LittleEndian.PutUint32(h[4:], 2)
	binary.LittleEndian.PutUint32(h[8:], uint32(pref.Size))
	binary.LittleEndian.PutUint32(h[12:], uint32(pref.Size))
	binary.LittleEndian.PutUint32(h[24:], 6)
	binary.LittleEndian.PutUint32(h[28:], uint32(levels))
	binary.LittleEndian.PutUint32(h[36:], uint32(dfdOff))
	binary.LittleEndian.PutUint32(h[40:], uint32(dfdLen))
	for lvl := range levels {
		e := out[ktx2.HeaderSize+lvl*ktx2.LevelIndexEntrySize:]
		binary.LittleEndian.PutUint64(e[0:], uint64(offsets[lvl]))
		binary.LittleEndian.PutUint64(e[8:], uint64(lengths[lvl]))
		binary.LittleEndian.PutUint64(e[16:], uint64(lengths[lvl]))
	}
	copy(out[dfdOff:], dfd)
	one := mediaexr.Float32ToHalf(1)
	for lvl := range levels {
		w := max(1, pref.Size>>lvl)
		fs := faces(lvl)
		dst := out[offsets[lvl]:]
		for f := range 6 {
			if len(fs[f]) != w*w {
				return nil, fmt.Errorf("scene: prefiltered mip %d face %d has %d texels, want %d", lvl, f, len(fs[f]), w*w)
			}
			for i, c := range fs[f] {
				o := ((f * w * w) + i) * ktx2RGBA16FTexel
				binary.LittleEndian.PutUint16(dst[o:], mediaexr.Float32ToHalf(c[0]))
				binary.LittleEndian.PutUint16(dst[o+2:], mediaexr.Float32ToHalf(c[1]))
				binary.LittleEndian.PutUint16(dst[o+4:], mediaexr.Float32ToHalf(c[2]))
				binary.LittleEndian.PutUint16(dst[o+6:], one)
			}
		}
	}
	if err := ktx2.Validate(out); err != nil {
		return nil, fmt.Errorf("scene: reflection probe KTX2: %w", err)
	}
	return out, nil
}

func align8(n int) int { return (n + 7) &^ 7 }

// LightProbeGridFromProbeGrid lays the probes of pg, which BuildProbeGrid placed at the centers of its grid cells, onto the lattice of a render3d.LightProbeGrid. A probe pruned inside a wall takes the irradiance of the nearest probe that was baked, as the runtime would otherwise blend black into the rooms beside it.
func LightProbeGridFromProbeGrid(pg *scenepyramid.ProbeGridData) (*render3d.LightProbeGrid, error) {
	if pg == nil || len(pg.Probes) == 0 {
		return nil, errors.New("scene: the light probe grid has no baked probes")
	}
	if pg.Stats.FloorSnapped > 0 {
		return nil, errors.New("scene: floor-snapped probes do not lie on a lattice")
	}
	counts := pg.Grid
	var latLo, latHi, start, step [3]float64
	for a := range 3 {
		lo, hi := pg.Bounds.Min[a], pg.Bounds.Max[a]
		span := hi - lo
		if counts[a] <= 1 || span <= 1e-6 {
			latLo[a], latHi[a] = lo, hi
			continue
		}
		step[a] = span / float64(counts[a])
		start[a] = lo + 0.5*step[a]
		latLo[a], latHi[a] = start[a], hi-0.5*step[a]
	}
	g, err := render3d.NewLightProbeGrid(math3d.AABB{
		Min: math3d.Vec3{X: float32(latLo[0]), Y: float32(latLo[1]), Z: float32(latLo[2])},
		Max: math3d.Vec3{X: float32(latHi[0]), Y: float32(latHi[1]), Z: float32(latHi[2])},
	}, counts[0], counts[1], counts[2])
	if err != nil {
		return nil, fmt.Errorf("scene: light probe grid: %w", err)
	}
	filled := make([]bool, len(g.Probes))
	for _, p := range pg.Probes {
		var idx [3]int
		for a := range 3 {
			if step[a] > 0 {
				idx[a] = max(0, min(counts[a]-1, int(math.Round((p.Pos[a]-start[a])/step[a]))))
			}
		}
		i := (idx[2]*counts[1]+idx[1])*counts[0] + idx[0]
		var sh render3d.IrradianceSH
		for k := range 9 {
			sh.Coeff[k] = p.SH9[k]
		}
		g.Probes[i] = sh
		filled[i] = true
	}
	var baked []int
	for i, ok := range filled {
		if ok {
			baked = append(baked, i)
		}
	}
	coord := func(i int) [3]int {
		return [3]int{i % counts[0], (i / counts[0]) % counts[1], i / (counts[0] * counts[1])}
	}
	for i, ok := range filled {
		if ok {
			continue
		}
		c := coord(i)
		best, bestD := -1, math.MaxInt
		for _, j := range baked {
			o := coord(j)
			d := (c[0]-o[0])*(c[0]-o[0]) + (c[1]-o[1])*(c[1]-o[1]) + (c[2]-o[2])*(c[2]-o[2])
			if d < bestD {
				best, bestD = j, d
			}
		}
		g.Probes[i] = g.Probes[best]
	}
	return g, nil
}

// EncodeLightProbeGridData writes g as NSGo Game's versioned baked light probe YAML, the file a lightProbeGrid's data names.
func EncodeLightProbeGridData(g *render3d.LightProbeGrid) ([]byte, error) {
	doc, err := render3d.LightProbeGridToDoc(g)
	if err != nil {
		return nil, err
	}
	return render3d.EncodeLightProbeGrid(doc)
}

// BakedReflectionProbe is a placed probe and the project path of its baked cubemap.
type BakedReflectionProbe struct {
	Placement ReflectionProbePlacement
	Size      int
	Cubemap   string
}

// ApplyBakedProbes replaces the objects an earlier run tagged with ProbesGroup by one object per reflection probe and, when grid is non-nil, one carrying the lightProbeGrid whose baked data file is gridData. It returns the IDs it added.
func ApplyBakedProbes(doc *sceneformat.SceneDoc, probes []BakedReflectionProbe, grid *render3d.LightProbeGrid, gridData string) ([]string, error) {
	if doc == nil {
		return nil, errors.New("scene: nil document")
	}
	if doc.Version < 4 {
		doc.Version = sceneformat.CurrentVersion
	}
	if len(doc.Layers) == 0 {
		doc.Layers = []sceneformat.LayerDoc{{Name: "main"}}
	}
	target, found := 0, false
	for li := range doc.Layers {
		kept := doc.Layers[li].Objects[:0:0]
		for _, o := range doc.Layers[li].Objects {
			if slices.Contains(o.Groups, ProbesGroup) {
				if !found {
					target, found = li, true
				}
				continue
			}
			kept = append(kept, o)
		}
		doc.Layers[li].Objects = kept
	}
	used := map[string]bool{}
	scenefbx.WalkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) { used[o.ID] = true })

	var added []sceneformat.ObjectDoc
	for _, bp := range probes {
		p := bp.Placement
		id := uniqueMoodID(p.ID, used)
		used[id] = true
		added = append(added, sceneformat.ObjectDoc{
			ID:              id,
			Groups:          []string{ProbesGroup},
			X:               float32(p.Position[0]),
			Y:               float32(p.Position[1]),
			PosZ:            float32(p.Position[2]),
			ReflectionProbe: p.ReflectionProbeDoc(bp.Size, bp.Cubemap),
		})
	}
	if grid != nil {
		id := uniqueMoodID(LightProbeGridObjectID, used)
		used[id] = true
		lo, hi := grid.Bounds.Min, grid.Bounds.Max
		center := [3]float32{0.5 * (lo.X + hi.X), 0.5 * (lo.Y + hi.Y), 0.5 * (lo.Z + hi.Z)}
		// The scene declares a positive volume even where the lattice is one probe thick; the data file holds the lattice itself.
		size := [3]float32{max(hi.X-lo.X, 1e-3), max(hi.Y-lo.Y, 1e-3), max(hi.Z-lo.Z, 1e-3)}
		counts := grid.Counts
		if counts[0]*counts[1]*counts[2] > sceneformat.MaxLightProbesPerGrid {
			return nil, fmt.Errorf("scene: a %dx%dx%d light probe grid exceeds the %d probes a scene's lightProbeGrid allows; increase -spacing", counts[0], counts[1], counts[2], sceneformat.MaxLightProbesPerGrid)
		}
		added = append(added, sceneformat.ObjectDoc{
			ID:     id,
			Groups: []string{ProbesGroup},
			LightProbeGrid: &sceneformat.LightProbeGridDoc{
				Center: &center,
				Size:   &size,
				Counts: &counts,
				Data:   gridData,
			},
		})
	}
	ids := make([]string, len(added))
	for i, o := range added {
		ids[i] = o.ID
	}
	doc.Layers[target].Objects = append(doc.Layers[target].Objects, added...)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate probes: %w", err)
	}
	return ids, nil
}
