package blendgen

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/alembic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Mesh Sequence Cache read flags and cache file settings.
const (
	seqReadVerts   = 1
	seqReadFaces   = 2
	seqReadUVs     = 4
	seqOverrideFrm = 1
)

// MeshSequenceCache is Blender's Mesh Sequence Cache modifier on an Alembic cache: it reads the PolyMesh at the modifier's object path, from the archive the modifier's cache file names, at the sample for the scene's time (the frame less the cache file's frame offset, or its own frame when it overrides the scene's, over the frame rate): the last sample at or before that time. With Faces read the mesh becomes the cache's (its faces' corners turned from Alembic's clockwise order, its UV map read when UVs are, and every other attribute dropped); with Vertices alone only the positions change, which needs as many vertices. Positions turn from Alembic's Y up into Blender's Z up and are scaled by the cache file's scale.
//
// USD caches, file sequences and the colour and generic attribute data an archive may carry are not read.
func MeshSequenceCache(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	cf := v.Get("cache_file")
	if !cf.Valid() {
		return m, nil
	}
	path := cf.String("filepath")
	if !strings.HasSuffix(strings.ToLower(path), ".abc") {
		return nil, fmt.Errorf("the cache %s is not an Alembic archive; only Alembic caches are read", path)
	}
	if cf.Int("is_sequence") != 0 {
		return nil, errors.New("file sequence caches are not evaluated")
	}
	if md.Open == nil {
		return nil, fmt.Errorf("the cache %s is not read: files beside the .blend are not open to the import", path)
	}
	data, err := md.Open(path)
	if err != nil {
		return nil, fmt.Errorf("the cache %s cannot be read: %w", path, err)
	}
	info, err := alembic.Read(data)
	if err != nil {
		return nil, err
	}
	objPath := strings.Trim(v.String("object_path"), "/")
	ob := info.Top.Find(objPath)
	if ob == nil {
		return nil, fmt.Errorf("the cache %s has no object %s", path, v.String("object_path"))
	}
	geom := ob.Prop(".geom")
	if geom == nil || geom.Prop("P") == nil || geom.Prop(".faceIndices") == nil || geom.Prop(".faceCounts") == nil {
		return nil, fmt.Errorf("the cache's object %s is not a polygon mesh", v.String("object_path"))
	}
	f := frame(md) - cf.Float("frame_offset")
	if cf.Int("flag")&seqOverrideFrm != 0 {
		f = cf.Float("frame")
	}
	p := geom.Prop("P")
	lo := sampleAt(info, p, f/fps(md))
	scale := cf.Float("scale")
	if scale == 0 {
		scale = 1
	}
	pa, err := p.Float32s(sampleAt(info, p, f/fps(md)))
	if err != nil {
		return nil, err
	}
	pos := make([][3]float32, len(pa)/3)
	for i := range pos {
		x, y, z := float64(pa[3*i]), float64(pa[3*i+1]), float64(pa[3*i+2])
		pos[i] = f32([3]float64{x * scale, -z * scale, y * scale})
	}
	read := v.Int("read_flag")
	if read&seqReadFaces == 0 {
		if read&seqReadVerts == 0 {
			return m, nil
		}
		if len(pos) != len(m.Positions) {
			return nil, fmt.Errorf("the cache's object has %d vertices for a mesh of %d", len(pos), len(m.Positions))
		}
		out := *m
		out.Positions, out.ShapeKeys = pos, nil
		return &out, nil
	}
	return cacheMesh(m, geom, lo, pos, read&seqReadUVs != 0)
}

// cacheMesh is the mesh the cache's .geom compound holds at sample i, with positions pos: its faces with their corners reversed, and its UV map when uvs is set and it has one.
func cacheMesh(m *blend.Mesh, geom *alembic.Property, i int, pos [][3]float32, uvs bool) (*blend.Mesh, error) {
	idx, err := sampleInts(geom.Prop(".faceIndices"), i)
	if err != nil {
		return nil, err
	}
	counts, err := sampleInts(geom.Prop(".faceCounts"), i)
	if err != nil {
		return nil, err
	}
	d := blend.Derived{Positions: pos, Verts: make([]int32, len(pos)), FaceOffsets: []int32{0}}
	for k := range d.Verts {
		d.Verts[k] = -1
	}
	// order[c] is the Alembic corner the Blender corner c comes from.
	var order []int
	at := 0
	for _, n := range counts {
		if n < 0 || at+int(n) > len(idx) {
			return nil, errors.New("the cache's face counts do not add up to its face indices")
		}
		for c := at + int(n) - 1; c >= at; c-- {
			if idx[c] < 0 || int(idx[c]) >= len(pos) {
				return nil, fmt.Errorf("the cache's faces use vertex %d of %d", idx[c], len(pos))
			}
			d.CornerVerts = append(d.CornerVerts, idx[c])
			d.CornerSource = append(d.CornerSource, -1)
			order = append(order, c)
		}
		at += int(n)
		d.FaceOffsets = append(d.FaceOffsets, int32(len(d.CornerVerts)))
		d.FaceSource = append(d.FaceSource, -1)
	}
	seen := map[[2]int32]bool{}
	d.Edges = [][2]int32{}
	for f := range len(d.FaceOffsets) - 1 {
		a, b := d.FaceOffsets[f], d.FaceOffsets[f+1]
		for c := a; c < b; c++ {
			n := c + 1
			if n == b {
				n = a
			}
			k := blend.EdgeKey(d.CornerVerts[c], d.CornerVerts[n])
			if !seen[k] {
				seen[k] = true
				d.Edges = append(d.Edges, [2]int32{d.CornerVerts[c], d.CornerVerts[n]})
				d.EdgeSource = append(d.EdgeSource, -1)
			}
		}
	}
	out := m.Derive(d)
	out.UVs, out.Colors, out.Attributes, out.Weights, out.MaterialIndex = nil, nil, nil, nil, nil
	if uvs {
		data, err := cacheUVs(geom, i, idx, order, len(pos), len(counts))
		if err != nil {
			return nil, err
		}
		if data != nil {
			out.UVs = []blend.UVMap{{Name: "UVMap", Data: data}}
		}
	}
	return out, nil
}

// cacheUVs reads the .geom compound's uv param at sample i, one per Blender corner by order, from its face-varying or vertex values, indexed or not; nil when it has none.
func cacheUVs(geom *alembic.Property, i int, faceIndices []int32, order []int, nv, nf int) ([][2]float32, error) {
	p := geom.Prop("uv")
	if p == nil {
		return nil, nil
	}
	vals, ip := p, (*alembic.Property)(nil)
	if p.Compound {
		vals, ip = p.Prop(".vals"), p.Prop(".indices")
		if vals == nil {
			return nil, nil
		}
	}
	s := min(i, vals.NumSamples-1)
	fs, err := vals.Float32s(s)
	if err != nil {
		return nil, err
	}
	var index []int32
	if ip != nil {
		if index, err = sampleInts(ip, min(i, ip.NumSamples-1)); err != nil {
			return nil, err
		}
	}
	n := len(fs) / 2
	if index != nil {
		n = len(index)
	}
	out := make([][2]float32, len(order))
	for c, ac := range order {
		e := ac
		if n == nv && n != len(faceIndices) {
			e = int(faceIndices[ac])
		} else if n != len(faceIndices) {
			return nil, fmt.Errorf("the cache's UVs hold %d values for %d corners", n, len(faceIndices))
		}
		if index != nil {
			e = int(index[e])
		}
		if e < 0 || 2*e+1 >= len(fs) {
			return nil, errors.New("the cache's UVs index past their values")
		}
		out[c] = [2]float32{fs[2*e], fs[2*e+1]}
	}
	return out, nil
}

func sampleInts(p *alembic.Property, i int) ([]int32, error) {
	if p == nil || p.NumSamples == 0 {
		return nil, errors.New("the cache's mesh has no faces")
	}
	return p.Int32s(min(i, p.NumSamples-1))
}

// sampleAt is the last sample of p at or before time t, the first before its first.
func sampleAt(info *alembic.ArchiveInfo, p *alembic.Property, t float64) int {
	n := p.NumSamples
	if n <= 1 || int(p.TimeSampling) >= len(info.TimeSamplings) {
		return 0
	}
	ts := info.TimeSamplings[p.TimeSampling]
	at := func(i int) float64 {
		k := len(ts.Times)
		if k == 0 {
			return float64(i)
		}
		if math.IsInf(ts.TimePerCycle, 0) || ts.TimePerCycle <= 0 {
			return ts.Times[min(i, k-1)]
		}
		return ts.Times[i%k] + float64(i/k)*ts.TimePerCycle
	}
	const eps = 1e-9
	lo := 0
	for lo+1 < n && at(lo+1) <= t+eps {
		lo++
	}
	return lo
}
