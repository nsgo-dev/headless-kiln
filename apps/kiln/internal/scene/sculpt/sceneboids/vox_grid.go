package sceneboids

import (
	"errors"
	"fmt"
)

// VoxGrid is the voxels a .vox file places, as one grid in glTF's axes: X, Y up and Z, one cell per voxel, the grid tight around the filled cells.
type VoxGrid struct {
	// Size is the grid's extent in voxels along X, Y and Z.
	Size [3]int
	// Cells holds each cell's palette index (0 is empty), X fastest, then Z, then Y, so one horizontal layer is contiguous.
	Cells []uint8
	// Palette is the sRGB colour of each palette index.
	Palette [256][4]uint8
	Report  VoxReport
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
	)
	_, rep, err := readVox(data, VoxOptions{}, func(f *voxFile, m *voxModel, world VoxAffine) {
		palette = f.palette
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
