package sceneplanetgen

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// Layer is one biome layer in the manifest, with the share of the planet's surface it covers.
type Layer struct {
	Name        string  `json:"name"`
	CoveragePct float64 `json:"coveragePct"`
}

// TileInfo describes one tile in planet.json.
type TileInfo struct {
	ID             string                               `json:"id"`
	Face           string                               `json:"face"`
	X              int                                  `json:"x"`
	Y              int                                  `json:"y"`
	Bounds         *scenecore4.Box                      `json:"bounds"`
	BoundingSphere sceneterraingen.TerrainTileSphere    `json:"boundingSphere"`
	MinRadius      float64                              `json:"minRadius"`
	MaxRadius      float64                              `json:"maxRadius"`
	Neighbors      sceneterraingen.TerrainTileNeighbors `json:"neighbors"`
	LODs           []sceneterraingen.TerrainTileLODInfo `json:"lods"`
	Splatmaps      []string                             `json:"splatmaps"`
}

// Manifest is planet.json: what the planet was built from and every tile with its LOD chain, bounds and LOD switch thresholds.
type Manifest struct {
	Version        int             `json:"version"`
	Mapping        string          `json:"mapping"`
	Seed           int64           `json:"seed"`
	Radius         float64         `json:"radius"`
	MaxElevation   float64         `json:"maxElevation"`
	SeaRadius      float64         `json:"seaRadius,omitempty"`
	OceanRatio     float64         `json:"oceanRatio"`
	OceanCoverage  float64         `json:"oceanCoverage"`
	Noise          Noise           `json:"noise"`
	Octaves        int             `json:"octaves"`
	Frequency      float64         `json:"frequency"`
	Roughness      float64         `json:"roughness"`
	Level          int             `json:"level"`
	TilesPerEdge   int             `json:"tilesPerEdge"`
	TileCount      int             `json:"tileCount"`
	TileRes        int             `json:"tileRes"`
	LODCount       int             `json:"lodCount"`
	SkirtDepth     float64         `json:"skirtDepth"`
	Layers         []Layer         `json:"layers"`
	Atmosphere     *Atmosphere     `json:"atmosphere,omitempty"`
	Bounds         *scenecore4.Box `json:"bounds"`
	TotalVertices  int             `json:"totalVertices"`
	TotalTriangles int             `json:"totalTriangles"`
	Scene          string          `json:"scene"`
	Preview        string          `json:"preview"`
	PreviewMap     string          `json:"previewMap"`
	Ocean          string          `json:"ocean,omitempty"`
	Tiles          []TileInfo      `json:"tiles"`
}

// Tile is a built tile: its manifest entry, one mesh per LOD (top surface first, then the skirts) and its LOD0 splatmaps.
type Tile struct {
	Info      TileInfo
	LODs      []render3d.Mesh
	Splatmaps []*image.NRGBA
	// TopTriangles is each LOD's count of top-surface triangles, which come before the skirts' in its indices.
	TopTriangles []int
}

// Result is a built planet.
type Result struct {
	Manifest   Manifest
	Tiles      []Tile
	Ocean      *render3d.Mesh
	Preview    render3d.Mesh
	PreviewMap *image.NRGBA
	Field      *Field
	Rules      []mediasprite.SplatLayerRule
}

// vertex is one LOD0 face grid vertex, shared by every LOD and every tile that uses it.
type vertex struct {
	pos    [3]float64
	normal math3d.Vec3
	h01    float64
}

type builder struct {
	opts    Options
	field   *Field
	rules   []mediasprite.SplatLayerRule
	cells   int // LOD0 cells along a face edge
	grid    [6][]vertex
	weights [6][]float32 // len(rules) weights per grid vertex
}

func (b *builder) at(f Face, i, j int) *vertex { return &b.grid[f][j*(b.cells+1)+i] }

func (b *builder) weightsAt(f Face, i, j int) []float32 {
	n := len(b.rules)
	k := (j*(b.cells+1) + i) * n
	return b.weights[f][k : k+n]
}

// Build generates the planet o describes.
func Build(o Options) (*Result, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	rules, _ := o.rules()
	b := &builder{opts: o, field: newField(o), rules: rules, cells: o.faceCells()}
	b.sampleFaces()

	n := o.tilesPerEdge()
	skirt := o.Skirt
	type tileErr struct{ max, edge []float64 }
	errs := make([]tileErr, 0, 6*n*n)
	maxEdge := 0.0
	for f := range Face(6) {
		for ty := range n {
			for tx := range n {
				te := tileErr{max: make([]float64, o.LODs), edge: make([]float64, o.LODs)}
				for l := 1; l < o.LODs; l++ {
					te.max[l], te.edge[l] = b.lodError(f, tx, ty, l)
					maxEdge = math.Max(maxEdge, te.edge[l])
				}
				errs = append(errs, te)
			}
		}
	}
	if skirt == 0 {
		// Both tiles along an edge hang a skirt, so one as deep as the widest gap any LOD pairing opens covers it from either side.
		skirt = 1.5 * maxEdge
	}

	res := &Result{Field: b.field, Rules: rules}
	m := &res.Manifest
	*m = Manifest{
		Version:      1,
		Mapping:      "spherified-cube",
		Seed:         o.Seed,
		Radius:       o.Radius,
		MaxElevation: o.MaxElevation,
		OceanRatio:   o.Ocean,
		Noise:        o.Noise,
		Octaves:      o.Octaves,
		Frequency:    o.Frequency,
		Roughness:    o.Roughness,
		Level:        o.Level,
		TilesPerEdge: n,
		TileCount:    6 * n * n,
		TileRes:      o.TileRes,
		LODCount:     o.LODs,
		SkirtDepth:   scenescatter.Round6(skirt),
		Scene:        "planet.scene.yaml",
		Preview:      "preview.glb",
		PreviewMap:   "preview.png",
	}
	planetBox := math3d.AABBEmpty()
	k := 0
	for f := range Face(6) {
		for ty := range n {
			for tx := range n {
				t := b.tile(f, tx, ty, skirt, errs[k].max)
				k++
				planetBox = planetBox.Union(boxOf(t.Info.Bounds))
				m.TotalVertices += t.Info.LODs[0].Vertices
				m.TotalTriangles += t.Info.LODs[0].Triangles
				res.Tiles = append(res.Tiles, t)
				m.Tiles = append(m.Tiles, t.Info)
			}
		}
	}
	m.Bounds = scenescatter.InternalBox(planetBox)
	if o.Ocean > 0 {
		seaR := o.Radius + o.SeaLevel*o.MaxElevation
		m.SeaRadius = scenescatter.Round6(seaR)
		m.Ocean = "ocean.glb"
		oc := oceanMesh(seaR)
		res.Ocean = &oc
	}
	if o.Atmosphere != nil {
		a := *o.Atmosphere
		sea := o.Radius + b.field.seaH*o.MaxElevation
		a.Radius = scenescatter.Round6(sea * 6420 / 6360)
		a.Height = scenescatter.Round6(a.Radius - sea)
		m.Atmosphere = &a
	}
	res.Preview = b.previewMesh()
	res.PreviewMap, m.OceanCoverage, m.Layers = b.previewMap()
	return res, nil
}

// sampleFaces evaluates the field and biome weights at every LOD0 grid vertex, one face per goroutine; vertices on shared edges are computed once per face from the same direction, so they agree exactly.
func (b *builder) sampleFaces() {
	side := b.cells + 1
	var wg sync.WaitGroup
	for f := range Face(6) {
		wg.Go(func() {
			grid := make([]vertex, side*side)
			ws := make([]float32, 0, side*side*len(b.rules))
			for j := range side {
				for i := range side {
					s := b.field.sample(faceDir(f, i, j, b.cells))
					grid[j*side+i] = vertex{
						pos:    s.pos,
						normal: math3d.Vec3{X: float32(s.normal[0]), Y: float32(s.normal[1]), Z: float32(s.normal[2])},
						h01:    s.h01,
					}
					for _, w := range biomeWeights(b.rules, s) {
						ws = append(ws, float32(w))
					}
				}
			}
			b.grid[f] = grid
			b.weights[f] = ws
		})
	}
	wg.Wait()
}

// lodError measures LOD l of tile (tx, ty) of face f against LOD0: the largest distance from a LOD0 vertex to the LOD l surface at the same grid point, over the whole tile and over its edges alone. An edge's error is the widest crack it opens next to a neighbour at LOD0.
func (b *builder) lodError(f Face, tx, ty, l int) (float64, float64) {
	r := b.opts.TileRes
	step := 1 << l
	cells := r >> l
	p := func(a, c int) [3]float64 { return b.at(f, tx*r+a, ty*r+c).pos }
	maxErr, edgeErr := 0.0, 0.0
	for c := 0; c <= r; c++ {
		cc := min(c/step, cells-1)
		fc := float64(c-cc*step) / float64(step)
		for a := 0; a <= r; a++ {
			ca := min(a/step, cells-1)
			fa := float64(a-ca*step) / float64(step)
			p00 := p(ca*step, cc*step)
			p10 := p((ca+1)*step, cc*step)
			p01 := p(ca*step, (cc+1)*step)
			p11 := p((ca+1)*step, (cc+1)*step)
			var q [3]float64
			for k := range 3 {
				if fa >= fc {
					q[k] = p00[k] + fa*(p10[k]-p00[k]) + fc*(p11[k]-p10[k])
				} else {
					q[k] = p00[k] + fc*(p01[k]-p00[k]) + fa*(p11[k]-p01[k])
				}
			}
			e := length(sub(p(a, c), q))
			maxErr = math.Max(maxErr, e)
			if a == 0 || a == r || c == 0 || c == r {
				edgeErr = math.Max(edgeErr, e)
			}
		}
	}
	return maxErr, edgeErr
}

func tileID(f Face, tx, ty int) string { return fmt.Sprintf("%s_%d_%d", f, tx, ty) }

// tile builds every LOD of tile (tx, ty) of face f with skirts skirt metres deep, its splatmaps and its manifest entry.
func (b *builder) tile(f Face, tx, ty int, skirt float64, lodErr []float64) Tile {
	o := b.opts
	id := tileID(f, tx, ty)
	t := Tile{}
	var box math3d.AABB
	for l := range o.LODs {
		mesh, top := b.tileMesh(f, tx, ty, l, skirt)
		if l == 0 {
			box = math3d.AABBEmpty()
			for _, p := range mesh.Positions {
				box = box.ExpandPoint(p)
			}
		}
		t.LODs = append(t.LODs, mesh)
		t.TopTriangles = append(t.TopTriangles, top)
		t.Info.LODs = append(t.Info.LODs, sceneterraingen.TerrainTileLODInfo{
			Level:      l,
			File:       fmt.Sprintf("tiles/%s_LOD%d.glb", id, l),
			Resolution: o.TileRes >> l,
			Vertices:   len(mesh.Positions),
			Triangles:  len(mesh.Indices) / 3,
			MaxError:   scenescatter.Round6(lodErr[l]),
		})
	}
	minR, maxR := math.Inf(1), math.Inf(-1)
	for c := 0; c <= o.TileRes; c++ {
		for a := 0; a <= o.TileRes; a++ {
			r := length(b.at(f, tx*o.TileRes+a, ty*o.TileRes+c).pos)
			minR, maxR = math.Min(minR, r), math.Max(maxR, r)
		}
	}
	center := [3]float64{
		0.5 * float64(box.Min.X+box.Max.X),
		0.5 * float64(box.Min.Y+box.Max.Y),
		0.5 * float64(box.Min.Z+box.Max.Z),
	}
	half := length([3]float64{
		0.5 * float64(box.Max.X-box.Min.X),
		0.5 * float64(box.Max.Y-box.Min.Y),
		0.5 * float64(box.Max.Z-box.Min.Z),
	})
	sceneterraingen.AssignTerrainTileScreenSizes(t.Info.LODs, half)
	n := o.tilesPerEdge()
	nb := func(dx, dy int) string {
		nf, nx, ny := neighborTile(f, tx, ty, dx, dy, n)
		return tileID(nf, nx, ny)
	}
	t.Info.ID = id
	t.Info.Face = f.String()
	t.Info.X, t.Info.Y = tx, ty
	t.Info.Bounds = scenescatter.InternalBox(box)
	t.Info.BoundingSphere = sceneterraingen.TerrainTileSphere{
		Center: [3]float64{scenescatter.Round6(center[0]), scenescatter.Round6(center[1]), scenescatter.Round6(center[2])},
		Radius: scenescatter.Round6(half),
	}
	t.Info.MinRadius = scenescatter.Round6(minR)
	t.Info.MaxRadius = scenescatter.Round6(maxR)
	t.Info.Neighbors = sceneterraingen.TerrainTileNeighbors{North: nb(0, 1), South: nb(0, -1), East: nb(1, 0), West: nb(-1, 0)}
	t.Splatmaps = b.splatmaps(f, tx, ty)
	for i := range t.Splatmaps {
		t.Info.Splatmaps = append(t.Info.Splatmaps, fmt.Sprintf("tiles/%s_splat%d.png", id, i))
	}
	return t
}

// splatmaps quantizes a tile's LOD0 weights into RGBA splatmaps of four layers each, rows running north from the tile's south edge, as kiln splat writes them.
func (b *builder) splatmaps(f Face, tx, ty int) []*image.NRGBA {
	r := b.opts.TileRes
	nl := len(b.rules)
	maps := make([]*image.NRGBA, (nl+3)/4)
	for i := range maps {
		maps[i] = image.NewNRGBA(image.Rect(0, 0, r+1, r+1))
	}
	w := make([]float64, nl)
	for c := 0; c <= r; c++ {
		for a := 0; a <= r; a++ {
			for i, v := range b.weightsAt(f, tx*r+a, ty*r+c) {
				w[i] = float64(v)
			}
			q := mediasprite.QuantizeSplatWeights(w)
			for m, img := range maps {
				var px [4]uint8
				for ch := range 4 {
					if k := 4*m + ch; k < nl {
						px[ch] = q[k]
					}
				}
				img.SetNRGBA(a, r-c, color.NRGBA{R: px[0], G: px[1], B: px[2], A: px[3]})
			}
		}
	}
	return maps
}

func boxOf(b *scenecore4.Box) math3d.AABB {
	return math3d.AABB{
		Min: math3d.Vec3{X: float32(b.Min[0]), Y: float32(b.Min[1]), Z: float32(b.Min[2])},
		Max: math3d.Vec3{X: float32(b.Max[0]), Y: float32(b.Max[1]), Z: float32(b.Max[2])},
	}
}
