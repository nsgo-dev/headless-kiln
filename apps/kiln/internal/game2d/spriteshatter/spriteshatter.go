// Package spriteshatter breaks a sprite into Voronoi shards for 2D destruction, as Unity's Sprite Shatter assets and Houdini's 2D fracture do: seeds spread over the opaque pixels, gathered around an impact point or laid out in rings and spokes like cracked glass, cut the sprite into cells by half-plane clipping; each opaque pixel goes to the cell of the nearest seed, cells below a minimum area merge into a neighbour, and every shard gets its trimmed image, its pivot, convex collider pieces cut from kiln spritephysics' outline of the sprite, an area-based mass and the direction it flies from the impact. Behind kiln spriteshatter.
package spriteshatter

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"maps"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritephysics"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// Limits and defaults of Options.
const (
	MaxPieces         = 512
	DefaultPieces     = 12
	DefaultImpactBias = 0.7
	DefaultMinArea    = 16.0
	DefaultMass       = 1.0
)

// Seeding names how the seeds were placed.
const (
	SeedingUniform = "uniform"
	SeedingImpact  = "impact"
	SeedingRadial  = "radial"
)

// Vec is a point in pixels of the sprite from its top left, y down.
type Vec = spritephysics.Vec

// Options configures Shatter.
type Options struct {
	// Pieces is the most shards, from 1 to MaxPieces: one seed each, fewer once empty cells drop and small ones merge.
	Pieces int
	// Seed makes the seeds' placement reproducible.
	Seed int64
	// Impact, when not nil, is the point seeds gather around (with ImpactBias, the share of seeds drawn towards it, 0 to 1) and shards fly away from; without it they fly from the centre of the image.
	Impact     *Vec
	ImpactBias float64
	// Radial lays the seeds in rings and spokes around Impact (or the centre), so the cuts run out from it and around it as in cracked glass.
	Radial bool
	// MinArea merges shards of fewer opaque pixels into a neighbour.
	MinArea float64
	// Threshold and Tolerance shape the colliders as kiln spritephysics' -threshold and -tolerance do: the alpha fraction a pixel must exceed to be solid, and how far in pixels the outline may stray from the traced one.
	Threshold float64
	Tolerance float64
	// Mass is the whole sprite's mass, shared between the shards by area.
	Mass float64
}

// DefaultOptions returns the options kiln spriteshatter starts from.
func DefaultOptions() Options {
	return Options{Pieces: DefaultPieces, ImpactBias: DefaultImpactBias, MinArea: DefaultMinArea, Threshold: spritephysics.DefaultThreshold, Tolerance: spritephysics.DefaultTolerance, Mass: DefaultMass}
}

// Validate reports the first option out of range.
func (o Options) Validate() error {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	switch {
	case o.Pieces < 1 || o.Pieces > MaxPieces:
		return fmt.Errorf("pieces must be from 1 to %d, got %d", MaxPieces, o.Pieces)
	case o.Impact != nil && !(finite(o.Impact[0]) && finite(o.Impact[1])):
		return fmt.Errorf("impact must be a finite point, got %v", *o.Impact)
	case !(o.ImpactBias >= 0 && o.ImpactBias <= 1):
		return fmt.Errorf("impact-bias must be from 0 to 1, got %v", o.ImpactBias)
	case !(o.MinArea >= 0) || math.IsInf(o.MinArea, 0):
		return fmt.Errorf("min-area must be 0 or more square pixels, got %v", o.MinArea)
	case !(o.Threshold >= 0 && o.Threshold < 1):
		return fmt.Errorf("threshold must be from 0 up to 1, got %v", o.Threshold)
	case !(o.Tolerance >= 0) || math.IsInf(o.Tolerance, 0):
		return fmt.Errorf("tolerance must be 0 or more pixels, got %v", o.Tolerance)
	case !(o.Mass > 0) || math.IsInf(o.Mass, 0):
		return fmt.Errorf("mass must be above 0, got %v", o.Mass)
	}
	return nil
}

// Shard is one piece of the sprite.
type Shard struct {
	Name string `json:"name"`
	// X, Y, W and H are the shard's trimmed rectangle on the sprite, so X, Y is the offset its image is drawn at to rebuild the sprite.
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
	// Pivot is the shard's centre of mass (the mean of its opaque pixel centres) in pixels of the sprite; PivotNorm is the same point as a fraction of the trimmed rectangle from its top left, y down.
	Pivot     [2]float64 `json:"pivot"`
	PivotNorm [2]float64 `json:"pivotNorm"`
	// Area counts the shard's opaque pixels and Mass is Options.Mass shared by area.
	Area int     `json:"area"`
	Mass float64 `json:"mass"`
	// Impulse is the unit direction from the impact point (or the image's centre) to the pivot, y down, and Distance how far the pivot lies from that point.
	Impulse  [2]float64 `json:"impulse"`
	Distance float64    `json:"distance"`
	// Pieces are the collider's convex pieces in pixels from the pivot, y down, clockwise on screen, at most spritephysics.MaxPieceVerts vertices each. They lie inside the shard's Voronoi cells and the sprite's outline, so no two shards' colliders overlap. A shard whose pixels are all at or below Options.Threshold has none.
	Pieces [][][2]float64 `json:"pieces"`
	// Cells are the indexes of the seeds whose cells make up the shard.
	Cells []int `json:"cells"`
	// Image is the trimmed W x H image of the shard's pixels.
	Image *image.NRGBA `json:"-"`
}

// Result is a shattered sprite.
type Result struct {
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Seeding string `json:"seeding"`
	// Origin is the point shards fly from: the impact point, or the image's centre without one.
	Origin [2]float64 `json:"origin"`
	// Seeds are every seed placed, in pixels of the sprite; EmptyCells counts the cells without an opaque pixel, dropped, and Merged the shards MinArea folded into a neighbour.
	Seeds      [][2]float64 `json:"seeds"`
	EmptyCells int          `json:"emptyCells"`
	Merged     int          `json:"merged"`
	Shards     []Shard      `json:"shards"`
	// Owner is, for each pixel row by row, the index in Shards of the shard holding it, or -1 for a transparent pixel.
	Owner []int `json:"-"`
}

func round4(v float64) float64 {
	v = math.Round(v*1e4) / 1e4
	if v == 0 {
		return 0
	}
	return v
}

// Shatter breaks img into shards. The result depends only on img and opts.
func Shatter(img image.Image, opts Options) (*Result, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	src := mediasprite.ToNRGBA(img)
	w, h := src.Rect.Dx(), src.Rect.Dy()
	opaque := make([]bool, w*h)
	solid := false
	for i := range opaque {
		opaque[i] = src.Pix[i*4+3] > 0
		solid = solid || opaque[i]
	}
	if !solid {
		return nil, errors.New("the image has no opaque pixel to shatter")
	}
	origin := Vec{float64(w) / 2, float64(h) / 2}
	seeding := SeedingUniform
	if opts.Impact != nil {
		origin = *opts.Impact
		seeding = SeedingImpact
	}
	var seeds []Vec
	if opts.Radial {
		seeding = SeedingRadial
		seeds = radialSeeds(opaque, w, h, origin, opts.Pieces, opts.Seed)
	} else {
		seeds = scatterSeeds(opaque, w, h, opts.Pieces, opts.Seed, opts.Impact, opts.ImpactBias)
	}

	cells := voronoiCells(seeds, float64(w), float64(h))
	cellOf := assignPixels(seeds, cells, opaque, w, h)

	// Every non-empty cell starts as a shard; shards[s] lists its cells.
	res := &Result{Width: w, Height: h, Seeding: seeding, Origin: [2]float64{round4(origin[0]), round4(origin[1])}}
	for _, s := range seeds {
		res.Seeds = append(res.Seeds, [2]float64{round4(s[0]), round4(s[1])})
	}
	grp := mergeSmall(cellOf, len(seeds), w, h, opts.MinArea)
	res.EmptyCells, res.Merged = len(grp.empty), grp.merged

	silhouette, err := silhouettePieces(src, opts)
	if err != nil {
		return nil, err
	}
	shardOfCell := make([]int, len(seeds))
	for i := range shardOfCell {
		shardOfCell[i] = -1
	}
	for s, g := range grp.shards {
		for _, c := range g {
			shardOfCell[c] = s
		}
	}
	res.Owner = make([]int, w*h)
	for i, c := range cellOf {
		res.Owner[i] = -1
		if c >= 0 {
			res.Owner[i] = shardOfCell[c]
		}
	}
	width := len(fmt.Sprint(len(grp.shards) - 1))
	total := 0
	for _, c := range cellOf {
		if c >= 0 {
			total++
		}
	}
	for s, g := range grp.shards {
		res.Shards = append(res.Shards, buildShard(src, res.Owner, s, g, cells, silhouette, origin, float64(total), fmt.Sprintf("shard_%0*d", width, s), opts))
	}
	return res, nil
}

// silhouettePieces traces the sprite's outline with spritephysics and returns its convex pieces, in pixels of the sprite.
func silhouettePieces(src *image.NRGBA, opts Options) ([][]Vec, error) {
	po := spritephysics.DefaultOptions()
	po.Threshold, po.Tolerance = opts.Threshold, opts.Tolerance
	sheet, err := spritephysics.Trace(src, "", spritephysics.WholeImage("sprite", src.Rect.Dx(), src.Rect.Dy(), nil), po)
	if err != nil {
		return nil, err
	}
	var out [][]Vec
	for _, p := range sheet.Frames[0].Polygons {
		for _, piece := range p.Pieces {
			loop := make([]Vec, len(piece))
			for i, q := range piece {
				loop[i] = Vec(q)
			}
			out = append(out, loop)
		}
	}
	return out, nil
}

func buildShard(src *image.NRGBA, owner []int, s int, cellIDs []int, cells [][]Vec, silhouette [][]Vec, origin Vec, total float64, name string, opts Options) Shard {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	x0, y0, x1, y1 := w, h, -1, -1
	var sx, sy float64
	area := 0
	for y := range h {
		for x := range w {
			if owner[y*w+x] != s {
				continue
			}
			x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
			sx += float64(x) + 0.5
			sy += float64(y) + 0.5
			area++
		}
	}
	sh := Shard{Name: name, X: x0, Y: y0, W: x1 - x0 + 1, H: y1 - y0 + 1, Area: area, Cells: slices.Clone(cellIDs)}
	pivot := Vec{sx / float64(area), sy / float64(area)}
	sh.Pivot = [2]float64{round4(pivot[0]), round4(pivot[1])}
	sh.PivotNorm = [2]float64{round4((pivot[0] - float64(x0)) / float64(sh.W)), round4((pivot[1] - float64(y0)) / float64(sh.H))}
	sh.Mass = round4(opts.Mass * float64(area) / total)
	d := Vec{pivot[0] - origin[0], pivot[1] - origin[1]}
	dist := math.Hypot(d[0], d[1])
	sh.Distance = round4(dist)
	if dist > 1e-9 {
		sh.Impulse = [2]float64{round4(d[0] / dist), round4(d[1] / dist)}
	} else {
		sh.Impulse = [2]float64{0, -1}
	}
	sh.Image = image.NewNRGBA(image.Rect(0, 0, sh.W, sh.H))
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if owner[y*w+x] == s {
				copy(sh.Image.Pix[sh.Image.PixOffset(x-x0, y-y0):][:4], src.Pix[src.PixOffset(x, y):][:4])
			}
		}
	}
	// A cell can graze the outline where none of its pixel centres lie; the shard's rectangle trims those slivers off.
	rect := []Vec{{float64(x0), float64(y0)}, {float64(x1 + 1), float64(y0)}, {float64(x1 + 1), float64(y1 + 1)}, {float64(x0), float64(y1 + 1)}}
	var pieces [][]Vec
	for _, c := range cellIDs {
		for _, sp := range silhouette {
			if p := clipConvex(clipConvex(sp, cells[c]), rect); len(p) >= 3 && polyArea(p) >= minPieceArea {
				pieces = append(pieces, p)
			}
		}
	}
	pieces = mergePieces(pieces)
	sh.Pieces = [][][2]float64{}
	for _, p := range pieces {
		out := make([][2]float64, len(p))
		for i, q := range p {
			out[i] = [2]float64{round4(q[0] - pivot[0]), round4(q[1] - pivot[1])}
		}
		sh.Pieces = append(sh.Pieces, out)
	}
	return sh
}

// groups is how mergeSmall gathered the cells: each shard's cells, the empty cells, and how many merges it made.
type groups struct {
	shards [][]int
	empty  []int
	merged int
}

// mergeSmall turns the non-empty cells into shards and folds, smallest first, every shard of fewer than minArea pixels into the neighbour it shares the longest border with (or the nearest shard when it touches none), until all reach minArea or one is left. Shards come in the order of their lowest cell.
func mergeSmall(cellOf []int, n, w, h int, minArea float64) groups {
	area := make([]int, n)
	sum := make([]Vec, n)
	for i, c := range cellOf {
		if c >= 0 {
			area[c]++
			sum[c][0] += float64(i%w) + 0.5
			sum[c][1] += float64(i/w) + 0.5
		}
	}
	adj := make([]map[int]int, n)
	for i := range adj {
		adj[i] = map[int]int{}
	}
	link := func(a, b int) {
		if a >= 0 && b >= 0 && a != b {
			adj[a][b]++
			adj[b][a]++
		}
	}
	for y := range h {
		for x := range w {
			c := cellOf[y*w+x]
			if x+1 < w {
				link(c, cellOf[y*w+x+1])
			}
			if y+1 < h {
				link(c, cellOf[(y+1)*w+x])
			}
		}
	}
	var g groups
	alive := make([]bool, n)
	members := make([][]int, n)
	for c := range n {
		if area[c] == 0 {
			g.empty = append(g.empty, c)
			continue
		}
		alive[c] = true
		members[c] = []int{c}
	}
	count := n - len(g.empty)
	for count > 1 {
		small := -1
		for c := range n {
			if alive[c] && float64(area[c]) < minArea && (small < 0 || area[c] < area[small]) {
				small = c
			}
		}
		if small < 0 {
			break
		}
		into := -1
		for _, k := range slices.Sorted(maps.Keys(adj[small])) {
			if !alive[k] {
				continue
			}
			if into < 0 || adj[small][k] > adj[small][into] || (adj[small][k] == adj[small][into] && area[k] < area[into]) {
				into = k
			}
		}
		if into < 0 {
			cs := Vec{sum[small][0] / float64(area[small]), sum[small][1] / float64(area[small])}
			best := math.Inf(1)
			for k := range n {
				if !alive[k] || k == small {
					continue
				}
				d := math.Hypot(sum[k][0]/float64(area[k])-cs[0], sum[k][1]/float64(area[k])-cs[1])
				if d < best {
					best, into = d, k
				}
			}
		}
		// Keep the lower index as the shard's key so shards stay in the order of their lowest cell.
		keep, drop := min(small, into), max(small, into)
		area[keep] += area[drop]
		sum[keep] = Vec{sum[keep][0] + sum[drop][0], sum[keep][1] + sum[drop][1]}
		members[keep] = append(members[keep], members[drop]...)
		for k, v := range adj[drop] {
			delete(adj[k], drop)
			if k != keep {
				adj[keep][k] += v
				adj[k][keep] += v
			}
		}
		adj[drop] = nil
		alive[drop] = false
		count--
		g.merged++
	}
	for c := range n {
		if alive[c] {
			slices.Sort(members[c])
			g.shards = append(g.shards, members[c])
		}
	}
	slices.SortFunc(g.shards, func(a, b []int) int { return cmp.Compare(a[0], b[0]) })
	return g
}
