package osmcity

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/dem"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/osm"
)

// maxGroundCells bounds the terrain mesh to this many quads a side.
const maxGroundCells = 256

// Heightmap is an elevation grid placed on the projection: a grid in degrees by its corner, one in metres centred on the origin.
type Heightmap struct {
	Grid *dem.Grid
	// Geographic reports a grid placed by latitude and longitude.
	Geographic bool
	cellX      float64 // metres, for a grid in metres
	cellZ      float64
}

// NewHeightmap checks that g has heights in metres and a cell size, which draping needs.
func NewHeightmap(g *dem.Grid) (*Heightmap, error) {
	if !g.Metric {
		return nil, errors.New("the heightmap holds no heights in metres; use an SRTM .hgt, Esri .asc or GeoTIFF elevation grid")
	}
	if g.CellUnit == dem.UnitDegree {
		if !g.HasCorner {
			return nil, errors.New("the heightmap is in degrees but does not say where on the globe it lies")
		}
		return &Heightmap{Grid: g, Geographic: true}, nil
	}
	x, z, ok := g.CellMetres()
	if !ok {
		return nil, errors.New("the heightmap gives no cell size; use an SRTM .hgt, Esri .asc or GeoTIFF elevation grid")
	}
	return &Heightmap{Grid: g, cellX: x, cellZ: z}, nil
}

// cell returns the grid's sample spacing in metres, about its centre.
func (h *Heightmap) cell() float64 {
	x, z, ok := h.Grid.CellMetres()
	if !ok {
		return 1
	}
	return math.Min(x, z)
}

// elevation samples the grid bilinearly at the scene position x, z, clamping to its edge; inside reports whether the position lies on the grid.
func (h *Heightmap) elevation(p *osm.Projection, x, z float64) (elev float64, inside bool) {
	g := h.Grid
	var col, row float64
	if h.Geographic {
		lat, lon := p.Unproject(x, z)
		col, row = (lon-g.West)/g.CellX, (g.North-lat)/g.CellY
	} else {
		col = x/h.cellX + float64(g.Cols-1)/2
		row = z/h.cellZ + float64(g.Rows-1)/2
	}
	inside = col >= 0 && row >= 0 && col <= float64(g.Cols-1) && row <= float64(g.Rows-1)
	col = math.Min(math.Max(col, 0), float64(g.Cols-1))
	row = math.Min(math.Max(row, 0), float64(g.Rows-1))
	c0, r0 := min(int(col), g.Cols-2), min(int(row), g.Rows-2)
	fc, fr := col-float64(c0), row-float64(r0)
	at := func(c, r int) float64 { return g.Heights[r*g.Cols+c] }
	top := at(c0, r0)*(1-fc) + at(c0+1, r0)*fc
	bot := at(c0, r0+1)*(1-fc) + at(c0+1, r0+1)*fc
	return top*(1-fr) + bot*fr, inside
}

// ground is the surface everything stands on: a regular grid of heights over the scene, flat at zero without a heightmap. Each quad splits along its diagonal from its lowest x and z corner, and height queries interpolate the same triangles the terrain mesh draws, so what is draped on it meets it exactly.
type ground struct {
	x0, z0 float64
	sx, sz float64 // quad size
	nx, nz int     // quads
	h      []float64
	ref    float64 // elevation of y = 0
	flat   bool
	// outside counts grid vertices the heightmap does not cover, clamped to its edge.
	outside int
}

// newGround covers the rectangle min..max, sampling hm when there is one.
func newGround(minX, minZ, maxX, maxZ float64, hm *Heightmap, p *osm.Projection) (*ground, error) {
	g := &ground{x0: minX, z0: minZ, flat: hm == nil}
	w, d := maxX-minX, maxZ-minZ
	if hm == nil {
		g.nx, g.nz, g.sx, g.sz = 1, 1, w, d
		g.h = make([]float64, 4)
		return g, nil
	}
	step := math.Max(1, math.Max(hm.cell(), math.Max(w, d)/maxGroundCells))
	g.sx, g.sz = step, step
	g.nx, g.nz = max(1, int(math.Ceil(w/step))), max(1, int(math.Ceil(d/step)))
	g.ref, _ = hm.elevation(p, 0, 0)
	g.h = make([]float64, (g.nx+1)*(g.nz+1))
	for j := 0; j <= g.nz; j++ {
		for i := 0; i <= g.nx; i++ {
			e, in := hm.elevation(p, g.x0+float64(i)*g.sx, g.z0+float64(j)*g.sz)
			if !in {
				g.outside++
			}
			g.h[j*(g.nx+1)+i] = e - g.ref
		}
	}
	if g.outside == len(g.h) {
		return nil, fmt.Errorf("the heightmap does not cover the map's area")
	}
	return g, nil
}

// index returns the grid line at or next to v along one axis whose lines start at v0, step s apart, numbered 0..n.
func (g *ground) index(v, v0, s float64, n int) int {
	return min(max(int(math.Floor((v-v0)/s)), 0), n)
}

func (g *ground) vx(i, j int) float64 { return g.h[j*(g.nx+1)+i] }

// at returns the ground's height at x, z, held at the grid's edge outside it.
func (g *ground) at(x, z float64) float64 {
	if g.flat {
		return 0
	}
	fx := math.Min(math.Max((x-g.x0)/g.sx, 0), float64(g.nx))
	fz := math.Min(math.Max((z-g.z0)/g.sz, 0), float64(g.nz))
	i, j := min(int(fx), g.nx-1), min(int(fz), g.nz-1)
	u, v := fx-float64(i), fz-float64(j)
	h00, h10, h01, h11 := g.vx(i, j), g.vx(i+1, j), g.vx(i, j+1), g.vx(i+1, j+1)
	if u >= v {
		return h00 + u*(h10-h00) + v*(h11-h10)
	}
	return h00 + v*(h01-h00) + u*(h11-h01)
}

// minAt returns the lowest ground height under the points.
func (g *ground) minAt(pts [][2]float64) float64 {
	lo := math.Inf(1)
	for _, p := range pts {
		lo = math.Min(lo, g.at(p[0], p[1]))
	}
	if math.IsInf(lo, 1) {
		return 0
	}
	return lo
}

// mesh draws the ground as one node of the terrain layer.
func (g *ground) mesh(l *layer) {
	m := matGround
	if !g.flat {
		m = matTerrain
	}
	buf := l.add("ground").buf(m)
	const uvScale = 0.1
	idx := make([]uint32, (g.nx+1)*(g.nz+1))
	for j := 0; j <= g.nz; j++ {
		for i := 0; i <= g.nx; i++ {
			x, z := g.x0+float64(i)*g.sx, g.z0+float64(j)*g.sz
			// Central differences, one-sided at the edge.
			il, ir, jd, ju := max(i-1, 0), min(i+1, g.nx), max(j-1, 0), min(j+1, g.nz)
			dx := (g.vx(ir, j) - g.vx(il, j)) / (float64(ir-il) * g.sx)
			dz := (g.vx(i, ju) - g.vx(i, jd)) / (float64(ju-jd) * g.sz)
			n := normalize([3]float64{-dx, 1, -dz})
			idx[j*(g.nx+1)+i] = buf.vert([3]float64{x, g.vx(i, j), z}, n, [2]float64{x * uvScale, z * uvScale})
		}
	}
	up := [3]float64{0, 1, 0}
	for j := range g.nz {
		for i := range g.nx {
			a, b := idx[j*(g.nx+1)+i], idx[j*(g.nx+1)+i+1]
			c, d := idx[(j+1)*(g.nx+1)+i], idx[(j+1)*(g.nx+1)+i+1]
			buf.tri(a, b, d, up)
			buf.tri(a, d, c, up)
		}
	}
}

func normalize(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l == 0 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}
