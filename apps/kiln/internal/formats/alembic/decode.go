package alembic

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// DecodeReport is what Decode read beyond the Archive and what it left out.
type DecodeReport struct {
	// Times holds the time in seconds of each of the archive's Frames samples, as its time sampling places them; nil for a static archive.
	Times []float64
	// Polygons counts the faces of every mesh as the file stores them, before triangulation.
	Polygons int
	// Skipped lists what the archive holds that Decode left out or approximated, in the order found.
	Skipped []Skip
}

// Skip is one thing of an archive Decode left out or approximated: Target is the object's path in the archive, or the path and the property.
type Skip struct {
	Kind   string
	Target string
	Detail string
}

const (
	// subDSchema is the one schema Decode reads beyond those Encode writes (AbcGeom/SchemaInfoDeclarations.h).
	subDSchema = "AbcGeom_SubD_v1"
	// acyclicTimePerCycle is TimeSamplingType::AcyclicTimePerCycle, the time per cycle of a sampling that lists every sample's time.
	acyclicTimePerCycle = math.MaxFloat64 / 32
	// maxSamples bounds a property's samples, over eleven minutes at 24 fps, so a file cannot claim more frames than Kiln could hold.
	maxSamples = 1 << 14
	// maxEarClip is the most corners a face is ear-clipped with, which takes time cubic in them, as the FBX reader caps it; larger faces are fanned from their first corner so one huge face cannot stall the decoder.
	maxEarClip = 256
)

// maxValues bounds the float32 values Decode expands a file's geometry into, 512 MiB of them, checked before each allocation: a file can hold one sample over many frames or index a few values from many corners, and so describe far more geometry than its size.
var maxValues = 1 << 27

// XformOperationType values (AbcGeom/XformOp.h), the high nibble of an .ops entry, and their channel counts.
var opChannels = map[byte]int{0: 3, 1: 3, 2: 4, 3: 16, 4: 1, 5: 1, 6: 1}

// Decode reads an Ogawa archive into the Archive Encode would write it from, so an archive Encode wrote decodes to the Archive it was given: every name, matrix, position, normal, triangle, curve and parameter as it was, and the texture coordinates up to the float32 rounding of the V flip each way. A property that does not change over the archive's samples reads as one entry, and a static archive has Frames 1 and FPS 0.
//
// It also reads archives other tools write: Xforms of any stack of scale, translate, rotate and matrix operations, one that does not inherit its parent's transform made relative to it, PolyMesh and SubD objects (a subdivision surface as its control cage) whose polygons of any size are triangulated by ear clipping and rewound from Alembic's clockwise winding, and normals and texture coordinates indexed or not at face-varying, vertex, uniform or constant scope, a vertex split wherever its corners disagree. Objects of other schemas are skipped with their children kept, a mesh's children are moved up to its Xform, and a mesh outside any Xform gets an identity Xform of its own name; the report lists each. Every changing property must share one sample count and time sampling, and a mesh must keep its topology.
//
// HDF5 archives are refused.
func Decode(data []byte) (*Archive, *DecodeReport, error) {
	if len(data) >= 8 && string(data[:8]) == "\x89HDF\r\n\x1a\n" {
		return nil, nil, errors.New("alembic: HDF5 archives are not supported; re-export the cache as Ogawa")
	}
	info, err := Read(data)
	if err != nil {
		return nil, nil, err
	}
	d := &decoder{info: info, rep: &DecodeReport{}}
	out := &Archive{Application: info.Meta["_ai_Application"]}
	if err := d.children(info.Top, "", nil, nil, &out.Xforms); err != nil {
		return nil, nil, err
	}
	out.Frames = max(d.frames, 1)
	ts := d.ts
	if d.frames == 0 && d.most > 1 {
		out.Frames, ts = d.most, d.mostTS
	}
	if out.Frames > 1 {
		times, err := sampleTimes(info.TimeSamplings[ts], out.Frames)
		if err != nil {
			return nil, nil, err
		}
		d.rep.Times = times
		out.FPS = float64(out.Frames-1) / (times[out.Frames-1] - times[0])
		if r := math.Round(out.FPS); math.Abs(out.FPS-r) <= 1e-9*r {
			out.FPS = r
		}
		if s := info.TimeSamplings[ts]; len(s.Times) == 1 && s.TimePerCycle < acyclicTimePerCycle {
			out.FPS = rateOf(s.TimePerCycle)
		}
	}
	return out, d.rep, nil
}

// XformSamples reads the Xform object o of info by itself: its matrix relative to its parent's, column-major for column vectors, at each sample of its operations' values, one when they do not change, with each sample's time in seconds, nil for one sample. It does not look at o's parent, so a transform that does not inherit its parent's reads as relative to it all the same.
func XformSamples(info *ArchiveInfo, o *Object) ([][16]float64, []float64, error) {
	d := &decoder{info: info, rep: &DecodeReport{}}
	x, _, err := d.xform(o, o.Name, nil)
	if err != nil {
		return nil, nil, err
	}
	if len(x.Matrices) < 2 {
		return x.Matrices, nil, nil
	}
	vals := o.Prop(".xform").Prop(".vals")
	if int(vals.TimeSampling) >= len(info.TimeSamplings) {
		return nil, nil, fmt.Errorf("alembic: xform %s names time sampling %d of %d", o.Name, vals.TimeSampling, len(info.TimeSamplings))
	}
	times, err := sampleTimes(info.TimeSamplings[vals.TimeSampling], len(x.Matrices))
	if err != nil {
		return nil, nil, err
	}
	return x.Matrices, times, nil
}

// rateOf is the frame rate of a uniform sampling's time per cycle: the shortest decimal whose inverse is that time, so the 1/29.97 Encode writes for 29.97 fps reads back as 29.97 rather than as 1/(1/29.97).
func rateOf(timePerCycle float64) float64 {
	fps := 1 / timePerCycle
	for digits := 1; digits < 17; digits++ {
		f, err := strconv.ParseFloat(strconv.FormatFloat(fps, 'g', digits, 64), 64)
		if err == nil && 1/f == timePerCycle {
			return f
		}
	}
	return fps
}

// sampleTimes is TimeSampling::getSampleTime for samples 0 to n-1: the listed times for an acyclic sampling, else each cycle's times offset by the time per cycle.
func sampleTimes(ts TimeSampling, n int) ([]float64, error) {
	if len(ts.Times) == 0 {
		return nil, errors.New("alembic: a time sampling lists no times")
	}
	acyclic := ts.TimePerCycle >= acyclicTimePerCycle
	if acyclic && len(ts.Times) < n {
		return nil, fmt.Errorf("alembic: an acyclic time sampling lists %d times for %d samples", len(ts.Times), n)
	}
	if !acyclic && !(ts.TimePerCycle > 0 && !math.IsInf(ts.TimePerCycle, 0)) {
		return nil, fmt.Errorf("alembic: a time sampling has time per cycle %g", ts.TimePerCycle)
	}
	out := make([]float64, n)
	for i := range out {
		if acyclic {
			out[i] = ts.Times[i]
		} else {
			k := len(ts.Times)
			out[i] = ts.Times[i%k] + float64(i/k)*ts.TimePerCycle
		}
		if math.IsNaN(out[i]) || math.IsInf(out[i], 0) || (i > 0 && !(out[i] > out[i-1])) {
			return nil, errors.New("alembic: the sample times are not finite and increasing")
		}
	}
	return out, nil
}

type decoder struct {
	info *ArchiveInfo
	rep  *DecodeReport
	// frames is the sample count of the changing properties, ts their time sampling and first the first of them; most is the largest sample count of any property read, on time sampling mostTS.
	frames int
	ts     uint32
	first  string
	most   int
	mostTS uint32
	// held counts the float32 values the decoded geometry holds, against maxValues.
	held int
}

// hold counts n more float32 values of geometry for what, before they are allocated, and refuses them past maxValues.
func (d *decoder) hold(n int, what string) error {
	if n > maxValues-d.held {
		return fmt.Errorf("alembic: %s expands to more than the %d values Kiln holds of an archive's geometry", what, maxValues)
	}
	d.held += n
	return nil
}

func (d *decoder) skip(kind, target, detail string) {
	d.rep.Skipped = append(d.rep.Skipped, Skip{Kind: kind, Target: target, Detail: detail})
}

// track checks a property's sampling against the archive's: every changing property must have the same sample count on the same time sampling.
func (d *decoder) track(p *Property, what string) error {
	if p.NumSamples > maxSamples {
		return fmt.Errorf("alembic: %s has %d samples, more than the %d Kiln reads", what, p.NumSamples, maxSamples)
	}
	if int(p.TimeSampling) >= len(d.info.TimeSamplings) {
		return fmt.Errorf("alembic: %s names time sampling %d of %d", what, p.TimeSampling, len(d.info.TimeSamplings))
	}
	// The default sampling is a placeholder of one sample a second, so a sampling of as many samples a property names wins over it.
	if p.NumSamples > d.most || (p.NumSamples == d.most && d.mostTS == 0) {
		d.most, d.mostTS = p.NumSamples, p.TimeSampling
	}
	if p.Constant() {
		return nil
	}
	if d.frames == 0 {
		d.frames, d.ts, d.first = p.NumSamples, p.TimeSampling, what
		return nil
	}
	if p.NumSamples != d.frames {
		return fmt.Errorf("alembic: %s has %d samples and %s %d; every changing property must share one sampling", what, p.NumSamples, d.first, d.frames)
	}
	if a, b := d.info.TimeSamplings[p.TimeSampling], d.info.TimeSamplings[d.ts]; a.TimePerCycle != b.TimePerCycle || !equalFloats(a.Times, b.Times) {
		return fmt.Errorf("alembic: %s and %s change on different time samplings", what, d.first)
	}
	return nil
}

func equalFloats(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// values reads a scalar or array property of the given pod and extent: one sample when it does not change, else every sample, each as its raw values.
func (d *decoder) values(p *Property, what string, array bool, pod uint8, extent int) ([][]byte, error) {
	if p.Compound || p.Array != array || p.Pod != pod || p.Extent != extent {
		return nil, fmt.Errorf("alembic: %s is not %s", what, typeName(array, pod, extent))
	}
	elem := podSize[pod] * extent
	if elem == 0 {
		return nil, fmt.Errorf("alembic: %s has extent %d", what, extent)
	}
	if p.NumSamples == 0 {
		return nil, fmt.Errorf("alembic: %s has no samples", what)
	}
	if err := d.track(p, what); err != nil {
		return nil, err
	}
	n := 1
	if !p.Constant() {
		n = p.NumSamples
	}
	out := make([][]byte, n)
	for i := range out {
		b, err := p.Sample(i)
		if err != nil {
			return nil, err
		}
		if len(b)%elem != 0 || (!array && len(b) != elem) {
			return nil, fmt.Errorf("alembic: %s sample %d holds %d bytes, not whole %s values", what, i, len(b), typeName(array, pod, extent))
		}
		out[i] = b
	}
	return out, nil
}

func typeName(array bool, pod uint8, extent int) string {
	kind := "a scalar"
	if array {
		kind = "an array"
	}
	name := map[uint8]string{podBool: "bool", podUint8: "uint8", podInt16: "int16", podUint32: "uint32", podInt32: "int32", podFloat32: "float32", podFloat64: "float64"}[pod]
	return fmt.Sprintf("%s of %s[%d]", kind, name, extent)
}

func f32At(b []byte, i int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:])) }

func vec3s(b []byte) [][3]float32 {
	out := make([][3]float32, len(b)/12)
	for i := range out {
		out[i] = [3]float32{f32At(b, 3*i), f32At(b, 3*i+1), f32At(b, 3*i+2)}
	}
	return out
}

func int32s(b []byte) []int32 {
	out := make([]int32, len(b)/4)
	for i := range out {
		out[i] = int32(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return out
}

// children decodes the children of o, an object at path, under the Xform parent (nil at the top, where xforms collects them) whose world matrices are world.
func (d *decoder) children(o *Object, path string, parent *Xform, world [][16]float64, xforms *[]*Xform) error {
	for _, c := range o.Children {
		cpath := path + "/" + c.Name
		schema := c.Meta["schema"]
		switch {
		case strings.HasPrefix(schema, "AbcGeom_Xform_v"):
			x, w, err := d.xform(c, cpath, world)
			if err != nil {
				return err
			}
			if parent == nil {
				*xforms = append(*xforms, x)
			} else {
				parent.Xforms = append(parent.Xforms, x)
			}
			if err := d.children(c, cpath, x, w, xforms); err != nil {
				return err
			}
			continue
		case schema == polyMeshSchema || schema == subDSchema:
			m, err := d.polyMesh(c, cpath, schema == subDSchema)
			if err != nil {
				return err
			}
			holder := parent
			if holder == nil {
				holder = &Xform{Name: c.Name, Matrices: [][16]float64{identity16()}}
				*xforms = append(*xforms, holder)
				d.skip("xform", cpath, "the mesh lies outside any Xform; it gets an identity Xform of its own name")
			}
			holder.Meshes = append(holder.Meshes, m)
		case schema == curvesSchema:
			cv, err := d.curves(c, cpath)
			if err != nil {
				return err
			}
			if cv != nil {
				holder := parent
				if holder == nil {
					holder = &Xform{Name: c.Name, Matrices: [][16]float64{identity16()}}
					*xforms = append(*xforms, holder)
					d.skip("xform", cpath, "the curves lie outside any Xform; they get an identity Xform of their own name")
				}
				holder.Curves = append(holder.Curves, cv)
			}
		default:
			detail := "an object without a schema"
			if schema != "" {
				detail = "a " + schema + " object"
			}
			d.skip("object", cpath, detail+" is not read; its children are")
		}
		if len(c.Children) > 0 && (schema == polyMeshSchema || schema == subDSchema || schema == curvesSchema) {
			d.skip("hierarchy", cpath, "the geometry's children are read as its Xform's")
		}
		if err := d.children(c, cpath, parent, world, xforms); err != nil {
			return err
		}
	}
	return nil
}

func identity16() [16]float64 { return [16]float64{0: 1, 5: 1, 10: 1, 15: 1} }

// constantSample reads sample 0 of a property that must not change.
func (d *decoder) constantSample(p *Property, what string, array bool, pod uint8, extent int) ([]byte, error) {
	s, err := d.values(p, what, array, pod, extent)
	if err != nil {
		return nil, err
	}
	if len(s) > 1 {
		return nil, fmt.Errorf("alembic: %s changes over time, which Kiln does not read", what)
	}
	return s[0], nil
}

// xform decodes an Xform object's matrices, one per sample of its .vals or one constant one, and its world matrices under a parent placed by world.
func (d *decoder) xform(o *Object, path string, world [][16]float64) (*Xform, [][16]float64, error) {
	x := o.Prop(".xform")
	if x == nil || !x.Compound {
		return nil, nil, fmt.Errorf("alembic: xform %s has no .xform compound", path)
	}
	out := &Xform{Name: o.Name}
	var ops []byte
	if p := x.Prop(".ops"); p != nil {
		b, err := d.constantSample(p, path+" .ops", p.Array, podUint8, p.Extent)
		if err != nil {
			return nil, nil, err
		}
		ops = b
	}
	channels := 0
	for _, op := range ops {
		n, ok := opChannels[op>>4]
		if !ok {
			return nil, nil, fmt.Errorf("alembic: xform %s has operation type %d", path, op>>4)
		}
		channels += n
	}
	inherits := true
	if p := x.Prop(".inherits"); p != nil {
		b, err := d.constantSample(p, path+" .inherits", false, podBool, 1)
		if err != nil {
			return nil, nil, err
		}
		inherits = b[0] != 0
	}
	vals := [][]byte{nil}
	if channels > 0 {
		p := x.Prop(".vals")
		if p == nil {
			return nil, nil, fmt.Errorf("alembic: xform %s has operations but no .vals", path)
		}
		// XformSample keeps more than 256 channels in an array property.
		s, err := d.values(p, path+" .vals", p.Array, podFloat64, p.Extent)
		if err != nil {
			return nil, nil, err
		}
		vals = s
	}
	for i, b := range vals {
		if len(b) != 8*channels {
			return nil, nil, fmt.Errorf("alembic: xform %s sample %d has %d channels for %d", path, i, len(b)/8, channels)
		}
		m, err := opsMatrix(ops, b)
		if err != nil {
			return nil, nil, fmt.Errorf("alembic: xform %s: %w", path, err)
		}
		out.Matrices = append(out.Matrices, m)
	}
	if p := x.Prop(".arbGeomParams"); p != nil {
		ps, err := d.params(p, path)
		if err != nil {
			return nil, nil, err
		}
		out.Params = ps
	}
	if world == nil {
		world = [][16]float64{identity16()}
	}
	n := max(len(world), len(out.Matrices))
	if len(world) > 1 && len(out.Matrices) > 1 && len(world) != len(out.Matrices) {
		return nil, nil, fmt.Errorf("alembic: xform %s has %d samples under a parent of %d", path, len(out.Matrices), len(world))
	}
	at := func(ms [][16]float64, f int) polymesh.Mat4 { return polymesh.Mat4(ms[min(f, len(ms)-1)]) }
	childWorld := make([][16]float64, n)
	var local [][16]float64
	if !inherits {
		d.skip("inherits", path, "the xform does not inherit its parent's transform; its matrix is made relative to the parent")
		local = make([][16]float64, n)
	}
	for f := range n {
		m := at(out.Matrices, f)
		if inherits {
			childWorld[f] = at(world, f).Mul(m)
			continue
		}
		inv, ok := at(world, f).Inverse()
		if !ok {
			return nil, nil, fmt.Errorf("alembic: xform %s does not inherit a singular parent transform", path)
		}
		childWorld[f] = m
		local[f] = inv.Mul(m)
	}
	if local != nil {
		out.Matrices = local
	}
	return out, childWorld, nil
}

// opsMatrix is XformSample::getMatrix: each operation's matrix from its channels, the first outermost, as column-major matrices for column vectors. A single matrix operation is its channels as they are.
func opsMatrix(ops []byte, b []byte) ([16]float64, error) {
	ch := make([]float64, len(b)/8)
	for i := range ch {
		ch[i] = math.Float64frombits(binary.LittleEndian.Uint64(b[8*i:]))
		if math.IsNaN(ch[i]) || math.IsInf(ch[i], 0) {
			return [16]float64{}, errors.New("a channel is not finite")
		}
	}
	var out polymesh.Mat4
	for i, op := range ops {
		var m polymesh.Mat4
		n := opChannels[op>>4]
		c := ch[:n]
		ch = ch[n:]
		switch op >> 4 {
		case 0:
			m = polymesh.Scale([3]float64{c[0], c[1], c[2]})
		case 1:
			m = polymesh.Translate([3]float64{c[0], c[1], c[2]})
		case 2:
			m = polymesh.Rotate([3]float64{c[0], c[1], c[2]}, c[3])
		case 3:
			copy(m[:], c)
		case 4:
			m = polymesh.Rotate([3]float64{1, 0, 0}, c[0])
		case 5:
			m = polymesh.Rotate([3]float64{0, 1, 0}, c[0])
		case 6:
			m = polymesh.Rotate([3]float64{0, 0, 1}, c[0])
		}
		if i == 0 {
			out = m
		} else {
			out = out.Mul(m)
		}
	}
	if len(ops) == 0 {
		out = polymesh.Identity()
	}
	return [16]float64(out), nil
}

// params decodes an .arbGeomParams compound into the params Encode writes: int16, int32 and V2f arrays. Others are skipped, and a changing one reads its first sample.
func (d *decoder) params(c *Property, path string) ([]Param, error) {
	var out []Param
	for _, p := range c.Props {
		what := path + " " + p.Name
		if p.Compound || !p.Array {
			d.skip("param", what, "indexed and scalar arbitrary parameters are not read")
			continue
		}
		pr := Param{Name: p.Name, Scope: Scope(p.Meta["geoScope"])}
		var pod uint8
		extent := 1
		switch {
		case p.Pod == podInt16 && p.Extent == 1:
			pod = podInt16
		case p.Pod == podInt32 && p.Extent == 1:
			pod = podInt32
		case p.Pod == podFloat32 && p.Extent == 2:
			pod, extent = podFloat32, 2
		default:
			d.skip("param", what, "only int16, int32 and float32[2] arbitrary parameters are read")
			continue
		}
		s, err := d.values(p, what, true, pod, extent)
		if err != nil {
			return nil, err
		}
		if len(s) > 1 {
			d.skip("param", what, "the parameter changes over time; its first sample is read")
		}
		b := s[0]
		switch pod {
		case podInt16:
			pr.Int16 = make([]int16, len(b)/2)
			for i := range pr.Int16 {
				pr.Int16[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
			}
		case podInt32:
			pr.Int32 = int32s(b)
		default:
			pr.V2f = make([][2]float32, len(b)/8)
			for i := range pr.V2f {
				pr.V2f[i] = [2]float32{f32At(b, 2*i), f32At(b, 2*i+1)}
			}
		}
		out = append(out, pr)
	}
	return out, nil
}

// geomParam reads geom param name of the .geom compound g, of float32 values of extent, expanded to one value per corner, per sample (one sample when it does not change, and only the first when first is set). Indexed params (a compound of .vals and .indices) are looked up. The scope is the param's geoScope, or, without one, the one its count matches. A param that does not fit is skipped and nil returned.
func (d *decoder) geomParam(g *Property, name, path string, extent int, faceIndices, counts []int32, nv int, first bool) ([][]float32, error) {
	p := g.Prop(name)
	if p == nil {
		return nil, nil
	}
	what := path + " " + name
	vals, idx := p, (*Property)(nil)
	if p.Compound {
		vals, idx = p.Prop(".vals"), p.Prop(".indices")
		if vals == nil || idx == nil {
			d.skip("param", what, "an indexed param needs .vals and .indices")
			return nil, nil
		}
	}
	if vals.Compound || !vals.Array || vals.Pod != podFloat32 || vals.Extent != extent {
		d.skip("param", what, fmt.Sprintf("only float32[%d] values are read", extent))
		return nil, nil
	}
	if vals.NumSamples == 0 {
		d.skip("param", what, "the param has no samples")
		return nil, nil
	}
	samples, err := d.values(vals, what, true, podFloat32, extent)
	if err != nil {
		return nil, err
	}
	var indices []int32
	if idx != nil {
		b, err := d.constantSample(idx, what+" .indices", true, podUint32, 1)
		if err != nil {
			return nil, err
		}
		indices = int32s(b)
	}
	corners := len(faceIndices)
	count := func(s []byte) int {
		if indices != nil {
			return len(indices)
		}
		return len(s) / (4 * extent)
	}
	scope := Scope(p.Meta["geoScope"])
	if scope == "" {
		switch count(samples[0]) {
		case corners:
			scope = ScopeFaceVarying
		case nv:
			scope = ScopeVertex
		case len(counts):
			scope = ScopeUniform
		case 1:
			scope = ScopeConstant
		}
	}
	want := map[Scope]int{ScopeFaceVarying: corners, ScopeVertex: nv, "var": nv, ScopeUniform: len(counts), ScopeConstant: 1}
	n, ok := want[scope]
	if !ok {
		d.skip("param", what, fmt.Sprintf("scope %q is not read", scope))
		return nil, nil
	}
	for si, s := range samples {
		if count(s) != n && !(scope == ScopeConstant && count(s) >= 1) {
			d.skip("param", what, fmt.Sprintf("sample %d holds %d values where %s scope needs %d", si, count(s), scope, n))
			return nil, nil
		}
	}
	if first && len(samples) > 1 {
		d.skip(name, path, "the values change over time; their first sample is read")
		samples = samples[:1]
	}
	return memo(samples, func(s []byte) ([]float32, error) {
		if err := d.hold(corners*extent, what); err != nil {
			return nil, err
		}
		nvals := len(s) / (4 * extent)
		value := func(e int) (int, bool) {
			if indices != nil {
				e = int(indices[e])
			}
			return e, e >= 0 && e < nvals
		}
		vs := make([]float32, 0, corners*extent)
		// face is one past the face of corner c; empty faces are passed over, and the counts add up to the corners.
		face, left := 0, 0
		for c, v := range faceIndices {
			for left == 0 {
				left = int(counts[face])
				face++
			}
			left--
			e := 0
			switch scope {
			case ScopeFaceVarying:
				e = c
			case ScopeVertex, "var":
				e = int(v)
			case ScopeUniform:
				e = face - 1
			}
			e, ok := value(e)
			if !ok {
				return nil, fmt.Errorf("alembic: %s indexes value %d of %d", what, e, nvals)
			}
			for k := range extent {
				vs = append(vs, f32At(s, e*extent+k))
			}
		}
		return vs, nil
	})
}

// memo calls f once for each distinct sample, so the frames over which a file holds one sample share what it decodes to rather than each taking a copy.
func memo[S ~[]E, E, T any](samples []S, f func(S) (T, error)) ([]T, error) {
	out := make([]T, len(samples))
	seen := map[*E]T{}
	for i, s := range samples {
		var key *E
		if len(s) > 0 {
			key = &s[0]
		}
		v, ok := seen[key]
		if !ok {
			var err error
			if v, err = f(s); err != nil {
				return nil, err
			}
			seen[key] = v
		}
		out[i] = v
	}
	return out, nil
}

// polyMesh decodes a PolyMesh or SubD object: its positions per sample, triangles counter-clockwise, and normals and texture coordinates per vertex, a vertex split where its corners' values differ.
func (d *decoder) polyMesh(o *Object, path string, subd bool) (*PolyMesh, error) {
	g := o.Prop(".geom")
	if g == nil || !g.Compound {
		return nil, fmt.Errorf("alembic: mesh %s has no .geom compound", path)
	}
	if subd {
		d.skip("subd", path, "the subdivision surface is read as its control cage")
	}
	need := func(name string) (*Property, error) {
		if p := g.Prop(name); p != nil {
			return p, nil
		}
		return nil, fmt.Errorf("alembic: mesh %s has no %s", path, name)
	}
	pp, err := need("P")
	if err != nil {
		return nil, err
	}
	ps, err := d.values(pp, path+" P", true, podFloat32, 3)
	if err != nil {
		return nil, err
	}
	topo := [2][]int32{}
	for i, name := range []string{".faceIndices", ".faceCounts"} {
		p, err := need(name)
		if err != nil {
			return nil, err
		}
		s, err := d.values(p, path+" "+name, true, podInt32, 1)
		if err != nil {
			return nil, err
		}
		if len(s) > 1 {
			return nil, fmt.Errorf("alembic: mesh %s changes its topology over time; Kiln reads caches of constant topology", path)
		}
		topo[i] = int32s(s[0])
	}
	faceIndices, counts := topo[0], topo[1]
	m := &PolyMesh{Name: o.Name}
	nv := len(ps[0]) / 12
	for f, s := range ps {
		if len(s)/12 != nv {
			return nil, fmt.Errorf("alembic: mesh %s changes its vertex count from %d to %d at sample %d", path, nv, len(s)/12, f)
		}
	}
	if m.P, err = memo(ps, func(s []byte) ([][3]float32, error) {
		if err := d.hold(3*nv, path+" P"); err != nil {
			return nil, err
		}
		return vec3s(s), nil
	}); err != nil {
		return nil, err
	}
	total := 0
	for _, c := range counts {
		if c < 0 || int(c) > len(faceIndices)-total {
			return nil, fmt.Errorf("alembic: mesh %s face counts do not add up to its %d face indices", path, len(faceIndices))
		}
		total += int(c)
	}
	if total != len(faceIndices) {
		return nil, fmt.Errorf("alembic: mesh %s face counts add up to %d of its %d face indices", path, total, len(faceIndices))
	}
	for _, v := range faceIndices {
		if v < 0 || int(v) >= nv {
			return nil, fmt.Errorf("alembic: mesh %s indexes vertex %d of %d", path, v, nv)
		}
	}
	for _, c := range counts {
		if c > 0 {
			d.rep.Polygons++
		}
	}
	uvs, err := d.geomParam(g, "uv", path, 2, faceIndices, counts, nv, true)
	if err != nil {
		return nil, err
	}
	ns, err := d.geomParam(g, "N", path, 3, faceIndices, counts, nv, false)
	if err != nil {
		return nil, err
	}
	if arb := g.Prop(".arbGeomParams"); arb != nil {
		for _, p := range arb.Props {
			d.skip("param", path+" "+p.Name, "a mesh's arbitrary parameters are not read")
		}
	}

	// Corners whose vertex already has other values become new vertices, so each vertex keeps one normal and one texture coordinate.
	vert := make([]uint32, len(faceIndices))
	src := make([]uint32, nv)
	def := make([]int, nv)
	for v := range nv {
		src[v], def[v] = uint32(v), -1
	}
	if uvs != nil || ns != nil {
		// Each distinct sample once: the values of corner c are those of 2c and 3c onward in each.
		var attrs [][]float32
		var widths []int
		for i, a := range [][][]float32{uvs, ns} {
			seen := map[*float32]bool{}
			for _, s := range a {
				if len(s) > 0 && !seen[&s[0]] {
					seen[&s[0]] = true
					attrs = append(attrs, s)
					widths = append(widths, 2+i)
				}
			}
		}
		same := func(a, b int) bool {
			for i, s := range attrs {
				w := widths[i]
				for k := range w {
					if math.Float32bits(s[w*a+k]) != math.Float32bits(s[w*b+k]) {
						return false
					}
				}
			}
			return true
		}
		hash := func(c int) uint64 {
			h := uint64(14695981039346656037)
			for i, s := range attrs {
				w := widths[i]
				for k := range w {
					h = (h ^ uint64(math.Float32bits(s[w*c+k]))) * 1099511628211
				}
			}
			return h
		}
		type splitKey struct {
			v uint32
			h uint64
		}
		split := map[splitKey][]uint32{}
		for c, v := range faceIndices {
			if def[v] < 0 {
				def[v] = c
			}
			if same(c, def[v]) {
				vert[c] = uint32(v)
				continue
			}
			k := splitKey{uint32(v), hash(c)}
			found := false
			for _, nvx := range split[k] {
				if same(c, def[nvx]) {
					vert[c], found = nvx, true
					break
				}
			}
			if !found {
				nvx := uint32(len(src))
				split[k] = append(split[k], nvx)
				src = append(src, uint32(v))
				def = append(def, c)
				vert[c] = nvx
			}
		}
		if len(src) > nv {
			d.skip("split", path, fmt.Sprintf("%d vertices whose corners carry different normals or texture coordinates are split", len(src)-nv))
		}
	} else {
		for c, v := range faceIndices {
			vert[c] = uint32(v)
		}
	}
	if len(src) > nv {
		if m.P, err = memo(m.P, func(frame [][3]float32) ([][3]float32, error) {
			if err := d.hold(3*(len(src)-nv), path+" P"); err != nil {
				return nil, err
			}
			for _, v := range src[nv:] {
				frame = append(frame, frame[v])
			}
			return frame, nil
		}); err != nil {
			return nil, err
		}
	}
	if uvs != nil {
		if err := d.hold(2*len(src), path+" uv"); err != nil {
			return nil, err
		}
		m.UV = make([][2]float32, len(src))
		for v, c := range def {
			if c >= 0 {
				m.UV[v] = [2]float32{uvs[0][2*c], 1 - uvs[0][2*c+1]}
			}
		}
	}
	if ns != nil {
		if m.N, err = memo(ns, func(n []float32) ([][3]float32, error) {
			if err := d.hold(3*len(src), path+" N"); err != nil {
				return nil, err
			}
			frame := make([][3]float32, len(src))
			for v, c := range def {
				if c >= 0 {
					frame[v] = [3]float32{n[3*c], n[3*c+1], n[3*c+2]}
				}
			}
			return frame, nil
		}); err != nil {
			return nil, err
		}
	}

	// Alembic winds faces clockwise: a triangle a, b, c reads as a, c, b, and a larger polygon is ear-clipped as stored, or fanned from its first corner past maxEarClip corners, and each of its triangles turned the same way.
	start := 0
	for _, c := range counts {
		n := int(c)
		face := vert[start : start+n]
		switch {
		case n < 3:
			if n > 0 {
				d.skip("face", path, "faces of fewer than three corners are left out")
			}
		case n == 3:
			m.Triangles = append(m.Triangles, face[0], face[2], face[1])
		case n > maxEarClip:
			for k := 1; k+1 < n; k++ {
				m.Triangles = append(m.Triangles, face[0], face[k+1], face[k])
			}
		default:
			pts := make([][3]float64, n)
			for i, v := range face {
				p := m.P[0][v]
				pts[i] = [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}
			}
			for _, t := range polymesh.Triangulate(pts) {
				m.Triangles = append(m.Triangles, face[t[0]], face[t[2]], face[t[1]])
			}
		}
		if n >= 3 {
			m.Faces = append(m.Faces, uint32(n))
		}
		start += n
	}
	if len(m.Triangles) == 0 {
		return nil, fmt.Errorf("alembic: mesh %s has no faces", path)
	}
	return m, nil
}

// curves decodes a Curves object of linear, non-periodic curves, its widths expanded to one per point. Other curve types are skipped with nil returned, and changing curves read their first sample.
func (d *decoder) curves(o *Object, path string) (*Curves, error) {
	g := o.Prop(".geom")
	if g == nil || !g.Compound {
		return nil, fmt.Errorf("alembic: curves %s has no .geom compound", path)
	}
	bt := g.Prop("curveBasisAndType")
	if bt == nil {
		d.skip("curves", path, "curves without a curveBasisAndType are not read")
		return nil, nil
	}
	b, err := d.values(bt, path+" curveBasisAndType", false, podUint8, 4)
	if err != nil {
		return nil, err
	}
	if b[0][0] != curveLinear || b[0][1] != 0 {
		d.skip("curves", path, "only linear, non-periodic curves are read")
		return nil, nil
	}
	first := func(name string, pod uint8, extent int, required bool) ([]byte, error) {
		p := g.Prop(name)
		if p == nil {
			if required {
				return nil, fmt.Errorf("alembic: curves %s has no %s", path, name)
			}
			return nil, nil
		}
		s, err := d.values(p, path+" "+name, true, pod, extent)
		if err != nil {
			return nil, err
		}
		if len(s) > 1 {
			d.skip("curves", path+" "+name, "the curves change over time; their first sample is read")
		}
		return s[0], nil
	}
	pb, err := first("P", podFloat32, 3, true)
	if err != nil {
		return nil, err
	}
	cb, err := first("nVertices", podInt32, 1, true)
	if err != nil {
		return nil, err
	}
	c := &Curves{Name: o.Name, Counts: int32s(cb), P: vec3s(pb)}
	total := 0
	for _, n := range c.Counts {
		if n < 0 || int(n) > len(c.P)-total {
			return nil, fmt.Errorf("alembic: curves %s counts do not add up to its %d points", path, len(c.P))
		}
		total += int(n)
	}
	if total != len(c.P) {
		return nil, fmt.Errorf("alembic: curves %s counts add up to %d of its %d points", path, total, len(c.P))
	}
	if p := g.Prop("width"); p != nil {
		if p.Compound || !p.Array || p.Pod != podFloat32 || p.Extent != 1 {
			d.skip("width", path, "only non-indexed float32 widths are read")
		} else {
			wb, err := first("width", podFloat32, 1, false)
			if err != nil {
				return nil, err
			}
			w := make([]float32, len(wb)/4)
			for i := range w {
				w[i] = f32At(wb, i)
			}
			switch {
			case len(w) == len(c.P):
				c.Widths = w
			case len(w) == 1:
				c.Widths = make([]float32, len(c.P))
				for i := range c.Widths {
					c.Widths[i] = w[0]
				}
			case len(w) == len(c.Counts):
				for i, n := range c.Counts {
					for range n {
						c.Widths = append(c.Widths, w[i])
					}
				}
			default:
				d.skip("width", path, fmt.Sprintf("%d widths fit neither the %d points nor the %d curves", len(w), len(c.P), len(c.Counts)))
			}
		}
	}
	if p := g.Prop(".arbGeomParams"); p != nil {
		ps, err := d.params(p, path)
		if err != nil {
			return nil, err
		}
		c.Params = ps
	}
	return c, nil
}
