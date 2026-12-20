package scatterplacement

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/world3d"
)

// DefaultHeightmapRes is the number of heightmap samples along the longer side of the surface's XZ bounds.
const DefaultHeightmapRes = 257

// grid is the top-down sample lattice the surface is baked onto: sample (c, r) lies at (minX + c*cell, minZ + r*cell), as an NSGo Game heightmap sample does.
type grid struct {
	cols, rows int
	cell       float64
	minX, minZ float64
}

// hit is the topmost triangle over one sample: its index, barycentric weights and height.
type hit struct {
	tri        int
	b0, b1, b2 float64
	y          float64
	ok         bool
}

func newGrid(meshVerts [][3]float64, res int) (grid, error) {
	if res < 2 {
		return grid{}, fmt.Errorf("heightmap resolution must be at least 2, got %d", res)
	}
	minX, minZ := math.Inf(1), math.Inf(1)
	maxX, maxZ := math.Inf(-1), math.Inf(-1)
	for _, v := range meshVerts {
		minX, maxX = math.Min(minX, v[0]), math.Max(maxX, v[0])
		minZ, maxZ = math.Min(minZ, v[2]), math.Max(maxZ, v[2])
	}
	if math.IsInf(minX, 0) {
		return grid{}, errors.New("the surface has no vertices")
	}
	span := math.Max(maxX-minX, maxZ-minZ)
	if !(span > 0) {
		return grid{}, errors.New("the surface has no extent in XZ")
	}
	cell := span / float64(res-1)
	axis := func(s float64) int { return max(2, int(math.Ceil(s/cell-1e-9))+1) }
	return grid{cols: axis(maxX - minX), rows: axis(maxZ - minZ), cell: cell, minX: minX, minZ: minZ}, nil
}

// raster returns, for every sample, the topmost triangle of verts and tris above or below it; samples no triangle covers stay !ok. Faces seen edge-on from above cover no sample.
func (g grid) raster(verts [][3]float64, tris [][3]int32) []hit {
	out := make([]hit, g.cols*g.rows)
	const eps = 1e-9
	for ti, t := range tris {
		if int(t[0]) >= len(verts) || int(t[1]) >= len(verts) || int(t[2]) >= len(verts) || t[0] < 0 || t[1] < 0 || t[2] < 0 {
			continue
		}
		a, b, c := verts[t[0]], verts[t[1]], verts[t[2]]
		den := (b[2]-c[2])*(a[0]-c[0]) + (c[0]-b[0])*(a[2]-c[2])
		if math.Abs(den) < 1e-12 {
			continue
		}
		c0 := max(0, int(math.Ceil((math.Min(a[0], math.Min(b[0], c[0]))-g.minX)/g.cell-eps)))
		c1 := min(g.cols-1, int(math.Floor((math.Max(a[0], math.Max(b[0], c[0]))-g.minX)/g.cell+eps)))
		r0 := max(0, int(math.Ceil((math.Min(a[2], math.Min(b[2], c[2]))-g.minZ)/g.cell-eps)))
		r1 := min(g.rows-1, int(math.Floor((math.Max(a[2], math.Max(b[2], c[2]))-g.minZ)/g.cell+eps)))
		for r := r0; r <= r1; r++ {
			z := g.minZ + float64(r)*g.cell
			for col := c0; col <= c1; col++ {
				x := g.minX + float64(col)*g.cell
				w0 := ((b[2]-c[2])*(x-c[0]) + (c[0]-b[0])*(z-c[2])) / den
				w1 := ((c[2]-a[2])*(x-c[0]) + (a[0]-c[0])*(z-c[2])) / den
				w2 := 1 - w0 - w1
				if w0 < -eps || w1 < -eps || w2 < -eps {
					continue
				}
				y := w0*a[1] + w1*b[1] + w2*c[1]
				h := &out[r*g.cols+col]
				if !h.ok || y > h.y {
					*h = hit{tri: ti, b0: w0, b1: w1, b2: w2, y: y, ok: true}
				}
			}
		}
	}
	return out
}

// terrain is the surface baked to an NSGo Game heightmap: the samples' world heights, which samples the surface covers, and the encoded terrain files.
type terrain struct {
	grid
	heights  []float64
	covered  []bool
	partial  bool
	minY     float64
	scaleY   float64
	doc      *world3d.TerrainDoc
	heightPN []byte
	hm       *world3d.Heightmap
}

// bakeTerrain rasterizes the surface onto g, fills samples the surface does not cover with its lowest height, and encodes a 16-bit heightmap and its terrain document named name.
func bakeTerrain(g grid, verts [][3]float64, tris [][3]int32, name string) (*terrain, error) {
	hits := g.raster(verts, tris)
	t := &terrain{grid: g, heights: make([]float64, len(hits)), covered: make([]bool, len(hits))}
	minY, maxY := math.Inf(1), math.Inf(-1)
	for i, h := range hits {
		if h.ok {
			t.covered[i] = true
			minY, maxY = math.Min(minY, h.y), math.Max(maxY, h.y)
		} else {
			t.partial = true
		}
	}
	if math.IsInf(minY, 0) {
		return nil, errors.New("no surface triangle faces up or down to bake a heightmap from")
	}
	t.minY, t.scaleY = minY, maxY-minY
	img := image.NewGray16(image.Rect(0, 0, g.cols, g.rows))
	for i, h := range hits {
		y := minY
		if h.ok {
			y = h.y
		}
		t.heights[i] = y
		v := 0.0
		if t.scaleY > 0 {
			v = (y - minY) / t.scaleY
		}
		q := uint16(math.Round(math.Min(math.Max(v, 0), 1) * 65535))
		img.Pix[2*i], img.Pix[2*i+1] = uint8(q>>8), uint8(q)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	t.heightPN = buf.Bytes()
	t.doc = &world3d.TerrainDoc{
		Version:     world3d.TerrainFormatVersion,
		Name:        name,
		Heightmap:   name + ".height.png",
		CellSize:    float32(g.cell),
		HeightScale: float32(t.scaleY),
		Origin:      &[3]float32{float32(g.minX), float32(minY), float32(g.minZ)},
		Layers:      []world3d.TerrainLayerDoc{{Name: "ground"}},
	}
	hm, err := t.doc.BuildHeightmap(world3d.TerrainImages{Heightmap: img})
	if err != nil {
		return nil, err
	}
	t.hm = hm
	return t, nil
}

// densityImage samples factor at every sample the surface covers into an 8-bit grayscale density map the size of the heightmap, so NSGo Game reads sample (c, r) at the heightmap's sample (c, r).
func (t *terrain) densityImage(factor func(i int) float64) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, t.cols, t.rows))
	for i := range t.covered {
		v := 0.0
		if t.covered[i] {
			v = 1
			if factor != nil {
				v = factor(i)
			}
		}
		img.Pix[i] = uint8(math.Round(math.Min(math.Max(v, 0), 1) * 255))
	}
	return img
}

// footprintArea is the XZ area the heightmap spans.
func (t *terrain) footprintArea() float64 {
	return float64(t.cols-1) * t.cell * float64(t.rows-1) * t.cell
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
