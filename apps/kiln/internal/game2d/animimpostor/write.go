package animimpostor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/impostorshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

// Card meshes Write accepts.
const (
	MeshQuad  = scenevfx.BillboardModeQuad
	MeshCross = scenevfx.BillboardModeCross
	MeshNone  = "none"

	// MetadataFile, MeshFile, SceneFile and SpriteSheetFile are the names Write gives the JSON, the card, the NSGo Game scene and the -scene-sprites sheet in its directory.
	MetadataFile    = "impostor.json"
	MeshFile        = "impostor.glb"
	SceneFile       = "impostor.scene.yaml"
	SpriteSheetFile = "impostor.sprites.png"
)

// WriteOptions are the files Write adds to the atlases.
type WriteOptions struct {
	// Name names the card's node.
	Name string
	// Mesh is MeshQuad, MeshCross or MeshNone.
	Mesh        string
	AlphaCutoff float64
	// KTX2 also writes every page as a UASTC KTX2 texture.
	KTX2 bool
	// Scene writes an NSGo Game scene with one card per clip, side by side, drawn through the animated WGSL shader (ShaderDir) by the material file MaterialFile; each card's shaderParams pick its clip, and every card plays at the scene time (frame.time, pkg/render3d/frame.go:18). It needs a Mesh.
	Scene bool
	// SceneSprites writes the scene with sprite3d flipbooks instead: SpriteSheetFile holds every frame from each view direction (spriteViews), and each clip's sprite3d plays its range of frames from the direction the camera sees it from (sprite3d range and directions, pkg/sceneformat/format.go).
	SceneSprites bool
	// BlendViews blends the two nearest yaw views in the scene's shader.
	BlendViews bool
}

// Write writes r into dir: the atlas pages, the card mesh, the scene and impostor.json, recording their names in r.Meta. It returns every file written, impostor.json last.
func (r *Result) Write(dir string, wo WriteOptions) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	m := r.Meta
	var written []string
	put := func(name string, write func(path string) error) error {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := write(path); err != nil {
			return err
		}
		written = append(written, path)
		return nil
	}
	pageName := func(kind string, p int) string {
		if len(r.Albedo) == 1 {
			return kind
		}
		return fmt.Sprintf("%s_%d", kind, p)
	}
	m.Atlas.Albedo, m.Atlas.Normal, m.Atlas.Depth, m.Atlas.KTX2 = nil, nil, nil, nil
	for _, set := range []struct {
		kind     string
		pages    []*image.RGBA
		names    *[]string
		srgb     bool
		straight bool
	}{{"albedo", r.Albedo, &m.Atlas.Albedo, true, false}, {"normal", r.Normal, &m.Atlas.Normal, false, false}, {"depth", r.Depth, &m.Atlas.Depth, false, true}} {
		for p, page := range set.pages {
			var img image.Image = page
			if set.straight {
				img = mediatexdelight.StraightView(page)
			}
			name := pageName(set.kind, p) + ".png"
			if err := put(name, func(path string) error { return mediaexr.WritePNG(path, img) }); err != nil {
				return written, err
			}
			*set.names = append(*set.names, name)
			if wo.KTX2 {
				k := pageName(set.kind, p) + ".ktx2"
				data, err := mediacore.EncodeBasisKTX2(img, set.srgb, true)
				if err != nil {
					return written, fmt.Errorf("%s: %w", k, err)
				}
				if err := put(k, func(path string) error { return mediaexr.WriteFile(path, data) }); err != nil {
					return written, err
				}
				m.Atlas.KTX2 = append(m.Atlas.KTX2, k)
			}
		}
	}

	m.Mesh = ""
	if wo.Mesh != MeshNone {
		data, err := r.cardGLB(wo)
		if err != nil {
			return written, err
		}
		if err := put(MeshFile, func(path string) error { return mediaexr.WriteFile(path, data) }); err != nil {
			return written, err
		}
		m.Mesh = MeshFile
	}

	m.Scene = ""
	if wo.Scene && wo.SceneSprites {
		sheet, grid, err := r.spriteSheet()
		if err != nil {
			return written, err
		}
		if err := put(SpriteSheetFile, func(path string) error { return mediaexr.WritePNG(path, sheet) }); err != nil {
			return written, err
		}
		data := []byte(m.sceneYAML(grid))
		if err := put(SceneFile, func(path string) error { return mediaexr.WriteFile(path, data) }); err != nil {
			return written, err
		}
		m.Scene = SceneFile
	} else if wo.Scene {
		if m.Mesh == "" {
			return written, fmt.Errorf("animimpostor: the scene draws the card mesh, so it needs a Mesh")
		}
		files, err := impostorshader.GenerateAnim(impostorshader.TargetWGSL, r.ShaderParams(wo.AlphaCutoff, wo.BlendViews))
		if err != nil {
			return written, err
		}
		shader := ShaderDir + "/" + impostorshader.AnimWGSLFile
		if err := put(shader, func(path string) error { return mediaexr.WriteFile(path, files[0].Data) }); err != nil {
			return written, err
		}
		material := []byte(materialYAML(m, shader))
		if err := put(MaterialFile, func(path string) error { return mediaexr.WriteFile(path, material) }); err != nil {
			return written, err
		}
		data := []byte(m.cardSceneYAML())
		if err := put(SceneFile, func(path string) error { return mediaexr.WriteFile(path, data) }); err != nil {
			return written, err
		}
		m.Scene = SceneFile
	}

	if err := put(MetadataFile, func(path string) error {
		return mediaexr.WriteFileAtomic(path, func(w io.Writer) error { return EncodeMetadata(w, m) })
	}); err != nil {
		return written, err
	}
	return written, nil
}

// EncodeMetadata writes m as indented JSON.
func EncodeMetadata(w io.Writer, m *Metadata) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(m)
}

// cell returns a copy of view v's cell of frame g.
func (r *Result) cell(v, g int) *image.RGBA {
	m := r.Meta
	f, vw := m.Frames[g], m.Views[v]
	x := int(math.Round((f.UVOffset[0] + vw.UVOffset[0]) * float64(m.Atlas.Width)))
	y := int(math.Round((f.UVOffset[1] + vw.UVOffset[1]) * float64(m.Atlas.Height)))
	out := image.NewRGBA(image.Rect(0, 0, m.Cell.Width, m.Cell.Height))
	draw.Draw(out, out.Rect, r.Albedo[f.Page], image.Pt(x, y), draw.Src)
	return out
}

// nearestView returns the view whose direction is closest to dir.
func (m *Metadata) nearestView(dir math3d.Vec3) int {
	best, bestDot := 0, math.Inf(-1)
	for i, v := range m.Views {
		if d := v.Direction[0]*float64(dir.X) + v.Direction[1]*float64(dir.Y) + v.Direction[2]*float64(dir.Z); d > bestDot+1e-9 {
			best, bestDot = i, d
		}
	}
	return best
}

// cellUV returns view v's cell of frame 0 as [u0, v0, u1, v1].
func (m *Metadata) cellUV(v int) [4]float64 {
	f, vw := m.Frames[0], m.Views[v]
	u0, v0 := f.UVOffset[0]+vw.UVOffset[0], f.UVOffset[1]+vw.UVOffset[1]
	return [4]float64{u0, v0, u0 + m.Cell.UVScale[0], v0 + m.Cell.UVScale[1]}
}

// cardGLB builds the card: a quad facing +Z, or two crossed quads facing +Z and +X, with the pivot at the origin, showing the nearest views' first frame through an alpha-masked material on the first albedo page. A game shader replaces the texture coordinates with the view and frame it picks.
func (r *Result) cardGLB(wo WriteOptions) ([]byte, error) {
	m := r.Meta
	uvs := [][4]float64{m.cellUV(m.nearestView(math3d.Vec3{Z: 1}))}
	if wo.Mesh == MeshCross {
		uvs = append(uvs, m.cellUV(m.nearestView(math3d.Vec3{X: 1})))
	}
	name := wo.Name
	if name == "" {
		name = "impostor"
	}
	spec := scenevfx.BillboardSpec{
		Mode:        wo.Mesh,
		Name:        name,
		Center:      math3d.Vec3{X: float32((0.5 - m.Cell.Pivot[0]) * m.Cell.WorldWidth), Y: float32((m.Cell.Pivot[1] - 0.5) * m.Cell.WorldHeight)},
		Width:       m.Cell.WorldWidth,
		Height:      m.Cell.WorldHeight,
		UVRects:     uvs,
		Albedo:      r.Albedo[0],
		AlbedoName:  m.Atlas.Albedo[0],
		AlphaCutoff: wo.AlphaCutoff,
	}
	if len(r.Normal) > 0 {
		spec.Normal, spec.NormalName = r.Normal[0], m.Atlas.Normal[0]
	}
	sc, _, err := scenevfx.BuildBillboardMesh(spec)
	if err != nil {
		return nil, err
	}
	data, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
	return data, err
}

// spriteGrid is the layout of the -scene-sprites sheet: Dirs bands of rows, one per view direction counter-clockwise from the front, each holding every frame of every clip in reading order in Cols x Rows cells.
type spriteGrid struct {
	Cols, Rows, Dirs int
}

// spriteDirections is how many view directions the sprite sheet of a hemi or octa bake holds, from the views nearest the horizon.
const spriteDirections = 8

// spriteViews returns the views the sprite sheet holds, one per direction counter-clockwise from the front as sprite3d numbers them: a yaw bake's own views, or the hemi or octa views nearest spriteDirections horizontal directions.
func (m *Metadata) spriteViews() []int {
	n := len(m.Views)
	if m.Layout != LayoutYaw {
		n = spriteDirections
	}
	out := make([]int, n)
	for k := range out {
		s, c := math.Sincos(2 * math.Pi * float64(k) / float64(n))
		out[k] = m.nearestView(math3d.Vec3{X: float32(s), Z: float32(c)})
	}
	return out
}

// spriteSheet packs every frame of every clip from each of spriteViews into one sheet for sprite3d: a band of rows per direction, frames in reading order within it, the band about as wide as the sheet is tall.
func (r *Result) spriteSheet() (*image.RGBA, spriteGrid, error) {
	m := r.Meta
	views := m.spriteViews()
	total := len(m.Frames)
	cols := int(math.Round(math.Sqrt(float64(len(views)*total*m.Cell.Height) / float64(m.Cell.Width))))
	cols = min(max(cols, 1), total)
	rows := (total + cols - 1) / cols
	cols = (total + rows - 1) / rows
	g := spriteGrid{Cols: cols, Rows: rows, Dirs: len(views)}
	cells := make([]*image.RGBA, 0, cols*rows*len(views))
	for _, v := range views {
		for i := range cols * rows {
			if i < total {
				cells = append(cells, r.cell(v, i))
			} else {
				cells = append(cells, image.NewRGBA(image.Rect(0, 0, m.Cell.Width, m.Cell.Height)))
			}
		}
	}
	sheet, err := mediatexdelight.PackAtlasGrid(cells, cols, rows*len(views))
	return sheet, g, err
}

// sceneHead starts an NSGo Game scene of n clips side by side on the ground, with a camera framing them; place returns clip i's x.
func (m *Metadata) sceneHead(n int) (b *strings.Builder, place func(i int) float64) {
	w, h := m.Cell.WorldWidth, m.Cell.WorldHeight
	spacing := w * 1.1
	row := spacing * float64(n)
	dist := max(h, row/1.6) / (2 * math.Tan(17.5*math.Pi/180)) * 1.2
	b = &strings.Builder{}
	fmt.Fprintf(b, "version: 4\nname: Animated impostor\nenvironment:\n  sky:\n    kind: gradient\n  ambientIntensity: 0.6\nlayers:\n  - name: main\n    objects:\n")
	fmt.Fprintf(b, "      - id: cam\n        \"y\": %s\n        posZ: %s\n        camera:\n          fov: 35\n          current: true\n", num(h*0.5), num(dist))
	return b, func(i int) float64 { return (float64(i) - float64(n-1)/2) * spacing }
}

// sceneYAML returns an NSGo Game scene with one camera-turning sprite3d per clip, side by side on the ground, each playing its clip's range of SpriteSheetFile, laid out as g, from the view direction the camera sees it from.
func (m *Metadata) sceneYAML(g spriteGrid) string {
	b, place := m.sceneHead(len(m.Clips))
	for ci, c := range m.Clips {
		fmt.Fprintf(b, "      - id: %s\n        x: %s\n        \"y\": %s\n        sprite3d:\n          texture: %s\n          frames: [%d, %d]\n          range: [%d, %d]\n          fps: %s\n",
			clipObjectID(ci, c.Name), num(place(ci)), num((m.Cell.Pivot[1]-0.5)*m.Cell.WorldHeight), SpriteSheetFile, g.Cols, g.Rows*g.Dirs, c.FirstFrame, c.Frames, num(c.FPS))
		if !c.Loop {
			b.WriteString("          loop: false\n")
		}
		if g.Dirs > 1 {
			fmt.Fprintf(b, "          directions: %d\n", g.Dirs)
		}
		fmt.Fprintf(b, "          pixelSize: %s\n          billboard: axial\n", num(1/m.Cell.PixelsPerMetre))
	}
	return b.String()
}

// cardSceneYAML returns an NSGo Game scene with one card per clip, side by side on the ground with its pivot at the object's position, drawn with MaterialFile and playing its clip, which its shaderParams set, at the scene time.
func (m *Metadata) cardSceneYAML() string {
	b, place := m.sceneHead(len(m.Clips))
	for ci, c := range m.Clips {
		fmt.Fprintf(b, "      - id: %s\n        x: %s\n        model: %s\n        material: %s\n        shaderParams:\n          float:\n            %s: %d\n        castShadow: \"off\"\n        extraCullMargin: %s\n",
			clipObjectID(ci, c.Name), num(place(ci)), m.Mesh, MaterialFile, impostorshader.ParamClip, ci, num(2*m.Bounds.Radius))
	}
	return b.String()
}

// clipObjectID returns the scene object ID of clip ci named name.
func clipObjectID(ci int, name string) string { return fmt.Sprintf("clip%02d_%s", ci, safeName(name)) }

func num(v float64) string {
	return strconv.FormatFloat(round6(v), 'f', -1, 64)
}

// safeName keeps the letters, digits, '-' and '_' of a clip name for file names and object ids.
func safeName(s string) string {
	var b bytes.Buffer
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "clip"
	}
	return b.String()
}
