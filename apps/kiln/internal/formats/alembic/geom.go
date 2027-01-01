package alembic

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// Archive is a scene Encode writes: Xform objects under the archive's top object, every animated property sampled Frames times at FPS from time 0.
type Archive struct {
	// Application goes into the archive metadata as _ai_Application.
	Application string
	// Frames is the number of samples; FPS their rate. One frame writes a static archive on Alembic's default time sampling.
	Frames int
	FPS    float64
	Xforms []*Xform
}

// Xform is an AbcGeom Xform: one matrix operation whose 16 channels are the column-major matrices, one per frame or a single constant one, and its child objects.
type Xform struct {
	Name     string
	Matrices [][16]float64
	// Params are constant-scope arbitrary geometry parameters in the schema's .arbGeomParams.
	Params []Param
	Xforms []*Xform
	Meshes []*PolyMesh
	Curves []*Curves
}

// PolyMesh is an AbcGeom PolyMesh of triangles with constant topology, given in glTF's conventions and written in Alembic's: Encode reverses each triangle into the clockwise winding Alembic files use, and writes N and uv per face corner with V flipped to Alembic's upward V.
type PolyMesh struct {
	Name string
	// Triangles indexes the vertices three to a triangle, counter-clockwise seen from the front.
	Triangles []uint32
	// Faces holds the corner count of each polygon Triangles was split from, in order: a polygon of n corners is the next n-2 triangles.
	Faces []uint32
	// P holds the vertex positions of each frame, or one constant set.
	P [][][3]float32
	// N holds the vertex normals of each frame, one constant set, or nothing.
	N [][][3]float32
	// UV holds the vertices' glTF texture coordinates (V down), or nothing.
	UV [][2]float32
}

// Curves is a static AbcGeom Curves of linear, non-periodic curves with a width per point.
type Curves struct {
	Name string
	// Counts holds each curve's point count; P and Widths list the points of every curve in turn.
	Counts []int32
	P      [][3]float32
	Widths []float32
	// Params are arbitrary geometry parameters in the schema's .arbGeomParams.
	Params []Param
}

// Param is an arbitrary geometry parameter: an array of int16, int32 or V2f values (set one) at constant scope (one value), uniform scope (one per curve or face) or vertex scope.
type Param struct {
	Name  string
	Scope Scope
	Int16 []int16
	Int32 []int32
	V2f   [][2]float32
}

// Scope is a GeometryScope as geom params store it in their geoScope metadata (AbcGeom/GeometryScope.cpp).
type Scope string

const (
	ScopeConstant    Scope = "con"
	ScopeUniform     Scope = "uni"
	ScopeVertex      Scope = "vtx"
	ScopeFaceVarying Scope = "fvr"
)

// Schema metadata as OSchemaObject and OSchema set it (Abc/OSchemaObject.h, Abc/OSchema.h, AbcGeom/SchemaInfoDeclarations.h).
const (
	xformSchema    = "AbcGeom_Xform_v3"
	polyMeshSchema = "AbcGeom_PolyMesh_v1"
	curvesSchema   = "AbcGeom_Curve_v2"
	geomBaseSchema = "AbcGeom_GeomBase_v1"

	// matrixOp is XformOp::getOpEncoding of a kMatrixOperation (3) with kMatrixHint (0).
	matrixOp = 3 << 4
	// curveLinear is curveBasisAndType for kLinear, kNonPeriodic and kNoBasis, the basis repeated as the step (OCurvesSchema::calcBasisAndType).
	curveLinear = 1
	// xformTolerance is kXFORM_DELTA_TOLERANCE, the difference OXformSchema::set counts as an animated or non-identity channel.
	xformTolerance = 1e-12
)

// Encode writes a as an Ogawa Alembic archive. It is deterministic: the same Archive gives the same bytes.
func Encode(a *Archive) ([]byte, error) {
	if a.Frames < 1 {
		return nil, errors.New("alembic: an archive needs at least one frame")
	}
	sampling := []timeSampling{{timePerCycle: 1, times: []float64{0}}}
	ts := uint32(0)
	if a.Frames > 1 {
		if !(a.FPS > 0) || math.IsInf(a.FPS, 0) {
			return nil, fmt.Errorf("alembic: an animated archive needs a positive frame rate, got %g", a.FPS)
		}
		// A uniform TimeSampling stores its time per cycle and its start time (AbcCoreAbstract/TimeSampling.cpp).
		sampling = append(sampling, timeSampling{timePerCycle: 1 / a.FPS, times: []float64{0}})
		ts = 1
	}
	e := &encoder{frames: a.Frames, ts: ts}
	top := make([]*object, 0, len(a.Xforms))
	names := map[string]bool{}
	for _, x := range a.Xforms {
		o, err := e.xform(x, names)
		if err != nil {
			return nil, err
		}
		top = append(top, o)
	}
	meta := metaData{"_ai_Application": a.Application}
	if err := checkMeta(meta); err != nil {
		return nil, err
	}
	return encodeArchive(meta, sampling, top), nil
}

type encoder struct {
	frames int
	ts     uint32
}

// samples gives frames copies of one constant sample, the way a schema's set repeats a property it is not given again.
func (e *encoder) samples(s []byte) [][]byte {
	out := make([][]byte, e.frames)
	for i := range out {
		out[i] = s
	}
	return out
}

// perFrame checks a per-frame list holds one entry or one per frame and returns the index of frame f.
func (e *encoder) perFrame(what string, n int) (func(f int) int, error) {
	switch n {
	case 1:
		return func(int) int { return 0 }, nil
	case e.frames:
		return func(f int) int { return f }, nil
	}
	return nil, fmt.Errorf("alembic: %s has %d samples for %d frames", what, n, e.frames)
}

func unique(kind, name string, siblings map[string]bool) error {
	if err := checkName(kind, name); err != nil {
		return err
	}
	if siblings[name] {
		return fmt.Errorf("alembic: two %ss named %q under one parent", kind, name)
	}
	siblings[name] = true
	return nil
}

func (e *encoder) xform(x *Xform, siblings map[string]bool) (*object, error) {
	if err := unique("object", x.Name, siblings); err != nil {
		return nil, err
	}
	at, err := e.perFrame("xform "+x.Name, len(x.Matrices))
	if err != nil {
		return nil, err
	}
	// OXformSchema::set: .inherits and .vals on the schema's sampling, .ops once on the default one and set from the previous sample after, isNotConstantIdentity once a channel leaves its default, and .animChans, written last, listing the channels that differ from the first sample.
	inherits := &property{name: ".inherits", kind: kindScalar, pod: podBool, extent: 1, ts: e.ts, samples: e.samples([]byte{1})}
	ops := &property{name: ".ops", kind: kindScalar, pod: podUint8, extent: 1, samples: e.samples([]byte{matrixOp})}
	vals := &property{name: ".vals", kind: kindScalar, pod: podFloat64, extent: 16, ts: e.ts, samples: make([][]byte, e.frames)}
	identity := true
	var animated [16]bool
	first := x.Matrices[0]
	for f := range e.frames {
		m := x.Matrices[at(f)]
		b := make([]byte, 0, 128)
		for i, v := range m {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("alembic: xform %s has a non-finite matrix", x.Name)
			}
			b = binary.LittleEndian.AppendUint64(b, math.Float64bits(v))
			def := 0.0
			if i%5 == 0 {
				def = 1
			}
			identity = identity && math.Abs(v-def) <= xformTolerance
			animated[i] = animated[i] || math.Abs(v-first[i]) > xformTolerance
		}
		vals.samples[f] = b
	}
	props := []*property{inherits, ops, vals}
	if !identity {
		props = append(props, &property{name: "isNotConstantIdentity", kind: kindScalar, pod: podBool, extent: 1, samples: [][]byte{{1}}})
	}
	var chans []byte
	for i, a := range animated {
		if a {
			chans = binary.LittleEndian.AppendUint32(chans, uint32(i))
		}
	}
	if len(chans) > 0 {
		props = append(props, &property{name: ".animChans", kind: kindArray, pod: podUint32, extent: 1, ts: e.ts, samples: [][]byte{chans}})
	}
	if len(x.Params) > 0 {
		arb, err := e.params(x.Params)
		if err != nil {
			return nil, fmt.Errorf("alembic: xform %s: %w", x.Name, err)
		}
		props = append(props, arb)
	}
	o := &object{
		name:  x.Name,
		meta:  metaData{"schema": xformSchema, "schemaObjTitle": xformSchema + ":.xform"},
		props: []*property{{name: ".xform", meta: metaData{"schema": xformSchema}, props: props}},
	}
	names := map[string]bool{}
	for _, c := range x.Xforms {
		co, err := e.xform(c, names)
		if err != nil {
			return nil, err
		}
		o.children = append(o.children, co)
	}
	for _, m := range x.Meshes {
		if err := unique("object", m.Name, names); err != nil {
			return nil, err
		}
		co, err := e.polyMesh(m)
		if err != nil {
			return nil, err
		}
		o.children = append(o.children, co)
	}
	for _, c := range x.Curves {
		if err := unique("object", c.Name, names); err != nil {
			return nil, err
		}
		co, err := e.curves(c)
		if err != nil {
			return nil, err
		}
		o.children = append(o.children, co)
	}
	return o, nil
}

// geomParamMeta is the metadata OTypedGeomParam gives a non-indexed geom param (AbcGeom/OGeomParam.h).
func geomParamMeta(scope Scope, pod uint8, extent int, interpretation string) metaData {
	return metaData{
		"geoScope":       string(scope),
		"isGeomParam":    "true",
		"podName":        podName[pod],
		"podExtent":      fmt.Sprint(extent),
		"arrayExtent":    "1",
		"interpretation": interpretation,
	}
}

func f32s(b []byte, vs ...float32) []byte {
	for _, v := range vs {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
	}
	return b
}

func finite32(vs ...float32) bool {
	for _, v := range vs {
		if f := float64(v); math.IsNaN(f) || math.IsInf(f, 0) {
			return false
		}
	}
	return true
}

// bounds is a Box3d sample: the minimum corner, then the maximum.
func bounds(ps [][3]float32) []byte {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range ps {
		for k := range 3 {
			lo[k] = min(lo[k], float64(p[k]))
			hi[k] = max(hi[k], float64(p[k]))
		}
	}
	b := make([]byte, 0, 48)
	for _, v := range append(lo[:], hi[:]...) {
		b = binary.LittleEndian.AppendUint64(b, math.Float64bits(v))
	}
	return b
}

func (e *encoder) polyMesh(m *PolyMesh) (*object, error) {
	if len(m.Triangles)%3 != 0 || len(m.Triangles) == 0 {
		return nil, fmt.Errorf("alembic: mesh %s needs whole triangles, got %d indices", m.Name, len(m.Triangles))
	}
	if len(m.P) == 0 || len(m.P[0]) == 0 {
		return nil, fmt.Errorf("alembic: mesh %s has no positions", m.Name)
	}
	nv := len(m.P[0])
	atP, err := e.perFrame("mesh "+m.Name+" P", len(m.P))
	if err != nil {
		return nil, err
	}
	// Alembic's faces wind clockwise: write each triangle a, b, c as a, c, b, and every face-varying value in that corner order.
	corners := make([]uint32, len(m.Triangles))
	for t := 0; t < len(m.Triangles); t += 3 {
		corners[t], corners[t+1], corners[t+2] = m.Triangles[t], m.Triangles[t+2], m.Triangles[t+1]
	}
	var idx, counts []byte
	for i, v := range corners {
		if int(v) >= nv {
			return nil, fmt.Errorf("alembic: mesh %s indexes vertex %d of %d", m.Name, v, nv)
		}
		idx = binary.LittleEndian.AppendUint32(idx, v)
		if i%3 == 0 {
			counts = binary.LittleEndian.AppendUint32(counts, 3)
		}
	}
	selfBnds := &property{name: ".selfBnds", meta: metaData{"interpretation": "box"}, kind: kindScalar, pod: podFloat64, extent: 6, ts: e.ts, samples: make([][]byte, e.frames)}
	p := &property{name: "P", meta: metaData{"geoScope": string(ScopeVertex), "interpretation": "point"}, kind: kindArray, pod: podFloat32, extent: 3, ts: e.ts, samples: make([][]byte, e.frames)}
	for f := range e.frames {
		ps := m.P[atP(f)]
		if len(ps) != nv {
			return nil, fmt.Errorf("alembic: mesh %s changes its vertex count from %d to %d", m.Name, nv, len(ps))
		}
		b := make([]byte, 0, 12*nv)
		for _, q := range ps {
			if !finite32(q[:]...) {
				return nil, fmt.Errorf("alembic: mesh %s has a non-finite position", m.Name)
			}
			b = f32s(b, q[:]...)
		}
		p.samples[f] = b
		selfBnds.samples[f] = bounds(ps)
	}
	props := []*property{
		selfBnds, p,
		{name: ".faceIndices", kind: kindArray, pod: podInt32, extent: 1, ts: e.ts, samples: e.samples(idx)},
		{name: ".faceCounts", kind: kindArray, pod: podInt32, extent: 1, ts: e.ts, samples: e.samples(counts)},
	}
	if len(m.N) > 0 {
		atN, err := e.perFrame("mesh "+m.Name+" N", len(m.N))
		if err != nil {
			return nil, err
		}
		n := &property{name: "N", meta: geomParamMeta(ScopeFaceVarying, podFloat32, 3, "normal"), kind: kindArray, pod: podFloat32, extent: 3, ts: e.ts, samples: make([][]byte, e.frames)}
		for f := range e.frames {
			ns := m.N[atN(f)]
			if len(ns) != nv {
				return nil, fmt.Errorf("alembic: mesh %s has %d normals for %d vertices", m.Name, len(ns), nv)
			}
			b := make([]byte, 0, 12*len(corners))
			for _, v := range corners {
				if !finite32(ns[v][:]...) {
					return nil, fmt.Errorf("alembic: mesh %s has a non-finite normal", m.Name)
				}
				b = f32s(b, ns[v][:]...)
			}
			n.samples[f] = b
		}
		props = append(props, n)
	}
	if len(m.UV) > 0 {
		if len(m.UV) != nv {
			return nil, fmt.Errorf("alembic: mesh %s has %d texture coordinates for %d vertices", m.Name, len(m.UV), nv)
		}
		b := make([]byte, 0, 8*len(corners))
		for _, v := range corners {
			uv := m.UV[v]
			if !finite32(uv[:]...) {
				return nil, fmt.Errorf("alembic: mesh %s has a non-finite texture coordinate", m.Name)
			}
			b = f32s(b, uv[0], 1-uv[1])
		}
		props = append(props, &property{name: "uv", meta: geomParamMeta(ScopeFaceVarying, podFloat32, 2, "vector"), kind: kindArray, pod: podFloat32, extent: 2, ts: e.ts, samples: e.samples(b)})
	}
	return &object{
		name: m.Name,
		meta: metaData{"schema": polyMeshSchema, "schemaBaseType": geomBaseSchema, "schemaObjTitle": polyMeshSchema + ":.geom"},
		props: []*property{{
			name:  ".geom",
			meta:  metaData{"schema": polyMeshSchema, "schemaBaseType": geomBaseSchema},
			props: props,
		}},
	}, nil
}

func (e *encoder) curves(c *Curves) (*object, error) {
	total := 0
	var counts []byte
	for _, n := range c.Counts {
		if n < 2 {
			return nil, fmt.Errorf("alembic: curves %s has a curve of %d points", c.Name, n)
		}
		total += int(n)
		counts = binary.LittleEndian.AppendUint32(counts, uint32(n))
	}
	if total == 0 || total != len(c.P) || total != len(c.Widths) {
		return nil, fmt.Errorf("alembic: curves %s has %d points in its counts, %d positions and %d widths", c.Name, total, len(c.P), len(c.Widths))
	}
	var p, w []byte
	for i, q := range c.P {
		if !finite32(q[:]...) || !finite32(c.Widths[i]) {
			return nil, fmt.Errorf("alembic: curves %s has a non-finite point or width", c.Name)
		}
		p = f32s(p, q[:]...)
		w = f32s(w, c.Widths[i])
	}
	props := []*property{
		{name: ".selfBnds", meta: metaData{"interpretation": "box"}, kind: kindScalar, pod: podFloat64, extent: 6, ts: e.ts, samples: e.samples(bounds(c.P))},
		{name: "P", meta: metaData{"geoScope": string(ScopeVertex), "interpretation": "point"}, kind: kindArray, pod: podFloat32, extent: 3, ts: e.ts, samples: e.samples(p)},
		{name: "nVertices", kind: kindArray, pod: podInt32, extent: 1, ts: e.ts, samples: e.samples(counts)},
		{name: "curveBasisAndType", kind: kindScalar, pod: podUint8, extent: 4, ts: e.ts, samples: e.samples([]byte{curveLinear, 0, 0, 0})},
		{name: "width", meta: geomParamMeta(ScopeVertex, podFloat32, 1, ""), kind: kindArray, pod: podFloat32, extent: 1, ts: e.ts, samples: e.samples(w)},
	}
	if len(c.Params) > 0 {
		arb, err := e.params(c.Params)
		if err != nil {
			return nil, fmt.Errorf("alembic: curves %s: %w", c.Name, err)
		}
		props = append(props, arb)
	}
	return &object{
		name: c.Name,
		meta: metaData{"schema": curvesSchema, "schemaBaseType": geomBaseSchema, "schemaObjTitle": curvesSchema + ":.geom"},
		props: []*property{{
			name:  ".geom",
			meta:  metaData{"schema": curvesSchema, "schemaBaseType": geomBaseSchema},
			props: props,
		}},
	}, nil
}

// params is the .arbGeomParams compound of ps, each a non-indexed geom param.
func (e *encoder) params(ps []Param) (*property, error) {
	arb := &property{name: ".arbGeomParams"}
	names := map[string]bool{}
	for _, pr := range ps {
		if err := unique("property", pr.Name, names); err != nil {
			return nil, err
		}
		var b []byte
		var pod uint8
		extent, interp := 1, ""
		switch {
		case pr.Int16 != nil:
			pod = podInt16
			for _, v := range pr.Int16 {
				b = binary.LittleEndian.AppendUint16(b, uint16(v))
			}
		case pr.Int32 != nil:
			pod = podInt32
			for _, v := range pr.Int32 {
				b = binary.LittleEndian.AppendUint32(b, uint32(v))
			}
		case pr.V2f != nil:
			pod, extent, interp = podFloat32, 2, "vector"
			for _, v := range pr.V2f {
				if !finite32(v[:]...) {
					return nil, fmt.Errorf("param %s has a non-finite value", pr.Name)
				}
				b = f32s(b, v[:]...)
			}
		default:
			return nil, fmt.Errorf("param %s has no values", pr.Name)
		}
		arb.props = append(arb.props, &property{name: pr.Name, meta: geomParamMeta(pr.Scope, pod, extent, interp), kind: kindArray, pod: pod, extent: extent, ts: e.ts, samples: e.samples(b)})
	}
	return arb, nil
}
