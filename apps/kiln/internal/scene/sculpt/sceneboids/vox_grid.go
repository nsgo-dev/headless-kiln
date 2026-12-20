package sceneboids

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/voxwrite"
)

// VoxGrid is the voxels a .vox file places, as one grid in glTF's axes: X, Y up and Z, one cell per voxel, the grid tight around the filled cells.
type VoxGrid struct {
	// Size is the grid's extent in voxels along X, Y and Z.
	Size [3]int
	// Cells holds each cell's palette index (0 is empty), X fastest, then Z, then Y, so one horizontal layer is contiguous.
	Cells []uint8
	// Palette is the sRGB colour of each palette index.
	Palette [256][4]uint8
	// Materials holds what each palette index is made of, from its MATL chunk: Diffuse for an index without one.
	Materials [256]voxwrite.Material
	// Names holds each palette index's MATL _name, empty when it has none.
	Names  [256]string
	Report VoxReport
}

// At returns the palette index of cell (x, y, z), 0 outside the grid.
func (g *VoxGrid) At(x, y, z int) uint8 {
	if x < 0 || y < 0 || z < 0 || x >= g.Size[0] || y >= g.Size[1] || z >= g.Size[2] {
		return 0
	}
	return g.Cells[(y*g.Size[2]+z)*g.Size[0]+x]
}

// ReadVoxGrid reads a .vox file as ReadVox places it, but keeps the voxels as cells: MagicaVoxel's Z up becomes Y and its Y becomes -Z, and where placed models overlap the one placed later wins.
func ReadVoxGrid(data []byte) (*VoxGrid, error) {
	type cell struct {
		p   [3]int
		idx uint8
	}
	var (
		cells   []cell
		palette [256][4]uint8
		matl    [256]map[string]string
	)
	_, rep, err := readVox(data, VoxOptions{}, func(f *voxFile, m *voxModel, world VoxAffine) {
		palette, matl = f.palette, f.matl
		piv := [3]int{m.size[0] / 2, m.size[1] / 2, m.size[2] / 2}
		for z := range m.size[2] {
			for y := range m.size[1] {
				for x := range m.size[0] {
					idx := m.At(x, y, z)
					if idx == 0 {
						continue
					}
					// The cell's centre, doubled to stay integral: 2(p - pivot) + 1, turned and moved by world.
					c := [3]int{2*(x-piv[0]) + 1, 2*(y-piv[1]) + 1, 2*(z-piv[2]) + 1}
					var w [3]int
					for i := range 3 {
						q := 2 * world.t[i]
						for j := range 3 {
							q += world.R[i][j] * c[j]
						}
						w[i] = (q - 1) / 2
					}
					// MagicaVoxel (x, y, z) is glTF (x, z, -y); the cell at MagicaVoxel y spans glTF Z from -(y+1) to -y.
					cells = append(cells, cell{p: [3]int{w[0], w[2], -w[1] - 1}, idx: idx})
				}
			}
		}
	})
	if err != nil {
		return nil, err
	}
	if len(cells) == 0 {
		return nil, errors.New("scene: the .vox file places no visible voxel")
	}
	lo, hi := cells[0].p, cells[0].p
	for _, c := range cells {
		for i := range 3 {
			lo[i], hi[i] = min(lo[i], c.p[i]), max(hi[i], c.p[i])
		}
	}
	g := &VoxGrid{Palette: palette, Report: rep}
	for i, p := range matl {
		g.Materials[i], g.Names[i] = voxGridMaterial(p), strings.TrimSpace(p["_name"])
	}
	n := 1
	for i := range 3 {
		g.Size[i] = hi[i] - lo[i] + 1
		n *= g.Size[i]
	}
	if n > voxMaxCells {
		return nil, fmt.Errorf("scene: the .vox file's placed voxels span %dx%dx%d cells, more than %d", g.Size[0], g.Size[1], g.Size[2], voxMaxCells)
	}
	g.Cells = make([]uint8, n)
	for _, c := range cells {
		x, y, z := c.p[0]-lo[0], c.p[1]-lo[1], c.p[2]-lo[2]
		g.Cells[(y*g.Size[2]+z)*g.Size[0]+x] = c.idx
	}
	return g, nil
}

// voxGridMaterial reads MATL properties p as voxwrite.Encode writes them: _ior is the index of refraction less one and an emitter gives off its colour times _emit × (1 + _flux). A property that is not a number takes MagicaVoxel's default.
func voxGridMaterial(p map[string]string) voxwrite.Material {
	num := func(key string, def float64) float64 {
		f, err := strconv.ParseFloat(strings.TrimSpace(p[key]), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return def
		}
		return f
	}
	unit := func(v float64) float64 { return min(1, max(0, v)) }
	m := voxwrite.Material{Rough: unit(num("_rough", 0.5))}
	switch p["_type"] {
	case "_metal":
		m.Kind, m.Metal = voxwrite.Metal, unit(num("_metal", num("_weight", 1)))
	case "_glass", "_blend":
		m.Kind, m.Trans, m.IOR = voxwrite.Glass, unit(num("_trans", num("_weight", 1))), 1+max(0, num("_ior", 0.5))
	case "_emit":
		m.Kind, m.Emit = voxwrite.Emit, max(0, num("_emit", num("_weight", 1)))*(1+max(0, num("_flux", 0)))
	default:
		return voxwrite.Material{}
	}
	return m
}

// Grid returns the voxels as a voxwrite.Grid, one swatch per palette index the voxels use in index order, with each swatch's MATL _name in names; Index[i] is swatch i's palette index.
func (g *VoxGrid) Grid() (grid *voxwrite.Grid, names []string, index []uint8) {
	var slot [256]int32
	for _, c := range g.Cells {
		slot[c] = 1
	}
	grid = &voxwrite.Grid{Size: g.Size, Cells: make([]int32, len(g.Cells))}
	for i := 1; i < 256; i++ {
		if slot[i] == 0 {
			continue
		}
		p := g.Palette[i]
		grid.Swatches = append(grid.Swatches, voxwrite.Swatch{R: p[0], G: p[1], B: p[2], Material: g.Materials[i]})
		names = append(names, g.Names[i])
		index = append(index, uint8(i))
		slot[i] = int32(len(grid.Swatches))
	}
	nx, ny, nz := g.Size[0], g.Size[1], g.Size[2]
	for y := range ny {
		for z := range nz {
			for x := range nx {
				if c := g.Cells[(y*nz+z)*nx+x]; c != 0 {
					grid.Cells[(z*ny+y)*nx+x] = slot[c]
				}
			}
		}
	}
	return grid, names, index
}
