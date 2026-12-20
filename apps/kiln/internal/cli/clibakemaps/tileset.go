package clibakemaps

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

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

type TilesetMeta struct {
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

type TilesetResult struct {
	clicore.JSONResult
	Kit       string `json:"kit"`
	Output    string `json:"output,omitempty"`
	Metadata  string `json:"metadata,omitempty"`
	Godot     string `json:"godot,omitempty"`
	Tiled     string `json:"tiled,omitempty"`
	NSGo      string `json:"nsgo,omitempty"`
	PixelHash string `json:"pixelHash,omitempty"`
	Count     int    `json:"count"`
	TilesetMeta
	clicore.DeviceDoc
	GOARCH string `json:"goarch"`
}

// tilesetKit holds the base pieces' geometry with their files' transforms baked in, in kit space, and the box around all of them.
type TilesetKit struct {
	Parts  [4][]scenemodel.Part `json:"-" yaml:"-" xml:"-"`
	bounds math3d.AABB
}

// loadTilesetKit loads center, edge, outer and inner from dir, each from the first model file of that name.
func LoadTilesetKit(dir string, cellMetres float64) (*TilesetKit, []diag.Diagnostic, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, nil, err
	}
	if !info.IsDir() {
		return nil, nil, clicore.Usagef("tileset takes a kit directory holding center, edge, outer and inner pieces, got the file %s", dir)
	}
	kit := &TilesetKit{bounds: math3d.AABBEmpty()}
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
			return nil, nil, clicore.Usagef("%s has no %s piece: add %s.glb (or .gltf, .cad.yaml, .sculpt.yaml, .obj, .stl)", dir, p, p)
		}
		sc, pds, _, err := LoadBakeInput(path)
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
		kit.Parts[p] = tilesetOpenSides(bakeTilesetParts(sc.Built), p, cellMetres/2)
		if len(kit.Parts[p]) == 0 {
			return nil, ds, clicore.Usagef("%s draws no geometry", path)
		}
		for _, part := range kit.Parts[p] {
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
func TilesetPlace(parts []scenemodel.Part, pl tileset.Placement, cellMetres float64) ([]scenemodel.Part, error) {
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

// tilesetCamera is the orthographic camera every tile renders through: straight down with the cell filling the image, or 2:1 isometric from the south-east with the cell's floor diamond along the bottom of the image. It frames the whole kit's height so tall pieces are not cut by the near or far plane.
func TilesetCamera(kit *TilesetKit, iso bool, cellMetres float64, cell clicore.Size) *scene3d.Camera {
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

func TilesetTileDoc(l tileset.Layout, i, col, row int, t tileset.Tile, ps []tileset.Placement, img *image.RGBA) tilesetTile {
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
func TilesetImageRef(file, sheet string) (string, error) {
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

func WriteTilesetFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return mediaexr.WriteFile(path, data)
}
