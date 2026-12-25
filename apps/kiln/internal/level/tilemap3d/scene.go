package tilemap3d

import (
	"bytes"
	"fmt"
	"image/png"
	"math"
	"slices"
	"sort"
	"strings"

	kilntilemap "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tilemap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/tilemap3d/mapspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/wfc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
)

// Options configure Build.
type Options struct {
	// MappingDir is the directory kit paths in the mapping file are relative to.
	MappingDir string
	// SceneDir is the directory the scene is saved in; kits must lie inside it.
	SceneDir string
	// Name names the scene and prefixes the directory its models go in.
	Name string
	// GridMap places the kit pieces as an NSGo Game grid map, with its mesh library, in the models' directory instead of an object each.
	GridMap bool
}

// OutFile is a file the level needs beside its scene, by slash-separated path from the scene's directory.
type OutFile struct {
	Path string
	Data []byte
}

// Result is a built level: its scene, the files it names and what it holds.
type Result struct {
	Scene  *sceneformat.SceneDoc
	Files  []OutFile
	Report Report
}

// Report is what the level holds, for -json.
type Report struct {
	Map        string        `json:"map"`
	Format     string        `json:"format"`
	Width      int           `json:"width"`
	Height     int           `json:"height"`
	TileWidth  int           `json:"tileWidth"`
	TileHeight int           `json:"tileHeight"`
	TileSize   float64       `json:"tileSize"`
	Layers     []LayerReport `json:"layers"`
	// Tiles counts the non-empty cells of every layer built, and Mapped those a rule matched.
	Tiles  int `json:"tiles"`
	Mapped int `json:"mapped"`
	// Unmapped lists the tiles and IntGrid values no rule matched, with how many cells hold each.
	Unmapped []Unmapped `json:"unmapped"`
	Blocks   int        `json:"blocks"`
	// FlatTiles counts the blocks of no height.
	FlatTiles      int            `json:"flatTiles"`
	Ramps          int            `json:"ramps"`
	Crosses        int            `json:"crosses"`
	Billboards     int            `json:"billboards"`
	KitPieces      int            `json:"kitPieces"`
	AutotileMisses int            `json:"autotileMisses,omitempty"`
	Chunks         []ChunkReport  `json:"chunks"`
	Triangles      int            `json:"triangles"`
	Atlases        []AtlasReport  `json:"atlases"`
	Colliders      Colliders      `json:"colliders"`
	Nodes          Nodes          `json:"nodes"`
	GridMap        *GridMapReport `json:"gridMap,omitempty"`
}

// LayerReport counts one layer's cells.
type LayerReport struct {
	Name   string `json:"name"`
	Tiles  int    `json:"tiles"`
	Mapped int    `json:"mapped"`
}

// Unmapped is a tile, or an IntGrid value, no rule matched.
type Unmapped struct {
	Layer   string `json:"layer"`
	Tileset string `json:"tileset,omitempty"`
	Tile    *int   `json:"tile,omitempty"`
	IntGrid *int   `json:"intgrid,omitempty"`
	Count   int    `json:"count"`
}

// ChunkReport is one chunk: its cells and its models.
type ChunkReport struct {
	Name string `json:"name"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
	W    int    `json:"w"`
	H    int    `json:"h"`
	// Model holds the blocks and ramps, Decor the cross sprites; either may be empty.
	Model          string `json:"model,omitempty"`
	Decor          string `json:"decor,omitempty"`
	Triangles      int    `json:"triangles"`
	DecorTriangles int    `json:"decorTriangles"`
	// Materials counts the materials, and so the draw calls, of both models.
	Materials int `json:"materials"`
}

// AtlasReport is one tileset's atlas.
type AtlasReport struct {
	Tileset string `json:"tileset"`
	Tiles   int    `json:"tiles"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Pad     int    `json:"pad"`
}

// Colliders counts the colliders by kind.
type Colliders struct {
	Mode string `json:"mode"`
	// Boxes are the merged boxes over Cells solid cells.
	Boxes  int `json:"boxes"`
	Cells  int `json:"cells"`
	Ramps  int `json:"ramps"`
	Meshes int `json:"meshes"`
	Kits   int `json:"kits"`
}

// Nodes counts the scene nodes made from the map's objects, by kind.
type Nodes struct {
	Objects  int `json:"objects"`
	Spawns   int `json:"spawns"`
	Triggers int `json:"triggers"`
	Lights   int `json:"lights"`
	Markers  int `json:"markers"`
}

// Build turns the map into a level as the mapping file says.
func Build(src *Source, f *mapspec.File, o Options) (*Result, error) {
	m := src.Map
	rep := Report{
		Map: src.Path, Format: src.Format, Width: m.Width, Height: m.Height,
		TileWidth: int(m.TileWidth), TileHeight: int(m.TileHeight), TileSize: f.TileSize,
		Unmapped: []Unmapped{}, Chunks: []ChunkReport{}, Atlases: []AtlasReport{},
		Colliders: Colliders{Mode: f.Collision},
	}
	lv := &level{src: src, file: f, report: &rep}
	if err := lv.resolve(o); err != nil {
		return nil, err
	}
	for _, l := range rep.Layers {
		rep.Tiles += l.Tiles
		rep.Mapped += l.Mapped
	}
	rep.Unmapped = lv.unmappedList()
	for _, b := range lv.blocks {
		if b.flat() {
			rep.FlatTiles++
		} else {
			rep.Blocks++
		}
	}
	rep.Ramps, rep.KitPieces = len(lv.ramps), len(lv.kits)
	for _, s := range lv.sprites {
		if s.billboard {
			rep.Billboards++
		} else {
			rep.Crosses++
		}
	}

	faces := lv.faces()
	used := map[int][]int{}
	for _, fc := range faces {
		if !slices.Contains(used[fc.tile.ts], fc.tile.id) {
			used[fc.tile.ts] = append(used[fc.tile.ts], fc.tile.id)
		}
	}
	atlases := map[int]*atlas{}
	for _, ti := range sortedKeys(used) {
		ids := used[ti]
		slices.Sort(ids)
		a, err := lv.buildAtlas(m.Tilesets[ti], ids)
		if err != nil {
			return nil, err
		}
		atlases[ti] = a
		rep.Atlases = append(rep.Atlases, AtlasReport{Tileset: a.ts.Name, Tiles: len(ids), Width: a.img.Bounds().Dx(), Height: a.img.Bounds().Dy(), Pad: a.pad})
	}

	res := &Result{}
	dir := o.Name + "_chunks"
	var objs []sceneformat.ObjectDoc
	for _, cr := range lv.chunks(faces) {
		in := func(fc *face) bool { return fc.cx >= cr.x && fc.cx < cr.x+cr.w && fc.cy >= cr.y && fc.cy < cr.y+cr.h }
		name := fmt.Sprintf("chunk_%d_%d", cr.x, cr.y)
		c := ChunkReport{Name: name, X: cr.x, Y: cr.y, W: cr.w, H: cr.h}
		for _, decor := range []bool{false, true} {
			var part []face
			for i := range faces {
				if faces[i].decor == decor && in(&faces[i]) {
					part = append(part, faces[i])
				}
			}
			if len(part) == 0 {
				continue
			}
			mname := name
			if decor {
				mname = fmt.Sprintf("decor_%d_%d", cr.x, cr.y)
			}
			built, tris, mats := chunkModel(mname, part, atlases, decor)
			glb, _, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				return nil, fmt.Errorf("chunk %s: %w", mname, err)
			}
			file := dir + "/" + mname + ".glb"
			res.Files = append(res.Files, OutFile{Path: file, Data: glb})
			c.Materials += mats
			obj := sceneformat.ObjectDoc{ID: mname, Model: file, Groups: []string{"level"}}
			if decor {
				c.Decor, c.DecorTriangles = file, tris
				obj.CastShadow = sceneformat.CastShadowOff
			} else {
				c.Model, c.Triangles = file, tris
				if f.Collision == mapspec.CollisionMesh {
					obj.Components = map[string]any{
						sceneformat.Body3DComponentName:     map[string]any{"version": 1, "kind": "static"},
						sceneformat.Collider3DComponentName: map[string]any{"version": 1, "shape": "trimesh"},
					}
					rep.Colliders.Meshes++
				}
			}
			rep.Triangles += tris
			objs = append(objs, obj)
		}
		rep.Chunks = append(rep.Chunks, c)
	}

	if o.GridMap {
		gobjs, files, gr, err := lv.kitGridMap(dir, o.Name)
		if err != nil {
			return nil, err
		}
		if gr != nil {
			objs = append(objs, gobjs...)
			res.Files = append(res.Files, files...)
			rep.GridMap = gr
		}
	} else {
		kitObjs, err := lv.kitObjects(o.SceneDir)
		if err != nil {
			return nil, err
		}
		objs = append(objs, kitObjs...)
	}
	bills, files, err := lv.billboards(dir)
	if err != nil {
		return nil, err
	}
	objs = append(objs, bills...)
	res.Files = append(res.Files, files...)

	var col []sceneformat.ObjectDoc
	if f.Collision == mapspec.CollisionBoxes {
		col = lv.boxColliders()
	}
	ents, spawn := lv.objectNodes()
	layers := []sceneformat.LayerDoc{{Name: "level", Objects: append(lv.viewObjects(spawn), objs...)}}
	if len(col) > 0 {
		layers = append(layers, sceneformat.LayerDoc{Name: "collision", Objects: col})
	}
	if len(ents) > 0 {
		layers = append(layers, sceneformat.LayerDoc{Name: "objects", Objects: ents})
	}
	ptr := func(v float32) *float32 { return &v }
	res.Scene = &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    o.Name,
		Environment: &sceneformat.EnvironmentDoc{
			Sky:              &sceneformat.SkyDoc{Kind: "gradient", Zenith: "#6f9fd8", Horizon: "#cfdce8", Ground: "#5d5a52"},
			AmbientIntensity: ptr(0.45),
		},
		Layers: layers,
	}
	res.Report = rep
	return res, nil
}

func sortedKeys[V any](m map[int]V) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// rect is a chunk's cells.
type rect struct{ x, y, w, h int }

// chunks cuts the map into chunk-sized squares holding faces, row by row, and splits any whose solid or decor model would hold more than chunkTriangles into quarters until each fits or is one cell.
func (lv *level) chunks(faces []face) []rect {
	f := lv.file
	cells := make([][2]int, lv.w*lv.h)
	for _, fc := range faces {
		k := 0
		if fc.decor {
			k = 1
		}
		cells[fc.cy*lv.w+fc.cx][k] += fc.tris()
	}
	count := func(r rect) (solid, decor int) {
		for y := r.y; y < r.y+r.h; y++ {
			for x := r.x; x < r.x+r.w; x++ {
				solid += cells[y*lv.w+x][0]
				decor += cells[y*lv.w+x][1]
			}
		}
		return
	}
	var out []rect
	var split func(r rect)
	split = func(r rect) {
		s, d := count(r)
		if s+d == 0 {
			return
		}
		if (s > f.ChunkTriangles || d > f.ChunkTriangles) && (r.w > 1 || r.h > 1) {
			hw, hh := (r.w+1)/2, (r.h+1)/2
			for _, q := range []rect{{r.x, r.y, hw, hh}, {r.x + hw, r.y, r.w - hw, hh}, {r.x, r.y + hh, hw, r.h - hh}, {r.x + hw, r.y + hh, r.w - hw, r.h - hh}} {
				if q.w > 0 && q.h > 0 {
					split(q)
				}
			}
			return
		}
		out = append(out, r)
	}
	for y := 0; y < lv.h; y += f.Chunk {
		for x := 0; x < lv.w; x += f.Chunk {
			split(rect{x, y, min(f.Chunk, lv.w-x), min(f.Chunk, lv.h-y)})
		}
	}
	return out
}

// chunkModel merges faces into one model of one part per atlas: opaque, or cut out at half alpha when the atlas has transparent pixels, and always cut out for decor. Each triangle is wound counter-clockwise about its face's normal.
func chunkModel(name string, faces []face, atlases map[int]*atlas, decor bool) (*scenemodel.Built, int, int) {
	byTS := map[int][]face{}
	for _, fc := range faces {
		byTS[fc.tile.ts] = append(byTS[fc.tile.ts], fc)
	}
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	_ = root.AddChild(n)
	d := &scenemodel.Drawable{Node: n}
	tris := 0
	for i, ti := range sortedKeys(byTS) {
		a := atlases[ti]
		var mesh render3d.Mesh
		for _, fc := range byTS[ti] {
			base := uint32(len(mesh.Positions))
			for k, p := range fc.pos {
				uv := a.uv(fc.tile.id, fc.st[k], fc.tile.flags)
				mesh.Positions = append(mesh.Positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
				mesh.Normals = append(mesh.Normals, math3d.Vec3{X: float32(fc.n[0]), Y: float32(fc.n[1]), Z: float32(fc.n[2])})
				mesh.UVs = append(mesh.UVs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
			}
			for k := 1; k+1 < len(fc.pos); k++ {
				i0, i1, i2 := 0, k, k+1
				p0, p1, p2 := fc.pos[i0], fc.pos[i1], fc.pos[i2]
				e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
				e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
				c := [3]float64{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
				if c[0]*fc.n[0]+c[1]*fc.n[1]+c[2]*fc.n[2] < 0 {
					i1, i2 = i2, i1
				}
				mesh.Indices = append(mesh.Indices, base+uint32(i0), base+uint32(i1), base+uint32(i2))
				tris++
			}
		}
		mat := scenemodel.Material{
			Name:      a.ts.Name,
			BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
			Roughness: 0.9,
			BaseColorTexture: &scenemodel.Texture{
				Name: a.ts.Name + "_atlas", Image: a.img,
				// Nearest sampling without mipmaps keeps pixel art sharp and stops smaller mips from blending neighbouring tiles.
				Sampler: render3d.SamplerNearestClamp(),
			},
		}
		if decor || !opaque(a.img) {
			mat.AlphaMode, mat.AlphaCutoff = render3d.AlphaMask, 0.5
		}
		if decor {
			mat.Name += "_cutout"
		}
		d.Parts = append(d.Parts, scenemodel.Part{Mesh: mesh, MeshID: uint32(i + 1), Material: mat, MaterialID: uint32(i + 1)})
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    len(d.Parts),
		Materials: len(d.Parts),
	}, tris, len(d.Parts)
}

// kitObjects places the kit pieces through wfc's placement, standing each at its cell's centre on base, mirrored and scaled to tileSize when the kit's grid differs.
func (lv *level) kitObjects(sceneDir string) ([]sceneformat.ObjectDoc, error) {
	ts := lv.file.TileSize
	var out []sceneformat.ObjectDoc
	seen := map[string]int{}
	for _, p := range lv.kits {
		objs, err := wfc.LevelObjects(p.kit, []wfc.Placement{{Piece: p.piece, Rot: p.rot}}, sceneDir)
		if err != nil {
			return nil, err
		}
		o := objs[0]
		o.ID = fmt.Sprintf("kit_%s_%d_%d", idPart(p.piece), p.x, p.y)
		if n := seen[o.ID]; n > 0 {
			seen[o.ID]++
			o.ID = fmt.Sprintf("%s_%d", o.ID, n)
		} else {
			seen[o.ID] = 1
		}
		o.Groups = []string{"kit"}
		o.X += float32((float64(p.x) + 0.5) * ts)
		o.PosZ += float32((float64(p.y) + 0.5) * ts)
		o.Y += float32(p.base)
		s := float32(ts / p.kit.Manifest.Grid)
		if p.mirror || math.Abs(float64(s)-1) > 1e-6 {
			sx, sy, sz := s, s, s
			if p.mirror {
				sx = -s
			}
			o.ScaleX, o.ScaleY, o.ScaleZ = &sx, &sy, &sz
		}
		if p.collide && lv.file.Collision != mapspec.CollisionNone {
			o.Components = map[string]any{sceneformat.Body3DComponentName: map[string]any{"version": 1, "kind": "static"}}
			lv.report.Colliders.Kits++
		}
		out = append(out, o)
	}
	return out, nil
}

// billboards are Sprite3D objects turning about +Y, their bottom on the cell's surface, each tile cut out to a PNG once.
func (lv *level) billboards(dir string) ([]sceneformat.ObjectDoc, []OutFile, error) {
	ts := lv.file.TileSize
	var objs []sceneformat.ObjectDoc
	var files []OutFile
	written := map[tileRef]string{}
	for _, s := range lv.sprites {
		if !s.billboard {
			continue
		}
		tset := lv.src.Map.Tilesets[s.tile.ts]
		file, ok := written[s.tile]
		if !ok {
			img, err := lv.src.TileImage(tset, s.tile.id)
			if err != nil {
				return nil, nil, err
			}
			var b bytes.Buffer
			if err := png.Encode(&b, spriteImage(img, s.tile.flags)); err != nil {
				return nil, nil, err
			}
			suffix := ""
			if s.tile.flags != 0 {
				suffix = "_h"
			}
			file = fmt.Sprintf("%s/sprite_%s_%d%s.png", dir, idPart(tset.Name), s.tile.id, suffix)
			written[s.tile] = file
			files = append(files, OutFile{Path: file, Data: b.Bytes()})
		}
		px := float32(s.height / float64(tset.TileHeight))
		objs = append(objs, sceneformat.ObjectDoc{
			ID: fmt.Sprintf("billboard_%d_%d", s.x, s.y), Groups: []string{"billboard"},
			X: float32((float64(s.x) + 0.5) * ts), Y: float32(s.base + s.height/2), PosZ: float32((float64(s.y) + 0.5) * ts),
			Sprite3D: &sceneformat.Sprite3DDoc{Texture: file, PixelSize: px, Billboard: "axial"},
		})
	}
	return objs, files, nil
}

// boxColliders merges each cell's colliding spans, blocks over their height and flat tiles over the floor thickness under them, and covers the cells sharing a span with the fewest boxes greedily (kiln tilemap's MergeRects); each ramp gets a tilted box under its slope.
func (lv *level) boxColliders() []sceneformat.ObjectDoc {
	f := lv.file
	ts := f.TileSize
	spans := make([][]interval, lv.w*lv.h)
	for _, b := range lv.blocks {
		if !b.collide {
			continue
		}
		s := interval{b.bottom, b.top}
		if b.flat() {
			s.lo = b.top - f.Floor
		}
		c := b.y*lv.w + b.x
		spans[c] = append(spans[c], s)
	}
	keys := map[interval]bool{}
	for c, ss := range spans {
		if len(ss) == 0 {
			continue
		}
		sort.Slice(ss, func(i, j int) bool { return ss[i].lo < ss[j].lo })
		merged := []interval{ss[0]}
		for _, s := range ss[1:] {
			last := &merged[len(merged)-1]
			if s.lo <= last.hi+eps {
				last.hi = math.Max(last.hi, s.hi)
			} else {
				merged = append(merged, s)
			}
		}
		spans[c] = merged
		for _, s := range merged {
			keys[s] = true
		}
		lv.report.Colliders.Cells++
	}
	order := make([]interval, 0, len(keys))
	for k := range keys {
		order = append(order, k)
	}
	sort.Slice(order, func(i, j int) bool {
		if order[i].lo != order[j].lo {
			return order[i].lo < order[j].lo
		}
		return order[i].hi < order[j].hi
	})
	box := func(id string, cx, cy, cz, w, h, d float64) sceneformat.ObjectDoc {
		return sceneformat.ObjectDoc{
			ID: id, Groups: []string{"collision"}, X: f32(cx), Y: f32(cy), PosZ: f32(cz),
			Components: map[string]any{
				sceneformat.Body3DComponentName:     map[string]any{"version": 1, "kind": "static"},
				sceneformat.Collider3DComponentName: map[string]any{"version": 1, "shape": "box", "width": r6(w), "height": r6(h), "depth": r6(d)},
			},
		}
	}
	var out []sceneformat.ObjectDoc
	for _, k := range order {
		set := make([]bool, lv.w*lv.h)
		for c, ss := range spans {
			set[c] = slices.Contains(ss, k)
		}
		for _, r := range kilntilemap.MergeRects(set, lv.w, lv.h) {
			out = append(out, box(fmt.Sprintf("box_%d", len(out)),
				(float64(r.X)+float64(r.W)/2)*ts, (k.lo+k.hi)/2, (float64(r.Y)+float64(r.H)/2)*ts,
				float64(r.W)*ts, k.hi-k.lo, float64(r.H)*ts))
		}
	}
	lv.report.Colliders.Boxes = len(out)
	for _, r := range lv.ramps {
		if !r.collide {
			continue
		}
		cx, cz := (float64(r.x)+0.5)*ts, (float64(r.y)+0.5)*ts
		id := fmt.Sprintf("ramp_%d_%d", r.x, r.y)
		if r.rise < eps {
			out = append(out, box(id, cx, r.base-f.Floor/2, cz, ts, f.Floor, ts))
			lv.report.Colliders.Ramps++
			continue
		}
		run, rise := ts, r.rise
		l := math.Hypot(run, rise)
		a := math.Atan2(rise, run)
		st := dirStep[r.dir]
		n := normalize([3]float64{-float64(st[0]) * rise, run, -float64(st[1]) * rise})
		mid := r.base + rise/2
		o := box(id, cx-n[0]*f.Floor/2, mid-n[1]*f.Floor/2, cz-n[2]*f.Floor/2, ts, f.Floor, ts)
		col := o.Components[sceneformat.Collider3DComponentName].(map[string]any)
		switch r.dir {
		case east, west:
			col["width"] = r6(l)
			if r.dir == east {
				o.RotZ = f32(a)
			} else {
				o.RotZ = f32(-a)
			}
		default:
			col["depth"] = r6(l)
			if r.dir == north {
				o.RotX = f32(a)
			} else {
				o.RotX = f32(-a)
			}
		}
		out = append(out, o)
		lv.report.Colliders.Ramps++
	}
	return out
}

func f32(v float64) float32 { return float32(math.Round(v*1e5) / 1e5) }
func r6(v float64) float64  { return math.Round(v*1e6) / 1e6 }

// objectNodes makes every object of the map's object and Entities layers a node at its centre, on the top of its cell, of the kind its rule gives, keeping its name, type and custom fields as the node's properties. It returns the first spawn's position too.
func (lv *level) objectNodes() ([]sceneformat.ObjectDoc, *[3]float64) {
	f, m := lv.file, lv.src.Map
	ts := f.TileSize
	var out []sceneformat.ObjectDoc
	var spawn *[3]float64
	ids := map[string]int{}
	for _, layer := range m.Objects {
		for _, ob := range layer.Objects {
			rule := mapspec.ObjectRule{Kind: mapspec.KindMarker, Height: mapspec.DefaultTriggerHeight}
			for _, r := range f.Objects {
				if (r.Layer == "" || r.Layer == layer.Name) && (r.Type == "" || r.Type == ob.Type) && (r.Name == "" || r.Name == ob.Name) {
					rule = r
					break
				}
			}
			px, py := float64(ob.X)+float64(layer.OffsetX), float64(ob.Y)+float64(layer.OffsetY)
			w, h := float64(ob.Width), float64(ob.Height)
			if ob.Shape == gametilemap.ObjectTile {
				py -= h
			}
			if ob.Shape != gametilemap.ObjectPoint {
				px, py = px+w/2, py+h/2
			}
			cx, cy := px/float64(m.TileWidth), py/float64(m.TileHeight)
			gx, gy := min(max(int(math.Floor(cx)), 0), lv.w-1), min(max(int(math.Floor(cy)), 0), lv.h-1)
			top := lv.cellTop(gx, gy)
			if math.IsInf(top, -1) {
				top = lv.terrain[gy*lv.w+gx]
			}
			pos := [3]float64{cx * ts, top + rule.Y, cy * ts}
			label := ob.Type
			if label == "" {
				label = ob.Name
			}
			if label == "" {
				label = rule.Kind
			}
			base := rule.Kind + "_" + idPart(strings.ToLower(label))
			id := fmt.Sprintf("%s_%d", base, ids[base])
			ids[base]++
			props := map[string]any{}
			for k, p := range ob.Properties {
				props[k] = propValue(p.Value)
			}
			if ob.Type != "" {
				props["type"] = ob.Type
			}
			props["layer"] = layer.Name
			o := sceneformat.ObjectDoc{ID: id, Name: ob.Name, Groups: []string{rule.Kind}, X: f32(pos[0]), Y: f32(pos[1]), PosZ: f32(pos[2]), RotY: f32(-float64(ob.Rotation) * math.Pi / 180), Properties: props}
			lv.report.Nodes.Objects++
			switch rule.Kind {
			case mapspec.KindSpawn:
				lv.report.Nodes.Spawns++
				if spawn == nil {
					p := pos
					spawn = &p
				}
			case mapspec.KindTrigger:
				lv.report.Nodes.Triggers++
				bw, bd := math.Max(w/float64(m.TileWidth), 1)*ts, math.Max(h/float64(m.TileHeight), 1)*ts
				if ob.Shape == gametilemap.ObjectPoint {
					bw, bd = ts, ts
				}
				o.Y = f32(pos[1] + rule.Height/2)
				o.Components = map[string]any{
					sceneformat.Body3DComponentName:     map[string]any{"version": 1, "kind": "trigger"},
					sceneformat.Collider3DComponentName: map[string]any{"version": 1, "shape": "box", "width": r6(bw), "height": r6(rule.Height), "depth": r6(bd), "isTrigger": true},
				}
			case mapspec.KindLight:
				lv.report.Nodes.Lights++
				in, rg := float32(rule.Light.Intensity), float32(rule.Light.Range)
				o.Light = &sceneformat.LightDoc{Kind: sceneformat.LightPoint, Color: rule.Light.Color, Intensity: &in, Range: rg}
			default:
				lv.report.Nodes.Markers++
			}
			out = append(out, o)
		}
	}
	return out, spawn
}

// propValue is a map property's value as a scene property: strings, booleans and numbers as they are, nested classes as maps and anything else as text.
func propValue(v any) any {
	switch t := v.(type) {
	case string, bool, int, int64, float64:
		return t
	case float32:
		return float64(t)
	case gametilemap.Properties:
		out := map[string]any{}
		for k, p := range t {
			out[k] = propValue(p.Value)
		}
		return out
	}
	return fmt.Sprint(v)
}

// viewObjects are the level's cameras and sun: "camera", the current one, looking down on the whole map from the south-east, and "eye", at a player's eye height on the first spawn, or south of the map's middle, looking north and a little down.
func (lv *level) viewObjects(spawn *[3]float64) []sceneformat.ObjectDoc {
	ts := lv.file.TileSize
	w, d := float64(lv.w)*ts, float64(lv.h)*ts
	top := 0.0
	for _, t := range lv.colTop {
		if !math.IsInf(t, -1) {
			top = math.Max(top, t)
		}
	}
	cx, cy, cz := w/2, top/3, d/2
	size := math.Max(math.Max(w, d), 4)
	dir := normalize([3]float64{0.55, 0.8, 0.75})
	dist := size * 1.25
	cam := [3]float64{cx + dir[0]*dist, cy + dir[1]*dist, cz + dir[2]*dist}
	aim := func(from, to [3]float64) (yaw, pitch float32) {
		v := [3]float64{to[0] - from[0], to[1] - from[1], to[2] - from[2]}
		return f32(math.Atan2(-v[0], -v[2])), f32(math.Atan2(v[1], math.Hypot(v[0], v[2])))
	}
	ptr := func(v float32) *float32 { return &v }
	yaw, pitch := aim(cam, [3]float64{cx, cy, cz})
	eye := [3]float64{cx, 0, cz + d*0.3}
	if spawn != nil {
		eye = *spawn
	} else {
		gx, gy := min(int(eye[0]/ts), lv.w-1), min(int(eye[2]/ts), lv.h-1)
		if t := lv.cellTop(gx, gy); !math.IsInf(t, -1) {
			eye[1] = t
		}
	}
	eye[1] += 1.6 * ts
	eyeYaw, eyePitch := aim(eye, [3]float64{eye[0], eye[1] - 0.6*ts, eye[2] - 4*ts})
	return []sceneformat.ObjectDoc{
		{ID: "camera", X: f32(cam[0]), Y: f32(cam[1]), PosZ: f32(cam[2]), RotX: pitch, RotY: yaw,
			Camera: &sceneformat.Camera3DDoc{FOV: ptr(40), Near: ptr(f32(math.Max(0.05, dist/500))), Far: ptr(f32(dist * 6)), Current: true}},
		{ID: "eye", X: f32(eye[0]), Y: f32(eye[1]), PosZ: f32(eye[2]), RotX: eyePitch, RotY: eyeYaw,
			Camera: &sceneformat.Camera3DDoc{FOV: ptr(70), Near: ptr(f32(0.05 * ts)), Far: ptr(f32(dist * 6))}},
		{ID: "sun", Y: f32(top + size), RotX: -0.9, RotY: 0.6,
			Light: &sceneformat.LightDoc{Kind: sceneformat.LightDirectional, Color: "#fff1dc", Intensity: ptr(2.4), Shadows: true}},
	}
}

// idPart is s with every character but ASCII letters, digits, '_' and '-' replaced by '_'.
func idPart(s string) string {
	b := []byte(s)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			b[i] = '_'
		}
	}
	return string(b)
}
