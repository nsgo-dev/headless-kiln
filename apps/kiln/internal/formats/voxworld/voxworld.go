// Package voxworld turns a grid of coloured voxels into an NSGo Game voxel world: a version 1 pkg/voxel WorldDoc (`*.voxel.yaml`) with one block type per colour, each block carrying its colour, and one NSGo resource material file per MaterialID with its metal, glass or emission settings, which the world lists by path.
//
// The grid is in Kiln's axes, which are NSGo Game's: right-handed, Y up. Cell (x, y, z) becomes block (x, y, z), so the grid's minimum corner sits at the world origin and the world spans [0, Size) blocks along each axis. A MagicaVoxel model is Z up; sceneboids.ReadVoxGrid already turns it Y up.
package voxworld

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/voxwrite"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/voxel"
)

// MaterialBy chooses how blocks share a MaterialID, which groups a chunk mesh's faces into submeshes.
type MaterialBy string

const (
	// ByColor gives every block its own MaterialID, equal to its block ID, so each colour is one submesh.
	ByColor MaterialBy = "color"
	// ByKind gives blocks of one MagicaVoxel material type one MaterialID: KindMaterialIDs lists them.
	ByKind MaterialBy = "kind"
)

// KindMaterialIDs is the MaterialID each MagicaVoxel material type gets under ByKind, and the name of its material file.
var KindMaterialIDs = []struct {
	Kind voxwrite.Kind
	ID   uint32
	Name string
}{
	{voxwrite.Diffuse, 1, "diffuse"},
	{voxwrite.Metal, 2, "metal"},
	{voxwrite.Glass, 3, "glass"},
	{voxwrite.Emit, 4, "emit"},
}

// ErrNonSolidUnused reports an Options.NonSolid colour no voxel uses.
var ErrNonSolidUnused = errors.New("voxworld: a nonSolid colour matches no block")

// Options control Build.
type Options struct {
	// Name is the world's name, written as WorldDoc.Name.
	Name string
	// ChunkSize is the chunk edge in blocks, a power of two from 4 to 64; 0 is voxel.DefaultChunkSize.
	ChunkSize int
	// VoxelSize is one block's edge in world units; 0 is voxel.DefaultVoxelSize.
	VoxelSize float32
	// MaterialBy is ByColor when empty.
	MaterialBy MaterialBy
	// Names holds an optional block name for each swatch, such as a .vox MATL _name; an empty name becomes color_<rrggbb>.
	Names []string
	// NonSolid lists the sRGB colours whose blocks are nonSolid. Every colour must match a swatch some voxel uses.
	NonSolid [][3]uint8
	// MaterialsDir is the slash path of the directory holding the material files, relative to the world file's directory, such as "crate.materials"; the world's materials list names each MaterialID's file in it. Empty lists none.
	MaterialsDir string
}

// Block describes one block type of the world.
type Block struct {
	ID   uint16 `json:"id"`
	Name string `json:"name"`
	// Color is the block's sRGB colour as #rrggbb.
	Color string `json:"color"`
	// Kind is the MagicaVoxel material type: diffuse, metal, glass or emit.
	Kind         string `json:"kind"`
	MaterialID   uint32 `json:"materialId"`
	Transparent  bool   `json:"transparent,omitempty"`
	NonSolid     bool   `json:"nonSolid,omitempty"`
	Emissive     uint8  `json:"emissive,omitempty"`
	LightOpacity uint8  `json:"lightOpacity,omitempty"`
	// Voxels counts the blocks of this type in the world.
	Voxels int `json:"voxels"`
}

// Report describes a built world.
type Report struct {
	// Size is the world's extent in blocks along X, Y (up) and Z.
	Size      [3]int  `json:"size"`
	ChunkSize int     `json:"chunkSize"`
	VoxelSize float32 `json:"voxelSize"`
	// Chunks counts the non-empty chunks and Runs the run-length tokens they hold.
	Chunks int `json:"chunks"`
	Runs   int `json:"runs"`
	// Voxels counts the non-air blocks.
	Voxels     int        `json:"voxels"`
	MaterialBy MaterialBy `json:"materialBy"`
	Blocks     []Block    `json:"blocks"`
	// Materials counts the material files, one per MaterialID.
	Materials int `json:"materials"`
}

// Material is the NSGo resource material for one MaterialID.
type Material struct {
	ID       uint32
	Resource *resource.Material
}

// FileName is the name of material id's file in the materials directory: <id>.material.yaml, so a game finds a submesh's material from its MaterialID alone.
func FileName(id uint32) string { return strconv.FormatUint(uint64(id), 10) + ".material.yaml" }

// Result is a built world.
type Result struct {
	Doc       *voxel.WorldDoc
	Materials []Material
	Report    Report
}

// Build turns g into a world. Block IDs follow swatch order, which is palette order, and only swatches some voxel uses get one; the result depends only on g and opts, and its document passes voxel.Validate.
func Build(g *voxwrite.Grid, opts Options) (*Result, error) {
	if g == nil || len(g.Cells) != g.Size[0]*g.Size[1]*g.Size[2] {
		return nil, errors.New("voxworld: the grid's cells do not match its size")
	}
	cs := cmp.Or(opts.ChunkSize, voxel.DefaultChunkSize)
	if !voxel.ValidChunkSize(cs) {
		return nil, fmt.Errorf("voxworld: chunk size must be a power of two from %d to %d, got %d", voxel.MinChunkSize, voxel.MaxChunkSize, cs)
	}
	vs := opts.VoxelSize
	if vs == voxel.DefaultVoxelSize {
		vs = 0
	}
	if vs < 0 || math.IsNaN(float64(vs)) || math.IsInf(float64(vs), 0) {
		return nil, fmt.Errorf("voxworld: voxel size must be positive, got %v", opts.VoxelSize)
	}
	by := cmp.Or(opts.MaterialBy, ByColor)
	if by != ByColor && by != ByKind {
		return nil, fmt.Errorf("voxworld: materials group by color or kind, got %q", by)
	}

	counts := make([]int, len(g.Swatches)+1)
	for _, c := range g.Cells {
		if c < 0 || int(c) > len(g.Swatches) {
			return nil, fmt.Errorf("voxworld: cell names swatch %d of %d", c, len(g.Swatches))
		}
		counts[c]++
	}
	nonSolid := map[[3]uint8]bool{}
	for _, c := range opts.NonSolid {
		nonSolid[c] = false
	}

	// ids maps a swatch index plus one to its block ID, 0 for air and unused swatches.
	ids := make([]voxel.BlockID, len(g.Swatches)+1)
	doc := &voxel.WorldDoc{Version: voxel.FormatVersion, Name: opts.Name, ChunkSize: cs, VoxelSize: vs}
	rep := Report{Size: g.Size, ChunkSize: cs, VoxelSize: doc.EffectiveVoxelSize(), MaterialBy: by}
	names := map[string]bool{"air": true}
	for i, s := range g.Swatches {
		if counts[i+1] == 0 {
			continue
		}
		if len(doc.Palette) == math.MaxUint16 {
			return nil, fmt.Errorf("voxworld: more than %d block types", math.MaxUint16)
		}
		id := voxel.BlockID(len(doc.Palette) + 1)
		ids[i+1] = id
		hex := fmt.Sprintf("%02x%02x%02x", s.R, s.G, s.B)
		name := ""
		if i < len(opts.Names) {
			name = strings.TrimSpace(opts.Names[i])
		}
		if name == "" {
			name = "color_" + hex
		}
		if names[name] {
			name += "_" + strconv.Itoa(int(id))
		}
		names[name] = true
		b := voxel.BlockDoc{ID: id, Name: name, MaterialID: uint32(id), Color: "#" + hex}
		switch s.Material.Kind {
		case voxwrite.Glass:
			b.Transparent = true
			b.LightOpacity = level(1 - s.Material.Trans)
		case voxwrite.Emit:
			if e := s.Material.Emit; e > 0 {
				b.Emissive = max(1, level(e))
			}
		}
		if by == ByKind {
			b.MaterialID = kindMaterialID(s.Material.Kind)
		}
		col := [3]uint8{s.R, s.G, s.B}
		if _, ok := nonSolid[col]; ok {
			b.NonSolid, nonSolid[col] = true, true
		}
		doc.Palette = append(doc.Palette, b)
		rep.Blocks = append(rep.Blocks, Block{
			ID: uint16(id), Name: name, Color: "#" + hex, Kind: kindName(s.Material.Kind), MaterialID: b.MaterialID,
			Transparent: b.Transparent, NonSolid: b.NonSolid, Emissive: b.Emissive, LightOpacity: b.LightOpacity, Voxels: counts[i+1],
		})
		rep.Voxels += counts[i+1]
	}
	for _, c := range opts.NonSolid {
		if !nonSolid[c] {
			return nil, fmt.Errorf("%w: no voxel is coloured #%02x%02x%02x", ErrNonSolidUnused, c[0], c[1], c[2])
		}
	}

	nx, ny, nz := g.Size[0], g.Size[1], g.Size[2]
	ncx, ncy, ncz := (nx+cs-1)/cs, (ny+cs-1)/cs, (nz+cs-1)/cs
	blocks := make([]voxel.BlockID, cs*cs*cs)
	for cx := range ncx {
		for cy := range ncy {
			for cz := range ncz {
				clear(blocks)
				filled := false
				for ly := range cs {
					y := cy*cs + ly
					for lz := range cs {
						z := cz*cs + lz
						for lx := range cs {
							x := cx*cs + lx
							if x >= nx || y >= ny || z >= nz {
								continue
							}
							if id := ids[g.Cells[(z*ny+y)*nx+x]]; id != voxel.Air {
								blocks[(ly*cs+lz)*cs+lx] = id
								filled = true
							}
						}
					}
				}
				if !filled {
					continue
				}
				runs := encodeRuns(blocks)
				doc.Chunks = append(doc.Chunks, voxel.ChunkDoc{X: cx, Y: cy, Z: cz, Runs: runs})
				rep.Runs += len(runs)
			}
		}
	}
	rep.Chunks = len(doc.Chunks)

	mats, err := materials(g, ids, counts, doc, by)
	if err != nil {
		return nil, err
	}
	if opts.MaterialsDir != "" {
		for _, m := range mats {
			doc.Materials = append(doc.Materials, voxel.MaterialDoc{ID: m.ID, Path: path.Join(opts.MaterialsDir, FileName(m.ID))})
		}
	}
	if err := voxel.Validate(doc); err != nil {
		return nil, fmt.Errorf("voxworld: %w", err)
	}
	rep.Materials = len(mats)
	return &Result{Doc: doc, Materials: mats, Report: rep}, nil
}

// level maps v, from 0 to 1, onto a light level from 0 to 15.
func level(v float64) uint8 {
	return uint8(math.Round(15 * min(1, max(0, v))))
}

func kindMaterialID(k voxwrite.Kind) uint32 {
	for _, m := range KindMaterialIDs {
		if m.Kind == k {
			return m.ID
		}
	}
	return KindMaterialIDs[0].ID
}

func kindName(k voxwrite.Kind) string {
	for _, m := range KindMaterialIDs {
		if m.Kind == k {
			return m.Name
		}
	}
	return KindMaterialIDs[0].Name
}

// encodeRuns run-length encodes blocks as voxel.World.ToDoc does: maximal runs, "id" for a run of one and "id*count" otherwise.
func encodeRuns(blocks []voxel.BlockID) []string {
	var runs []string
	for i := 0; i < len(blocks); {
		j := i + 1
		for j < len(blocks) && blocks[j] == blocks[i] {
			j++
		}
		tok := strconv.Itoa(int(blocks[i]))
		if j-i > 1 {
			tok += "*" + strconv.Itoa(j-i)
		}
		runs = append(runs, tok)
		i = j
	}
	return runs
}

// materials returns one material per MaterialID the palette uses, in ID order, white since each block carries its own colour. A material groups blocks of one kind under ByKind and takes their voxel-weighted mean settings, and an emitter material their mean emission colour in linear light, since one material has one.
func materials(g *voxwrite.Grid, ids []voxel.BlockID, counts []int, doc *voxel.WorldDoc, by MaterialBy) ([]Material, error) {
	type acc struct {
		name         string
		kind         voxwrite.Kind
		emit         [3]float64
		w            float64
		metal, rough float64
		trans, ior   float64
		glow         bool
	}
	accs := map[uint32]*acc{}
	for i, s := range g.Swatches {
		id := ids[i+1]
		if id == voxel.Air {
			continue
		}
		b := doc.Palette[id-1]
		a := accs[b.MaterialID]
		if a == nil {
			a = &acc{name: b.Name, kind: s.Material.Kind}
			if by == ByKind {
				a.name = kindName(s.Material.Kind)
			}
			accs[b.MaterialID] = a
		}
		w := float64(counts[i+1])
		lin := [3]float64{srgbToLinear(s.R), srgbToLinear(s.G), srgbToLinear(s.B)}
		m := s.Material
		a.w += w
		for c := range 3 {
			if m.Kind == voxwrite.Emit {
				a.emit[c] += w * lin[c] * min(1, max(0, m.Emit))
			}
		}
		a.metal += w * m.Metal
		a.rough += w * m.Rough
		a.trans += w * m.Trans
		a.ior += w * cmp.Or(m.IOR, 1.5)
		if m.Kind == voxwrite.Emit && m.Emit > 0 {
			a.glow = true
		}
	}
	keys := make([]uint32, 0, len(accs))
	for k := range accs {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]Material, 0, len(keys))
	for _, k := range keys {
		a := accs[k]
		m := &resource.Material{Header: resource.NewHeader(resource.KindMaterial), Name: a.name}
		switch a.kind {
		case voxwrite.Metal:
			m.Metallic = round3(a.metal / a.w)
			m.Roughness = ptr(round3(a.rough / a.w))
		case voxwrite.Glass:
			m.Transmission = round3(a.trans / a.w)
			m.IOR = max(1, round3(a.ior/a.w))
			m.Roughness = ptr(round3(a.rough / a.w))
		case voxwrite.Emit:
			if a.glow {
				m.Emissive = hexColor(a.emit, a.w)
			}
		}
		if err := m.Validate(); err != nil {
			return nil, fmt.Errorf("voxworld: material %d: %w", k, err)
		}
		out = append(out, Material{ID: k, Resource: m})
	}
	return out, nil
}

func ptr(v float32) *float32 { return &v }

func round3(v float64) float32 { return float32(math.Round(v*1000) / 1000) }

func srgbToLinear(c uint8) float64 {
	v := float64(c) / 255
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func linearToSRGB(v float64) uint8 {
	v = min(1, max(0, v))
	if v <= 0.0031308 {
		v *= 12.92
	} else {
		v = 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	return uint8(math.Round(255 * v))
}

// hexColor returns the linear colour sum/w as sRGB #rrggbb.
func hexColor(sum [3]float64, w float64) string {
	return fmt.Sprintf("#%02x%02x%02x", linearToSRGB(sum[0]/w), linearToSRGB(sum[1]/w), linearToSRGB(sum[2]/w))
}

// Encode returns the world as voxel.Encode writes it and each material file as resource.Encode writes it, keyed by FileName.
func (r *Result) Encode() (world []byte, mats map[string][]byte, err error) {
	if world, err = voxel.Encode(r.Doc); err != nil {
		return nil, nil, fmt.Errorf("voxworld: %w", err)
	}
	mats = make(map[string][]byte, len(r.Materials))
	for _, m := range r.Materials {
		data, err := resource.Encode(m.Resource)
		if err != nil {
			return nil, nil, fmt.Errorf("voxworld: material %d: %w", m.ID, err)
		}
		mats[FileName(m.ID)] = data
	}
	return world, mats, nil
}
