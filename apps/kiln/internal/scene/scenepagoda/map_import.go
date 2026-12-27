package scenepagoda

import (
	"bytes"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"math"
	"path"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/quakemap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DefaultMapScale is the metres one .map unit spans when MapOptions leaves it unset: 32 units to the metre, which stands Quake's 56-unit player 1.75 m tall and TrenchBroom's 16-unit grid at half a metre, as func_godot's default inverse scale of 32 does.
const DefaultMapScale = 1.0 / 32

// DefaultMapTextureSize is the width and height in texels of a .map texture without an image, which divides its texel coordinates into UVs: the size of most Quake textures.
const DefaultMapTextureSize = 64

// MapOptions control ReadMap; the zero value uses DefaultMapScale and no texture images.
type MapOptions struct {
	// Scale is the metres one map unit spans.
	Scale float64
	// Textures, when set, is the map's directory: a texture's image is read from textures/<name>.png, .jpg or .jpeg in it, as TrenchBroom's generic game configuration finds them, embedded in its material and its size used for the UVs.
	Textures fs.FS
}

// Check reports an option ReadMap refuses.
func (o MapOptions) Check() error {
	_, err := o.WithDefaults()
	return err
}

func (o MapOptions) WithDefaults() (MapOptions, error) {
	if o.Scale == 0 {
		o.Scale = DefaultMapScale
	}
	if math.IsNaN(o.Scale) || math.IsInf(o.Scale, 0) || o.Scale <= 0 {
		return o, fmt.Errorf("scene: map scale must be positive metres per unit, got %v", o.Scale)
	}
	return o, nil
}

// MapReport describes what ReadMap read from a .map file and what it left out.
type MapReport struct {
	// Format is valve220, standard or mixed, the face forms the file uses.
	Format        string  `json:"format"`
	Scale         float64 `json:"scale"`
	Entities      int     `json:"entities"`
	BrushEntities int     `json:"brushEntities"`
	Brushes       int     `json:"brushes"`
	Faces         int     `json:"faces"`
	Triangles     int     `json:"triangles"`
	Materials     int     `json:"materials"`
	Lights        int     `json:"lights"`
	// Size is the extent of the brushes in metres along X, Y (up) and Z.
	Size     [3]float64   `json:"size"`
	Textures []MapTexture `json:"textures,omitempty"`
	// Nodes are the brush entities, worldspawn first, each a node of the scene holding a child node per brush.
	Nodes []MapNode `json:"nodes,omitempty"`
	// Points are the point entities.
	Points  []MapPoint `json:"points,omitempty"`
	Dropped []MapDrop  `json:"dropped,omitempty"`
}

// MapTexture is one texture the map names, the material of its faces.
type MapTexture struct {
	Name string `json:"name"`
	// Width and Height divide its texel coordinates into UVs: its image's, or DefaultMapTextureSize.
	Width  int  `json:"width"`
	Height int  `json:"height"`
	Image  bool `json:"image,omitempty"`
}

// MapProperty is one entity key/value pair, in file order.
type MapProperty struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// MapNode is a brush entity: worldspawn or a brush entity such as func_door.
type MapNode struct {
	Name       string        `json:"name"`
	Classname  string        `json:"classname"`
	Line       int           `json:"line"`
	Brushes    int           `json:"brushes"`
	Properties []MapProperty `json:"properties"`
}

// MapPoint is a point entity placed in the scene's axes.
type MapPoint struct {
	Name      string `json:"name"`
	Classname string `json:"classname"`
	Line      int    `json:"line"`
	// Kind is spawn, respawn, pickup, objective, light or marker (quakemap.PointKind).
	Kind string `json:"kind"`
	// Position is in metres; Yaw (MapYaw) turns the marker about +Y so its +Z faces the entity's angle.
	Position   [3]float64    `json:"position"`
	Yaw        float64       `json:"yaw"`
	Light      *MapLight     `json:"light,omitempty"`
	Properties []MapProperty `json:"properties"`
}

// MapLight is a light entity as a scene light: RotX and RotY aim a spot or directional light's -Z as a scene object's rotX and rotY do.
type MapLight struct {
	Kind      string  `json:"kind"`
	Color     string  `json:"color"`
	Intensity float64 `json:"intensity"`
	// Range is in metres.
	Range     float64 `json:"range,omitempty"`
	RotX      float64 `json:"rotX,omitempty"`
	RotY      float64 `json:"rotY,omitempty"`
	InnerCone float64 `json:"innerCone,omitempty"`
	OuterCone float64 `json:"outerCone,omitempty"`
}

// MapDrop is one part of a .map the conversion left out.
type MapDrop struct {
	Kind   string `json:"kind"`
	Target string `json:"target,omitempty"`
	Line   int    `json:"line,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// MapToScene turns a point in map units and Quake's axes (X east, Y north, Z up) into glTF's metres (Y up, -Z north): (x, z, -y) times scale.
func MapToScene(p quakemap.Vec3, scale float64) [3]float64 {
	return [3]float64{p[0] * scale, p[2] * scale, -p[1] * scale}
}

// SceneToMap is MapToScene's inverse.
func SceneToMap(p [3]float64, scale float64) quakemap.Vec3 {
	return quakemap.Vec3{p[0] / scale, -p[2] / scale, p[1] / scale}
}

// MapYaw is the rotation about +Y, in radians, that turns a marker's +Z forward, as kiln spawns' markers face, to a Quake angle in degrees, within [-π, π].
func MapYaw(angle float64) float64 { return math.Remainder((angle+90)*math.Pi/180, 2*math.Pi) }

// ConvertMap converts a .map file to a GLB as ReadMap reads it, its lights written as KHR_lights_punctual lights. Point entities other than lights draw nothing and are not in the GLB; MapReport.Points places them.
func ConvertMap(data []byte, opts MapOptions) ([]byte, MapReport, error) {
	b, rep, err := ReadMap(data, opts)
	if err != nil {
		return nil, rep, err
	}
	var buf bytes.Buffer
	if err := scenemodel.ExportGLB(b, &buf, scenemodel.ExportOptions{Lights: true}); err != nil {
		return nil, rep, fmt.Errorf("scene: write the .map as GLB: %w", err)
	}
	return buf.Bytes(), rep, nil
}

// MapModelFS returns fsys with the .map file name converted, with the default MapOptions and the textures beside it, to a GLB served beside it under the returned name (name with .glb appended), so the scene loader reads it as any .glb; for any other file it returns fsys and name unchanged.
func MapModelFS(fsys fs.FS, name string) (fs.FS, string, *MapReport, error) {
	if !strings.EqualFold(path.Ext(name), ".map") {
		return fsys, name, nil, nil
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, "", nil, err
	}
	texFS := fsys
	if dir := path.Dir(name); dir != "." {
		if texFS, err = fs.Sub(fsys, dir); err != nil {
			return nil, "", nil, err
		}
	}
	glb, rep, err := ConvertMap(data, MapOptions{Textures: texFS})
	if err != nil {
		return nil, "", &rep, fmt.Errorf("%s: %w", name, err)
	}
	out := name + ".glb"
	return scenelod.ReplaceFS(fsys, map[string][]byte{out: glb}), out, &rep, nil
}

// ReadMap reads a Quake .map file, classic or Valve 220, into a built scene in glTF's frame: Quake's Z-up axes turned Y up, one unit opts.Scale metres.
//
// worldspawn and each other entity with brushes become a node named after their classname (made unique with _2, _3, ...), holding a child node per brush; each brush is its half-spaces intersected into convex faces, one quad or polygon each, drawn flat with one part per texture. Each texture is a material of its name shared by every face that names it: its image when opts.Textures has one, else a flat colour picked from the name, and translucent for the compilers' tool textures (clip, skip, hint, nodraw, trigger, origin and their kin). UVs are the texture projection of each face, Valve 220's axes or Quake's paraxial projection, divided by the texture's size, as TrenchBroom draws them. Point entities become nodes of their own, listed in MapReport.Points: lights carry scene lights, the others draw nothing. A brush whose planes enclose no volume, a Quake 3 patch or brush primitive is left out and reported.
func ReadMap(data []byte, opts MapOptions) (*scenemodel.Built, MapReport, error) {
	rep := MapReport{}
	opts, err := opts.WithDefaults()
	if err != nil {
		return nil, rep, err
	}
	rep.Scale = opts.Scale
	m, err := quakemap.Parse(data)
	if err != nil {
		return nil, rep, fmt.Errorf("scene: .map %w", err)
	}
	rep.Format = m.Format()
	rep.Entities = len(m.Entities)
	for _, s := range m.Skipped {
		rep.Dropped = append(rep.Dropped, MapDrop{Kind: s.Kind, Line: s.Line, Detail: "Quake 3 patches and brush primitives are not read"})
	}
	mb := &mapBuilder{opts: opts, rep: &rep, names: map[string]bool{}, textures: map[string]*mapTex{}, b: &scenemodel.Built{}}
	mb.root = scene3d.NewNode("main")
	mb.b.Layers = map[string]*scene3d.Node{"main": mb.root}
	mb.b.Objects = map[string]*scene3d.Node{}
	targets := map[string]quakemap.Vec3{}
	for i := range m.Entities {
		e := &m.Entities[i]
		if n, ok := e.Get("targetname"); ok {
			if o, ok := e.Vector("origin"); ok {
				if _, dup := targets[n]; !dup {
					targets[n] = o
				}
			}
		}
	}
	byName := func(n string) (quakemap.Vec3, bool) { o, ok := targets[n]; return o, ok }
	for i := range m.Entities {
		e := &m.Entities[i]
		if len(e.Brushes) > 0 || e.Classname() == "worldspawn" {
			if err := mb.brushEntity(e); err != nil {
				return nil, rep, err
			}
			continue
		}
		if err := mb.pointEntity(e, byName); err != nil {
			return nil, rep, err
		}
	}
	if rep.Triangles == 0 {
		return nil, rep, errors.New("scene: the .map holds no brush that encloses a volume")
	}
	for k := range 3 {
		rep.Size[k] = math.Round((mb.hi[k]-mb.lo[k])*1e6) / 1e6
	}
	mb.b.Materials = len(mb.order)
	for _, d := range mb.b.Drawables {
		mb.b.Meshes += len(d.Parts)
	}
	rep.Materials = len(mb.order)
	for _, n := range mb.order {
		t := mb.textures[n]
		rep.Textures = append(rep.Textures, MapTexture{Name: n, Width: t.w, Height: t.h, Image: t.img != nil})
	}
	return mb.b, rep, nil
}

type mapTex struct {
	id   uint32
	w, h int
	img  *scenemodel.Texture
	mat  scenemodel.Material
}

type mapBuilder struct {
	opts     MapOptions
	rep      *MapReport
	b        *scenemodel.Built
	root     *scene3d.Node
	names    map[string]bool
	textures map[string]*mapTex
	order    []string
	nextMesh uint32
	lo, hi   [3]float64
	placed   bool
}

// name returns a node name for classname, unique in the scene and fit for a scene object ID.
func (mb *mapBuilder) name(classname string) string {
	base := []byte(classname)
	for i, c := range base {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			base[i] = '_'
		}
	}
	if len(base) == 0 {
		base = []byte("entity")
	}
	n := string(base)
	for k := 2; mb.names[n]; k++ {
		n = fmt.Sprintf("%s_%d", base, k)
	}
	mb.names[n] = true
	return n
}

func mapProps(e *quakemap.Entity) []MapProperty {
	out := make([]MapProperty, len(e.Props))
	for i, kv := range e.Props {
		out[i] = MapProperty{kv.Key, kv.Value}
	}
	return out
}

func (mb *mapBuilder) brushEntity(e *quakemap.Entity) error {
	cls := e.Classname()
	// Point entities may be sockets; one of brushes is geometry.
	name := mb.name(scenecore8.PartNodeName(cls))
	node := scene3d.NewNode(name)
	if err := mb.root.AddChild(node); err != nil {
		return err
	}
	mb.b.Objects[name] = node
	rec := MapNode{Name: name, Classname: cls, Line: e.Line, Properties: mapProps(e)}
	if cls != "worldspawn" {
		mb.rep.BrushEntities++
	}
	for bi := range e.Brushes {
		br := &e.Brushes[bi]
		polys, err := br.Polygons()
		if err != nil {
			mb.rep.Dropped = append(mb.rep.Dropped, MapDrop{Kind: "brush", Target: name, Line: br.Line, Detail: err.Error()})
			continue
		}
		type partBuild struct {
			tex  *mapTex
			mesh render3d.Mesh
		}
		var parts []*partBuild
		byTex := map[string]*partBuild{}
		for _, poly := range polys {
			f := &br.Faces[poly.Face]
			pb := byTex[f.Texture]
			if pb == nil {
				pb = &partBuild{tex: mb.Texture(f.Texture)}
				byTex[f.Texture] = pb
				parts = append(parts, pb)
			}
			nq := MapToScene(poly.Plane.Normal, 1)
			normal := math3d.Vec3{X: float32(nq[0]), Y: float32(nq[1]), Z: float32(nq[2])}
			base := uint32(len(pb.mesh.Positions))
			for _, p := range poly.Points {
				q := MapToScene(p, mb.opts.Scale)
				mb.Grow(q)
				pb.mesh.Positions = append(pb.mesh.Positions, math3d.Vec3{X: float32(q[0]), Y: float32(q[1]), Z: float32(q[2])})
				pb.mesh.Normals = append(pb.mesh.Normals, normal)
				s, t := f.Texel(p)
				pb.mesh.UVs = append(pb.mesh.UVs, math3d.Vec2{X: float32(s / float64(pb.tex.w)), Y: float32(t / float64(pb.tex.h))})
			}
			// The corners run counterclockwise seen from outside, which the turn to Y up keeps, so a fan is front-facing in glTF.
			for k := 1; k+1 < len(poly.Points); k++ {
				pb.mesh.Indices = append(pb.mesh.Indices, base, base+uint32(k), base+uint32(k)+1)
			}
			mb.rep.Faces++
		}
		bn := scene3d.NewNode(fmt.Sprintf("%s_brush_%d", name, bi))
		if err := node.AddChild(bn); err != nil {
			return err
		}
		d := &scenemodel.Drawable{Node: bn, Object: name}
		for _, pb := range parts {
			mb.nextMesh++
			d.Parts = append(d.Parts, scenemodel.Part{Mesh: pb.mesh, MeshID: mb.nextMesh, Material: pb.tex.mat, MaterialID: pb.tex.id})
			mb.rep.Triangles += len(pb.mesh.Indices) / 3
		}
		mb.b.Drawables = append(mb.b.Drawables, d)
		mb.rep.Brushes++
		rec.Brushes++
	}
	mb.rep.Nodes = append(mb.rep.Nodes, rec)
	return nil
}

func (mb *mapBuilder) Grow(q [3]float64) {
	for k := range 3 {
		if !mb.placed || q[k] < mb.lo[k] {
			mb.lo[k] = q[k]
		}
		if !mb.placed || q[k] > mb.hi[k] {
			mb.hi[k] = q[k]
		}
	}
	mb.placed = true
}

func (mb *mapBuilder) pointEntity(e *quakemap.Entity, byName func(string) (quakemap.Vec3, bool)) error {
	cls := e.Classname()
	origin, ok := e.Vector("origin")
	if !ok {
		mb.rep.Dropped = append(mb.rep.Dropped, MapDrop{Kind: "entity", Target: cls, Line: e.Line, Detail: "a point entity without an origin is left out"})
		return nil
	}
	p := MapPoint{Name: mb.name(cls), Classname: cls, Line: e.Line, Kind: quakemap.PointKind(cls), Position: mapRound9(MapToScene(origin, mb.opts.Scale)), Yaw: math.Round(MapYaw(e.Yaw())*1e9) / 1e9, Properties: mapProps(e)}
	// Every point entity gets a node of its own: a marker turned by its yaw, a light aimed along its direction.
	rotX, rotY := 0.0, p.Yaw
	if p.Kind == quakemap.KindLight {
		l := e.LightOf(byName)
		ml := &MapLight{Kind: l.Kind, Color: hexColor(l.Color), Intensity: math.Round(l.Intensity*1e6) / 1e6}
		if l.Kind != "directional" {
			ml.Range = math.Round(l.Range*mb.opts.Scale*1e6) / 1e6
		}
		if l.Kind != "point" {
			d := MapToScene(l.Direction, 1)
			ml.RotX = math.Round(math.Asin(math.Max(-1, math.Min(1, d[1])))*1e9) / 1e9
			ml.RotY = math.Round(math.Atan2(-d[0], -d[2])*1e9) / 1e9
		}
		if l.Kind == "spot" {
			ml.InnerCone, ml.OuterCone = l.InnerCone, l.OuterCone
		}
		p.Light = ml
		rotX, rotY = ml.RotX, ml.RotY
	}
	node := scene3d.NewNode(p.Name)
	rot := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(rotY)).Mul(math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(rotX)))
	node.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: float32(p.Position[0]), Y: float32(p.Position[1]), Z: float32(p.Position[2])}, Rot: rot, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	if err := mb.root.AddChild(node); err != nil {
		return err
	}
	mb.b.Objects[p.Name] = node
	if p.Light != nil {
		mb.b.Lights = append(mb.b.Lights, &scenemodel.Light{Node: node, Object: p.Name, Doc: p.Light.Doc()})
		mb.rep.Lights++
	}
	mb.rep.Points = append(mb.rep.Points, p)
	return nil
}

// Doc is the scene light l describes.
func (l *MapLight) Doc() sceneformat.LightDoc {
	in := float32(l.Intensity)
	d := sceneformat.LightDoc{Kind: sceneformat.LightKind(l.Kind), Color: l.Color, Intensity: &in, Range: float32(l.Range)}
	if l.Kind == "spot" {
		outer := float32(l.OuterCone)
		d.InnerCone, d.OuterCone = float32(l.InnerCone), &outer
	}
	return d
}

func mapRound9(v [3]float64) [3]float64 {
	for i := range v {
		v[i] = math.Round(v[i]*1e9)/1e9 + 0
	}
	return v
}

// hexColor writes linear RGB as the sRGB #rrggbb a scene light's color takes.
func hexColor(c [3]float64) string {
	var b [3]int
	for i, v := range c {
		b[i] = int(math.Round(math.Max(0, math.Min(1, scenecore1.InternalLinearToSRGB(v))) * 255))
	}
	return fmt.Sprintf("#%02x%02x%02x", b[0], b[1], b[2])
}

// mapToolTextures are the textures the Quake, Half-Life and Quake 2 compilers turn into clipping, hints, triggers and origins instead of drawing.
var mapToolTextures = map[string]bool{
	"clip": true, "playerclip": true, "monsterclip": true, "botclip": true, "fullclip": true,
	"skip": true, "hint": true, "hintskip": true, "nodraw": true, "null": true,
	"origin": true, "trigger": true, "aaatrigger": true, "areaportal": true,
}

// MapToolTexture reports whether a texture is one of the compilers' tool textures, by its name after any directory.
func MapToolTexture(name string) bool {
	base := strings.ToLower(name[strings.LastIndexByte(name, '/')+1:])
	return mapToolTextures[base] || mapToolTextures[strings.TrimPrefix(base, "tool")] || mapToolTextures[strings.TrimPrefix(base, "tools")]
}

// texture returns the material of texture name, made on first use.
func (mb *mapBuilder) Texture(name string) *mapTex {
	if t := mb.textures[name]; t != nil {
		return t
	}
	t := &mapTex{id: uint32(len(mb.order) + 1), w: DefaultMapTextureSize, h: DefaultMapTextureSize}
	mat := scenemodel.Material{Name: name, BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.9, NormalScale: 1, OcclusionStrength: 1}
	if img := mb.textureImage(name); img != nil {
		t.w, t.h = img.Bounds().Dx(), img.Bounds().Dy()
		// Quake's textures are pixel art, drawn unfiltered as the engines draw them.
		t.img = &scenemodel.Texture{Name: name, Image: img, Sampler: render3d.SamplerNearestRepeat()}
		mat.BaseColorTexture = t.img
	} else {
		mat.BaseColor = mapNameColor(name)
	}
	if MapToolTexture(name) {
		mat.AlphaMode = render3d.AlphaBlend
		mat.BaseColor.W = 0.25
	}
	t.mat = mat
	mb.textures[name] = t
	mb.order = append(mb.order, name)
	return t
}

// textureImage reads textures/<name>.png, .jpg or .jpeg from opts.Textures, trying the name as written and in lower case, as Quake's WAD names are matched.
func (mb *mapBuilder) textureImage(name string) image.Image {
	if mb.opts.Textures == nil || name == "" {
		return nil
	}
	for _, n := range []string{name, strings.ToLower(name)} {
		for _, ext := range []string{".png", ".jpg", ".jpeg"} {
			p := "textures/" + n + ext
			if !fs.ValidPath(p) {
				continue
			}
			data, err := fs.ReadFile(mb.opts.Textures, p)
			if err != nil {
				continue
			}
			img, _, err := image.Decode(bytes.NewReader(data))
			if err != nil || img.Bounds().Empty() {
				continue
			}
			return img
		}
	}
	return nil
}

// mapNameColor is a muted linear colour picked from a texture's name, so faces of different textures read apart in a greybox.
func mapNameColor(name string) math3d.Vec4 {
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(name)))
	hue := float64(h.Sum32()%360) / 60
	s, v := 0.3, 0.8
	c := v * s
	x := c * (1 - math.Abs(math.Mod(hue, 2)-1))
	var r, g, b float64
	switch int(hue) {
	case 0:
		r, g = c, x
	case 1:
		r, g = x, c
	case 2:
		g, b = c, x
	case 3:
		g, b = x, c
	case 4:
		r, b = x, c
	default:
		r, b = c, x
	}
	m := v - c
	lin := func(u float64) float32 { return float32(scenecore1.SrgbToLinear(u + m)) }
	return math3d.Vec4{X: lin(r), Y: lin(g), Z: lin(b), W: 1}
}
