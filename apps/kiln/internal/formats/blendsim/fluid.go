package blendsim

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The Fluid modifier's kinds (FluidModifierData.type), its domain's kinds and flags, and the formats of its mesh cache, as Blender 5.2 writes them.
const (
	fluidDomain = 1

	domainGas    = 0
	domainLiquid = 1

	domainAdaptive = 1 << 7
	domainMesh     = 1 << 9

	meshOBJ  = 8
	meshBOBJ = 16
)

// fluidDomainSettings returns the domain settings of Fluid modifier md, invalid for a flow or effector.
func fluidDomainSettings(md blend.Modifier) blend.Value {
	if md.Value.Int("type") != fluidDomain {
		return blend.Value{}
	}
	return md.Value.Get("domain")
}

// FluidFrames returns the frames whose liquid mesh the cache of Fluid modifier md holds, in order, and those it holds but that cannot be read, reading each file of the cache's range once; nil for a modifier that is not a liquid domain with a mesh cache.
func FluidFrames(md blend.Modifier) ([]int, []BadFrame) {
	ds := fluidDomainSettings(md)
	if !ds.Valid() || meshCacheProblem(ds) != nil || md.Open == nil {
		return nil, nil
	}
	var out []int
	var damaged []BadFrame
	end, missing := min(int(ds.Int("cache_frame_end")), blend.MaxFrame), 0
	for f := max(int(ds.Int("cache_frame_start")), -blend.MaxFrame); f <= end; f++ {
		_, err := liquidMesh(ds, md.Open, f)
		if errors.Is(err, fs.ErrNotExist) {
			if missing++; missing == maxGap && f < end {
				damaged = append(damaged, BadFrame{f, errGap(end)})
				break
			}
			continue
		}
		missing = 0
		if err != nil {
			damaged = append(damaged, BadFrame{f, err})
		} else {
			out = append(out, f)
		}
	}
	return out, damaged
}

// liquidMesh reads the liquid mesh the domain settings ds cache for frame, an error wrapping fs.ErrNotExist when the cache does not hold it.
func liquidMesh(ds blend.Value, open func(string) ([]byte, error), frame int) (*blend.Mesh, error) {
	file := fluidMeshFile(ds, frame)
	data, err := open(file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	parse := parseBOBJ
	if ds.Int("cache_mesh_format") == meshOBJ {
		parse = parseLiquidOBJ
	}
	m, err := parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return m, nil
}

// meshCacheProblem says why the domain settings ds have no liquid mesh cache kiln reads, nil when they have one.
func meshCacheProblem(ds blend.Value) error {
	switch {
	case ds.Int("type") == domainGas:
		return errors.New("a gas domain's smoke is a volume cache, which glTF has no place for; the domain is read as its mesh")
	case ds.Int("type") != domainLiquid:
		return fmt.Errorf("the domain is of kind %d, which kiln does not know", ds.Int("type"))
	case ds.Int("flags")&domainMesh == 0:
		return errors.New("the liquid domain caches no mesh, only its particles; turn on Mesh and bake again")
	case ds.Int("flags")&domainAdaptive != 0:
		return errors.New("the domain is adaptive, and its cached meshes lie in a grid that moves with the liquid, which the file does not record")
	case ds.Int("cache_frame_offset") != 0:
		return errors.New("the cache is offset from the scene's frames, which kiln does not read")
	}
	switch ds.Int("cache_mesh_format") {
	case meshBOBJ, meshOBJ:
		return nil
	}
	return fmt.Errorf("the liquid mesh cache is in format %d, which kiln does not know", ds.Int("cache_mesh_format"))
}

// fluidMeshFile is the path, as Blender names it, of the liquid mesh the domain settings ds cache for frame.
func fluidMeshFile(ds blend.Value, frame int) string {
	ext := "bobj.gz"
	if ds.Int("cache_mesh_format") == meshOBJ {
		ext = "obj"
	}
	return fmt.Sprintf("%s/mesh/fluid_mesh_%04d.%s", strings.TrimSuffix(ds.String("cache_directory"), "/"), frame, ext)
}

// fluid evaluates a Fluid modifier as Blender shows it: a liquid domain with a mesh cache becomes the liquid's surface at the scene's frame, and stays the mesh it was at a frame the cache does not hold; a flow or effector keeps its mesh. A gas domain, a liquid domain without a mesh cache or one kiln cannot place is an error, and the domain keeps its mesh.
func fluid(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	if md.Value.Int("type") != fluidDomain {
		return m, nil
	}
	ds := fluidDomainSettings(md)
	if !ds.Valid() {
		return nil, errors.New("the domain has no settings")
	}
	if err := meshCacheProblem(ds); err != nil {
		return nil, err
	}
	if md.Scene == nil {
		return nil, errors.New("no scene frame was given to read its cache at")
	}
	if md.Open == nil {
		return nil, errors.New("its mesh cache cannot be read: no directory was given to read it from")
	}
	f := int(math.Floor(md.Scene.Frame + 1e-6))
	if f < int(ds.Int("cache_frame_start")) || f > int(ds.Int("cache_frame_end")) {
		return m, nil
	}
	liquid, err := liquidMesh(ds, md.Open, f)
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	placeLiquid(liquid, o, m)
	liquid.Name, liquid.Materials = m.Name, m.Materials
	// The liquid takes the shading of the domain mesh's first face.
	if len(m.SharpFaces) > 0 && m.SharpFaces[0] {
		liquid.SharpFaces = make([]bool, len(liquid.FaceOffsets)-1)
		for i := range liquid.SharpFaces {
			liquid.SharpFaces[i] = true
		}
	}
	return liquid, nil
}

// placeLiquid moves the cached liquid mesh into the domain object's space: the cache keeps it in units of the domain's longest side in the world, about the centre of the domain mesh m's bounds.
func placeLiquid(liquid *blend.Mesh, o *blend.Object, m *blend.Mesh) {
	if len(m.Positions) == 0 {
		return
	}
	lo, hi := m.Positions[0], m.Positions[0]
	for _, p := range m.Positions {
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
		}
	}
	size := 0.0
	for k := range 3 {
		// Column k of the world matrix is the domain's k axis in the world, as long as its scale.
		axis := math.Sqrt(o.World[4*k]*o.World[4*k] + o.World[4*k+1]*o.World[4*k+1] + o.World[4*k+2]*o.World[4*k+2])
		size = max(size, float64(hi[k]-lo[k])*axis)
	}
	for i, p := range liquid.Positions {
		for k := range 3 {
			liquid.Positions[i][k] = float32(float64(lo[k]+hi[k])/2 + float64(p[k])*size)
		}
	}
}

// parseBOBJ reads a liquid mesh cached as a .bobj.gz file: gzip over little-endian counts and arrays, the vertex count and 3 float32s per vertex, the normal count and 3 float32s per normal, then the triangle count and 3 int32 vertex indices per triangle.
func parseBOBJ(data []byte) (*blend.Mesh, error) {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	raw, err := blend.Inflate(zr, len(data))
	if err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	off := 0
	count := func(per int) (int, error) {
		if off+4 > len(raw) {
			return 0, errors.New("the file ends before a count")
		}
		n := int(int32(le.Uint32(raw[off:])))
		off += 4
		if n < 0 || n > (len(raw)-off)/per {
			return 0, fmt.Errorf("the file claims %d elements", n)
		}
		return n, nil
	}
	nv, err := count(12)
	if err != nil {
		return nil, err
	}
	m := &blend.Mesh{Positions: make([][3]float32, nv)}
	for i := range m.Positions {
		for k := range 3 {
			m.Positions[i][k] = math.Float32frombits(le.Uint32(raw[off:]))
			off += 4
		}
	}
	nn, err := count(12)
	if err != nil {
		return nil, err
	}
	off += nn * 12
	nt, err := count(12)
	if err != nil {
		return nil, err
	}
	m.FaceOffsets = make([]int32, 0, nt+1)
	m.CornerVerts = make([]int32, 0, 3*nt)
	for t := range nt {
		m.FaceOffsets = append(m.FaceOffsets, int32(3*t))
		for range 3 {
			v := int32(le.Uint32(raw[off:]))
			off += 4
			if v < 0 || int(v) >= nv {
				return nil, fmt.Errorf("triangle %d names vertex %d of %d", t, v, nv)
			}
			m.CornerVerts = append(m.CornerVerts, v)
		}
	}
	m.FaceOffsets = append(m.FaceOffsets, int32(len(m.CornerVerts)))
	return m, nil
}

// parseLiquidOBJ reads a liquid mesh cached as an .obj file: its v and f lines, faces naming vertices from 1 as v, v/t, v//n or v/t/n, in file order so the vertices keep Blender's numbering; normals and texture coordinates are left out, as Blender computes the liquid's normals.
func parseLiquidOBJ(data []byte) (*blend.Mesh, error) {
	m := &blend.Mesh{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	line := 0
	for sc.Scan() {
		line++
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "v":
			if len(fields) < 4 {
				return nil, fmt.Errorf("line %d: a vertex needs three coordinates", line)
			}
			var p [3]float32
			for k := range 3 {
				x, err := strconv.ParseFloat(fields[1+k], 32)
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", line, err)
				}
				p[k] = float32(x)
			}
			m.Positions = append(m.Positions, p)
		case "f":
			if len(fields) < 4 {
				return nil, fmt.Errorf("line %d: a face needs three vertices", line)
			}
			m.FaceOffsets = append(m.FaceOffsets, int32(len(m.CornerVerts)))
			for _, c := range fields[1:] {
				v, _, _ := strings.Cut(c, "/")
				i, err := strconv.Atoi(v)
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", line, err)
				}
				if i < 0 {
					i += len(m.Positions) + 1
				}
				if i < 1 || i > len(m.Positions) {
					return nil, fmt.Errorf("line %d: the face names vertex %d of %d", line, i, len(m.Positions))
				}
				m.CornerVerts = append(m.CornerVerts, int32(i-1))
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	m.FaceOffsets = append(m.FaceOffsets, int32(len(m.CornerVerts)))
	return m, nil
}
