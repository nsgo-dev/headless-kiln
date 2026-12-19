package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/tileset"
)

// tilesetCommand renders a 2D autotile sheet from the four base pieces of a modular 3D kit.
var tilesetCommand = &command{
	name:    "tileset",
	args:    "<kit dir>",
	summary: "Render a 2D autotile sheet (blob 47, Wang corner or edge 16) from a 3D kit's center, edge, outer and inner pieces, with Godot 4 and Tiled terrain files",
	define:  defineTileset,
}

// tilesetPieceExts are the model files a kit piece may be, in the order they are looked for.
var tilesetPieceExts = []string{".glb", ".gltf", ".cad.yaml", ".sculpt.yaml", ".obj", ".stl"}

type tilesetTile struct {
	ID       int     `json:"id"`
	Col      int     `json:"col"`
	Row      int     `json:"row"`
	Mask     int     `json:"mask"`
	Sides    string  `json:"sides"`
	Corners  string  `json:"corners"`
	WangID   [8]int  `json:"wangid"`
	Coverage float64 `json:"coverage"`
	Pieces   string  `json:"pieces"`
}

type tilesetMeta struct {
	Layout     string        `json:"layout"`
	View       string        `json:"view"`
	Image      string        `json:"image"`
	TileWidth  int           `json:"tileWidth"`
	TileHeight int           `json:"tileHeight"`
	Columns    int           `json:"columns"`
	Rows       int           `json:"rows"`
	Terrain    string        `json:"terrain"`
	Tiles      []tilesetTile `json:"tiles"`
}

type tilesetResult struct {
	result
	Kit       string `json:"kit"`
	Output    string `json:"output,omitempty"`
	Metadata  string `json:"metadata,omitempty"`
	Godot     string `json:"godot,omitempty"`
	Tiled     string `json:"tiled,omitempty"`
	PixelHash string `json:"pixelHash,omitempty"`
	Count     int    `json:"count"`
	tilesetMeta
	deviceDoc
	GOARCH string `json:"goarch"`
}

func defineTileset(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out, godotOut, tiledOut string
		layoutStr, view         string
		cell                    size
		cellMetres              float64
		columns                 int
		terrain                 string
		studioPreset            string
		studioRotate            float64
		ss, msaa                int
		device                  string
		jsonOut                 bool
	)
	fs.StringVar(&out, "o", "", "output sheet PNG `file` (default out/<kit>-tileset.png); the tile metadata is written beside it as .json")
	fs.StringVar(&layoutStr, "layout", string(tileset.Blob), "autotile `layout`: blob (47 tiles matching sides and corners), wang-corner (16 tiles matching corners) or wang-edge (16 tiles matching sides)")
	fs.StringVar(&view, "view", "top", "camera `view`: top (orthographic, straight down, north up) or iso (2:1 isometric from the south-east, the floor diamond along the bottom of each cell)")
	fs.Var(&cell, "size", "cell `WxH` in pixels (default 32x32 for top, 64x64 for iso); top needs a square cell, iso a width divisible by 4 and a height of at least half the width")
	fs.Float64Var(&cellMetres, "cell", 1, "the kit's cell edge in `metres`: each piece covers -cell/2..cell/2 in X and Z around its origin, its floor at y = 0")
	fs.IntVar(&columns, "columns", 0, "tiles per sheet row (default 8 for blob, 4 for the Wang layouts)")
	fs.StringVar(&terrain, "terrain", "ground", "terrain `name` in the Godot and Tiled files")
	fs.StringVar(&godotOut, "godot", "", "also write a Godot 4 TileSet `file` (.tres) with terrain peering bits")
	fs.StringVar(&tiledOut, "tiled", "", "also write a Tiled tileset `file` (.tsx) with a wangset")
	fs.StringVar(&studioPreset, "studio-preset", scenecore3.StudioPresetOutdoor, "studio lighting `preset`, the same for every tile: product, 3-point, rembrandt, rim, outdoor, dramatic or flat")
	fs.Float64Var(&studioRotate, "studio-rotate", 0, "rotate the studio lighting rig around world Y in `degrees`")
	fs.IntVar(&ss, "ss", 2, fmt.Sprintf("supersampling factor `N` (1-%d); it smooths edges without letting the transparent background into a tile's border pixels", maxSS))
	fs.IntVar(&msaa, "msaa", 0, "multisample count `N`, 0 (scene default), 1 or 4")
	addAssetDeviceFlag(fs, &device)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("tileset takes one kit directory, got %d arguments", len(args))
		}
		layout, err := tileset.ParseLayout(layoutStr)
		if err != nil {
			return usagef("-layout: %v", err)
		}
		iso := false
		switch view {
		case "top":
			if cell.W == 0 {
				cell = size{W: 32, H: 32}
			}
			if cell.W != cell.H {
				return usagef("-size must be square with -view top, got %dx%d", cell.W, cell.H)
			}
		case "iso":
			iso = true
			if cell.W == 0 {
				cell = size{W: 64, H: 64}
			}
			if cell.W%4 != 0 || cell.H%2 != 0 || cell.H < cell.W/2 {
				return usagef("-size with -view iso needs a width divisible by 4 and an even height of at least half the width, got %dx%d", cell.W, cell.H)
			}
		default:
			return usagef("-view must be top or iso, got %q", view)
		}
		if math.IsNaN(cellMetres) || math.IsInf(cellMetres, 0) || cellMetres <= 0 {
			return usagef("-cell must be a positive length, got %v", cellMetres)
		}
		tiles := tileset.Tiles(layout)
		if columns == 0 {
			columns = 4
			if layout == tileset.Blob {
				columns = 8
			}
		}
		if columns < 1 || columns > len(tiles) {
			return usagef("-columns must be between 1 and %d, got %d", len(tiles), columns)
		}
		rows := (len(tiles) + columns - 1) / columns
		if ss < 1 || ss > maxSS {
			return usagef("-ss must be between 1 and %d, got %d", maxSS, ss)
		}
		if cell.W*ss > maxEdge || cell.H*ss > maxEdge || cell.W*columns > maxEdge || cell.H*rows > maxEdge {
			return usagef("-size %dx%d makes a sheet or supersampled cell larger than %d pixels", cell.W, cell.H, maxEdge)
		}
		if msaa != 0 && msaa != 1 && msaa != 4 {
			return usagef("-msaa must be 0, 1 or 4, got %d", msaa)
		}
		if strings.TrimSpace(terrain) == "" {
			return usagef("-terrain must not be empty")
		}
		preset, err := scenecore6.ParseStudioPreset(studioPreset)
		if err != nil {
			return usagef("-studio-preset: %v", err)
		}
		parsedDevice, err := parseDeviceFlag(device)
		if err != nil {
			return err
		}

		kitDir := args[0]
		if out == "" {
			out = filepath.Join("out", filepath.Base(filepath.Clean(kitDir))+"-tileset.png")
		}
		metaPath := strings.TrimSuffix(out, filepath.Ext(out)) + ".json"
		doc := tilesetResult{
			result: result{Version: jsonVersion, Command: "tileset", Diagnostics: []diag.Diagnostic{}},
			Kit:    kitDir,
			tilesetMeta: tilesetMeta{
				Layout: string(layout), View: view, TileWidth: cell.W, TileHeight: cell.H,
				Columns: columns, Rows: rows, Terrain: terrain,
			},
			GOARCH: runtime.GOARCH,
		}

		kit, ds, err := loadTilesetKit(kitDir, cellMetres)
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if err != nil {
			return err
		}
		if diag.HasErrors(ds) {
			diag.Sort(doc.Diagnostics)
			return a.finish(jsonOut, &doc, &doc.result)
		}

		workDir, err := os.MkdirTemp("", "kiln-tileset-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(workDir)
		c := &common{size: cell, ss: ss, msaa: msaa, fxaaMode: rendercore.FXAAOff, device: parsedDevice, json: jsonOut, renders: true}
		cam := tilesetCamera(kit, iso, cellMetres, cell)
		sheet := image.NewRGBA(image.Rect(0, 0, cell.W*columns, cell.H*rows))
		for i, t := range tiles {
			col, row := i%columns, i/columns
			ps := tileset.Compose(layout, t)
			var img *image.RGBA
			if !t.Empty(layout) {
				img, err = a.renderTilesetTile(kit, ps, cellMetres, workDir, c, cam, preset, studioRotate)
				if err != nil {
					return fmt.Errorf("tile %d (mask %d): %w", i, t.Mask, err)
				}
				draw.Draw(sheet, image.Rect(col*cell.W, row*cell.H, (col+1)*cell.W, (row+1)*cell.H), img, image.Point{}, draw.Src)
			}
			doc.Tiles = append(doc.Tiles, tilesetTileDoc(layout, i, col, row, t, ps, img))
		}
		if c.pinned != nil {
			doc.deviceDoc = deviceDocOf(*c.pinned)
		}

		if err := writePNGFile(out, sheet); err != nil {
			return err
		}
		doc.Output, doc.Count, doc.PixelHash = out, len(tiles), renderanime.PixelHash(sheet)
		doc.Image = filepath.Base(out)
		meta, err := json.MarshalIndent(doc.tilesetMeta, "", "  ")
		if err != nil {
			return err
		}
		if err := mediaexr.WriteFile(metaPath, append(meta, '\n')); err != nil {
			return err
		}
		doc.Metadata = metaPath

		sh := tileset.Sheet{
			Layout: layout, Iso: iso, TileWidth: cell.W, TileHeight: cell.H, Columns: columns, Tiles: tiles,
			ImageWidth: sheet.Rect.Dx(), ImageHeight: sheet.Rect.Dy(), Terrain: terrain,
		}
		if godotOut != "" {
			if sh.Image, err = tilesetImageRef(godotOut, out); err != nil {
				return err
			}
			if err := writeTilesetFile(godotOut, sh.Godot()); err != nil {
				return err
			}
			doc.Godot = godotOut
		}
		if tiledOut != "" {
			if sh.Image, err = tilesetImageRef(tiledOut, out); err != nil {
				return err
			}
			data, err := sh.Tiled()
			if err != nil {
				return err
			}
			if err := writeTilesetFile(tiledOut, data); err != nil {
				return err
			}
			doc.Tiled = tiledOut
		}
		if !jsonOut {
			for _, p := range []string{out, metaPath, doc.Godot, doc.Tiled} {
				if p != "" {
					fmt.Fprintln(a.stdout, p)
				}
			}
		}
		diag.Sort(doc.Diagnostics)
		return a.finish(jsonOut, &doc, &doc.result)
	}
}

// tilesetKit holds the base pieces' geometry with their files' transforms baked in, in kit space, and the box around all of them.
type tilesetKit struct {
	parts  [4][]scenemodel.Part
	bounds math3d.AABB
}

// loadTilesetKit loads center, edge, outer and inner from dir, each from the first model file of that name.
func loadTilesetKit(dir string, cellMetres float64) (*tilesetKit, []diag.Diagnostic, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, nil, err
	}
	if !info.IsDir() {
		return nil, nil, usagef("tileset takes a kit directory holding center, edge, outer and inner pieces, got the file %s", dir)
	}
	kit := &tilesetKit{bounds: math3d.AABBEmpty()}
	var ds []diag.Diagnostic
	for _, p := range tileset.Pieces {
		path := ""
		for _, ext := range tilesetPieceExts {
			candidate := filepath.Join(dir, p.String()+ext)
			if _, err := os.Stat(candidate); err == nil {
				path = candidate
				break
			}
		}
		if path == "" {
			return nil, nil, usagef("%s has no %s piece: add %s.glb (or .gltf, .cad.yaml, .sculpt.yaml, .obj, .stl)", dir, p, p)
		}
		sc, pds, _, err := loadBakeInput(path)
		ds = append(ds, pds...)
		if err != nil {
			return nil, ds, err
		}
		if diag.HasErrors(pds) {
			continue
		}
		if sc == nil || sc.Built == nil {
			return nil, ds, fmt.Errorf("%s built no scene", path)
		}
		kit.parts[p] = tilesetOpenSides(bakeTilesetParts(sc.Built), p, cellMetres/2)
		if len(kit.parts[p]) == 0 {
			return nil, ds, usagef("%s draws no geometry", path)
		}
		for _, part := range kit.parts[p] {
			for _, v := range part.Mesh.Positions {
				kit.bounds = kit.bounds.ExpandPoint(v)
			}
		}
	}
	return kit, ds, nil
}

// bakeTilesetParts copies every visible part of b with its node's world transform applied, so a piece can be turned and clipped in kit space. Skinned parts keep their rest pose.
func bakeTilesetParts(b *scenemodel.Built) []scenemodel.Part {
	var out []scenemodel.Part
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !tilesetNodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		inv, ok := wm.Inverse()
		if !ok {
			continue
		}
		nm := inv.Transpose()
		flip := wm.Det() < 0
		for _, p := range d.Parts {
			if len(p.Mesh.Positions) == 0 || len(p.Mesh.Indices) == 0 {
				continue
			}
			np := scenemodel.Part{Mesh: p.Mesh, VertexColors: p.VertexColors, MaterialID: p.MaterialID, Material: p.Material}
			np.Mesh = tilesetMapMesh(p.Mesh, wm.TransformPoint, nm.TransformDir, wm.TransformDir)
			if flip {
				for i := 0; i+2 < len(np.Mesh.Indices); i += 3 {
					np.Mesh.Indices[i+1], np.Mesh.Indices[i+2] = np.Mesh.Indices[i+2], np.Mesh.Indices[i+1]
				}
			}
			out = append(out, np)
		}
	}
	return out
}

func tilesetNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

// tilesetMapMesh returns a copy of m with its positions, normals and tangents mapped.
func tilesetMapMesh(m render3d.Mesh, point, normal, tangent func(math3d.Vec3) math3d.Vec3) render3d.Mesh {
	out := m
	out.Positions = make([]math3d.Vec3, len(m.Positions))
	for i, v := range m.Positions {
		out.Positions[i] = point(v)
	}
	if len(m.Normals) > 0 {
		out.Normals = make([]math3d.Vec3, len(m.Normals))
		for i, v := range m.Normals {
			out.Normals[i] = normal(v).Norm()
		}
	}
	if len(m.Tangents) > 0 {
		out.Tangents = make([]math3d.Vec4, len(m.Tangents))
		for i, v := range m.Tangents {
			t := tangent(math3d.Vec3{X: v.X, Y: v.Y, Z: v.Z}).Norm()
			out.Tangents[i] = math3d.Vec4{X: t.X, Y: t.Y, Z: t.Z, W: v.W}
		}
	}
	out.Indices = append([]uint32(nil), m.Indices...)
	return out
}

// tilesetPlace turns piece parts by the placement, moves them to its offset and clips them to its quadrant of the tile.
func tilesetPlace(parts []scenemodel.Part, pl tileset.Placement, cellMetres float64) ([]scenemodel.Part, error) {
	ox, oz := float32(pl.Offset[0]*cellMetres), float32(pl.Offset[1]*cellMetres)
	turn := func(v math3d.Vec3) math3d.Vec3 {
		x, z := tileset.Rotate(float64(v.X), float64(v.Z), pl.Rot)
		return math3d.Vec3{X: float32(x), Y: v.Y, Z: float32(z)}
	}
	move := func(v math3d.Vec3) math3d.Vec3 {
		v = turn(v)
		v.X += ox
		v.Z += oz
		return v
	}
	n := scene3d.NewNode("placement")
	d := &scenemodel.Drawable{Node: n, Object: "placement"}
	for _, p := range parts {
		p.Mesh = tilesetMapMesh(p.Mesh, move, turn, turn)
		d.Parts = append(d.Parts, p)
	}
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{d}}
	// The quadrant is the box between the tile's centre lines and its sides; whatever the piece has beyond them belongs to another quadrant or to a neighbouring tile.
	sx, sz := tileset.QuadrantSigns(pl.Quadrant)
	half := cellMetres / 2
	for _, plane := range []struct{ normal, point [3]float64 }{
		{[3]float64{sx, 0, 0}, [3]float64{}},
		{[3]float64{0, 0, sz}, [3]float64{}},
		{[3]float64{-sx, 0, 0}, [3]float64{sx * half, 0, 0}},
		{[3]float64{0, 0, -sz}, [3]float64{0, 0, sz * half}},
	} {
		opts := authorseamrepair.DefaultBisectOptions()
		opts.Normal, opts.NormalSet = plane.normal, true
		opts.Point, opts.PointSet = plane.point, true
		opts.Keep = authorseamrepair.BisectKeepOuter
		opts.Fill = false
		if _, err := authorseamrepair.BisectBuilt(b, opts); err != nil {
			return nil, err
		}
	}
	var out []scenemodel.Part
	for _, p := range d.Parts {
		if len(p.Mesh.Indices) > 0 {
			out = append(out, p)
		}
	}
	return out, nil
}

// tilesetOpenSides returns parts without the faces a piece has on the sides of its cell where the terrain carries on into the neighbouring cell. A kit modelled as closed blocks has them, and once pieces are turned and moved onto each other's quarters they would stand as walls across open ground; the sides the piece borders keep theirs, which are the cliffs.
func tilesetOpenSides(parts []scenemodel.Part, p tileset.Piece, half float64) []scenemodel.Part {
	const eps = 1e-4
	// outward normal and the coordinate along it, by side N, E, S, W.
	sides := [4]struct {
		axis int
		sign float64
	}{{2, -1}, {0, 1}, {2, 1}, {0, -1}}
	coord := func(v math3d.Vec3, axis int) float64 {
		if axis == 0 {
			return float64(v.X)
		}
		return float64(v.Z)
	}
	for i := range parts {
		m := parts[i].Mesh
		var kept []uint32
		for t := 0; t+2 < len(m.Indices); t += 3 {
			a, b, c := m.Positions[m.Indices[t]], m.Positions[m.Indices[t+1]], m.Positions[m.Indices[t+2]]
			n := b.Sub(a).Cross(c.Sub(a))
			open := false
			for d, sd := range sides {
				if p.Borders(d) {
					continue
				}
				on := sd.sign * half
				if math.Abs(coord(a, sd.axis)-on) < eps && math.Abs(coord(b, sd.axis)-on) < eps && math.Abs(coord(c, sd.axis)-on) < eps && coord(n, sd.axis)*sd.sign > 0 {
					open = true
					break
				}
			}
			if !open {
				kept = append(kept, m.Indices[t:t+3]...)
			}
		}
		parts[i].Mesh.Indices = kept
	}
	return parts
}

// renderTilesetTile builds one tile from its placements and renders it through cam under the studio rig every tile shares.
func (a *app) renderTilesetTile(kit *tilesetKit, ps []tileset.Placement, cellMetres float64, workDir string, c *common, cam *scene3d.Camera, preset string, studioRotate float64) (*image.RGBA, error) {
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("tile")
	_ = root.AddChild(n)
	d := &scenemodel.Drawable{Node: n, Object: "tile"}
	materials := map[[2]uint32]uint32{}
	for _, pl := range ps {
		parts, err := tilesetPlace(kit.parts[pl.Piece], pl, cellMetres)
		if err != nil {
			return nil, err
		}
		for _, p := range parts {
			key := [2]uint32{uint32(pl.Piece), p.MaterialID}
			id, ok := materials[key]
			if !ok {
				id = uint32(len(materials))
				materials[key] = id
			}
			p.MaterialID = id
			p.MeshID = uint32(len(d.Parts))
			d.Parts = append(d.Parts, p)
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, c.size.W, c.size.H))
	if len(d.Parts) == 0 {
		return img, nil
	}
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{d}, Meshes: len(d.Parts), Materials: len(materials)}
	b.Layers = map[string]*scene3d.Node{"main": root}
	b.Objects = map[string]*scene3d.Node{"tile": n}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		return nil, err
	}
	// The scene loader checks a model file on disk, so the tile goes through a file in the run's work directory.
	path := filepath.Join(workDir, "tile.glb")
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		return nil, err
	}
	sc, ds, _, err := loadBakeInput(path)
	if err != nil {
		return nil, err
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return nil, fmt.Errorf("the composed tile did not load: %v", ds)
	}
	scenecore7.ApplyStudioLightingWith(sc.Built, scenecore3.StudioOptions{Preset: preset, RotateDeg: studioRotate})
	opts := c.renderOptions()
	opts.Shading = rendercore.ShadingLit
	opts.Transparent = true
	sess, err := renderanime.NewSession(sc.Built, opts)
	if err != nil {
		return nil, err
	}
	wasUnpinned := c.pinned == nil
	c.pinDevice(sess.DeviceInfo())
	if wasUnpinned {
		a.warnDevice(*c.pinned)
	}
	raw, _, ferr := sess.Frame(cam)
	if closeErr := sess.Close(); closeErr != nil && ferr == nil {
		ferr = closeErr
	}
	if errors.Is(ferr, rendercore.ErrEmptyRender) {
		return img, nil
	}
	if ferr != nil {
		return nil, ferr
	}
	return raw, nil
}

// tilesetCamera is the orthographic camera every tile renders through: straight down with the cell filling the image, or 2:1 isometric from the south-east with the cell's floor diamond along the bottom of the image. It frames the whole kit's height so tall pieces are not cut by the near or far plane.
func tilesetCamera(kit *tilesetKit, iso bool, cellMetres float64, cell size) *scene3d.Camera {
	ext := kit.bounds.Max.Sub(kit.bounds.Min).Len() + float32(cellMetres)*2
	if !iso {
		pos := math3d.Vec3{Y: kit.bounds.Max.Y + ext}
		cam := scene3d.NewOrthographicCamera(pos, float32(cellMetres), 1, 0.01, pos.Y-kit.bounds.Min.Y+ext)
		cam.LookAt(math3d.Vec3{}, math3d.Vec3{Z: -1})
		return cam
	}
	elev := math.Pi / 6 // sin 30° = 1/2 squashes the square floor to a 2:1 diamond
	h := math.Cos(elev) / math.Sqrt2
	dir := math3d.Vec3{X: float32(h), Y: float32(math.Sin(elev)), Z: float32(h)}
	up := math3d.Vec3{Y: 1}.Sub(dir.Scale(dir.Y)).Norm()
	metresPerPixel := math.Sqrt2 * cellMetres / float64(cell.W)
	// The floor's centre sits a quarter of the width above the bottom of the cell, below the image's centre.
	target := up.Scale(float32((float64(cell.H)/2 - float64(cell.W)/4) * metresPerPixel))
	pos := target.Add(dir.Scale(ext))
	cam := scene3d.NewOrthographicCamera(pos, float32(float64(cell.H)*metresPerPixel), float32(cell.W)/float32(cell.H), 0.01, ext*2)
	cam.LookAt(target, math3d.Vec3{Y: 1})
	return cam
}

func tilesetTileDoc(l tileset.Layout, i, col, row int, t tileset.Tile, ps []tileset.Placement, img *image.RGBA) tilesetTile {
	var sides, corners, pieces []string
	for k := range 4 {
		if t.Sides[k] {
			sides = append(sides, tileset.SideNames[k])
		}
		if t.Corners[k] {
			corners = append(corners, tileset.CornerNames[k])
		}
	}
	for _, p := range ps {
		pieces = append(pieces, fmt.Sprintf("%s:%s@%d", tileset.CornerNames[p.Quadrant], p.Piece, p.Rot*90))
	}
	doc := tilesetTile{
		ID: i, Col: col, Row: row, Mask: t.Mask,
		Sides: strings.Join(sides, ","), Corners: strings.Join(corners, ","),
		WangID: tileset.WangID(l, t), Pieces: strings.Join(pieces, " "),
	}
	if img != nil {
		covered := 0
		for j := 3; j < len(img.Pix); j += 4 {
			if img.Pix[j] >= 128 {
				covered++
			}
		}
		doc.Coverage = math.Round(float64(covered)/float64(len(img.Pix)/4)*1e4) / 1e4
	}
	return doc
}

// tilesetImageRef is the sheet's path relative to the engine file that references it.
func tilesetImageRef(file, sheet string) (string, error) {
	fileAbs, err := filepath.Abs(file)
	if err != nil {
		return "", err
	}
	sheetAbs, err := filepath.Abs(sheet)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(filepath.Dir(fileAbs), sheetAbs)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

func writeTilesetFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return mediaexr.WriteFile(path, data)
}
