package scenepagoda

import (
	"errors"
	"fmt"
	"math"
	"path"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/quakemap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MapObject is a scene object that stands for a .map entity: its properties, classname among them, as kiln import writes them under an object's properties.
type MapObject struct {
	ID         string
	Properties []MapProperty
}

// MapExportOptions control ExportMap.
type MapExportOptions struct {
	// Scale is the metres one map unit spans; 0 means DefaultMapScale.
	Scale float64
	// Objects are the scene objects that carry entity properties, in the order their entities are written. An object with classname worldspawn adds its properties to worldspawn; another that draws becomes a brush entity of its drawables, and one that draws nothing a point entity at its origin.
	Objects []MapObject
	// Decompose, when set, splits a mesh that is not one convex solid into the convex meshes it returns, each written as a brush; without it such a mesh is an error.
	Decompose func(tris []quakemap.Tri) ([][]quakemap.Tri, error)
}

// MapExportReport describes what ExportMap wrote and what it left out.
type MapExportReport struct {
	Entities      int `json:"entities"`
	BrushEntities int `json:"brushEntities"`
	PointEntities int `json:"pointEntities"`
	Brushes       int `json:"brushes"`
	Faces         int `json:"faces"`
	// Decomposed names the objects whose meshes Decompose split, and Pieces counts the brushes it made of them.
	Decomposed []string `json:"decomposed,omitempty"`
	Pieces     int      `json:"pieces,omitempty"`
	// Skipped lists what drew nothing a brush can hold, such as a flat plane.
	Skipped []MapDrop `json:"skipped,omitempty"`
}

// MapMeshError reports an object whose mesh no brush can hold.
type MapMeshError struct {
	Object string
	Err    error
}

func (e *MapMeshError) Error() string { return fmt.Sprintf("object %q: %v", e.Object, e.Err) }

func (e *MapMeshError) Unwrap() error { return e.Err }

// ExportMap writes the visible, enabled drawables of b as a Valve 220 .map TrenchBroom opens. Each drawable's triangles, in world space turned to Quake's Z-up axes in map units, split into the pieces that share corners, and each piece becomes the brush whose faces are its planes (quakemap.FitBrush): textured with its material's name, its texture axes fitted to its UVs at its base colour image's size, or DefaultMapTextureSize. A piece that is not convex, or not closed, is an error unless opts.Decompose splits it; a flat one is skipped. Drawables of an object opts.Objects gives a classname other than worldspawn go into that entity, all others into worldspawn, and objects that draw nothing become point entities with origin, and for those that are not lights angle, from their world transform.
func ExportMap(b *scenemodel.Built, opts MapExportOptions) ([]byte, MapExportReport, error) {
	var rep MapExportReport
	if b == nil {
		return nil, rep, errors.New("scene: nil built scene")
	}
	b = sceneuvsets.OneSet(b, false)
	mo, err := MapOptions{Scale: opts.Scale}.WithDefaults()
	if err != nil {
		return nil, rep, err
	}
	scale := mo.Scale
	world := quakemap.Entity{Props: []quakemap.KeyValue{{Key: "classname", Value: "worldspawn"}}}
	props := map[string][]MapProperty{}
	for _, o := range opts.Objects {
		props[o.ID] = o.Properties
	}
	classOf := func(id string) string {
		for _, p := range props[id] {
			if p.Key == "classname" {
				return p.Value
			}
		}
		return ""
	}
	for _, o := range opts.Objects {
		if classOf(o.ID) != "worldspawn" {
			continue
		}
		for _, p := range o.Properties {
			if _, ok := world.Get(p.Key); !ok {
				world.Props = append(world.Props, quakemap.KeyValue{Key: p.Key, Value: p.Value})
			}
		}
	}
	brushes := map[string][]quakemap.Brush{}
	draws := map[string]bool{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !d.Node.EffectiveVisible() || !d.Node.EffectiveEnabled() {
			continue
		}
		owner := d.Object
		if c := classOf(owner); c == "" || c == "worldspawn" {
			owner = ""
		}
		draws[d.Object] = true
		m := d.Node.WorldMatrix()
		var tris []quakemap.Tri
		for pi := range d.Parts {
			tris = append(tris, mapPartTris(&d.Parts[pi], m, scale)...)
		}
		if len(tris) == 0 {
			continue
		}
		for _, piece := range quakemap.Components(tris, 1e-3) {
			br, err := quakemap.FitBrush(piece)
			switch {
			case err == nil:
				brushes[owner] = append(brushes[owner], br)
			case errors.Is(err, quakemap.ErrNoVolume):
				rep.Skipped = append(rep.Skipped, MapDrop{Kind: "flat", Target: d.Object, Detail: "a mesh that encloses no volume makes no brush"})
			case opts.Decompose != nil:
				parts, derr := opts.Decompose(piece)
				if derr != nil {
					return nil, rep, &MapMeshError{d.Object, fmt.Errorf("%w, and decomposing it failed: %v", err, derr)}
				}
				for _, p := range parts {
					pb, perr := quakemap.FitBrush(p)
					if perr != nil {
						if errors.Is(perr, quakemap.ErrNoVolume) {
							continue
						}
						return nil, rep, &MapMeshError{d.Object, fmt.Errorf("a decomposed piece: %w", perr)}
					}
					brushes[owner] = append(brushes[owner], pb)
					rep.Pieces++
				}
				if len(rep.Decomposed) == 0 || rep.Decomposed[len(rep.Decomposed)-1] != d.Object {
					rep.Decomposed = append(rep.Decomposed, d.Object)
				}
			default:
				return nil, rep, &MapMeshError{d.Object, err}
			}
		}
	}
	world.Brushes = brushes[""]
	m := &quakemap.Map{Entities: []quakemap.Entity{world}}
	for _, o := range opts.Objects {
		cls := classOf(o.ID)
		if cls == "" || cls == "worldspawn" {
			continue
		}
		e := quakemap.Entity{}
		for _, p := range o.Properties {
			e.Props = append(e.Props, quakemap.KeyValue{Key: p.Key, Value: p.Value})
		}
		if draws[o.ID] {
			e.Brushes = brushes[o.ID]
			if len(e.Brushes) == 0 {
				continue
			}
			rep.BrushEntities++
		} else {
			node := b.Objects[o.ID]
			if node == nil {
				continue
			}
			if !node.EffectiveVisible() || !node.EffectiveEnabled() {
				continue
			}
			wt := node.WorldTransform()
			q := SceneToMap([3]float64{float64(wt.Pos.X), float64(wt.Pos.Y), float64(wt.Pos.Z)}, scale)
			e.Set("origin", quakemap.Num(quakemap.Snap(q[0]))+" "+quakemap.Num(quakemap.Snap(q[1]))+" "+quakemap.Num(quakemap.Snap(q[2])))
			if quakemap.PointKind(cls) != quakemap.KindLight {
				setMapAngle(&e, wt.Rot)
			}
			rep.PointEntities++
		}
		m.Entities = append(m.Entities, e)
	}
	rep.Entities = len(m.Entities)
	for _, e := range m.Entities {
		rep.Brushes += len(e.Brushes)
		for _, br := range e.Brushes {
			rep.Faces += len(br.Faces)
		}
	}
	return quakemap.Write(m), rep, nil
}

// setMapAngle writes the yaw a marker's rotation turns its +Z to (MapYaw) into its angle, or the yaw of its angles, leaving a value that already says the same.
func setMapAngle(e *quakemap.Entity, rot math3d.Quat) {
	f := rot.RotateVec3(math3d.Vec3{Z: 1})
	if math.Hypot(float64(f.X), float64(f.Z)) < 1e-6 {
		return
	}
	yaw := math.Atan2(float64(f.X), float64(f.Z))*180/math.Pi - 90
	same := func(a float64) bool {
		d := math.Mod(math.Abs(a-yaw), 360)
		return d < 1e-3 || 360-d < 1e-3
	}
	yaw = math.Mod(math.Round(yaw*1e4)/1e4+360, 360)
	if s, ok := e.Get("angles"); ok {
		if a, ok := e.Vector("angles"); ok && same(a[1]) {
			return
		}
		f := strings.Fields(s)
		for len(f) < 3 {
			f = append(f, "0")
		}
		f[1] = quakemap.Num(yaw)
		e.Set("angles", strings.Join(f, " "))
		return
	}
	a, ok := e.Number("angle")
	if ok && (same(a) || a == -1 || a == -2) {
		return
	}
	if !ok && same(0) {
		return
	}
	e.Set("angle", quakemap.Num(yaw))
}

// mapPartTris returns the triangles of part p, placed by the world matrix m, in map units and axes.
func mapPartTris(p *scenemodel.Part, m math3d.Mat4, scale float64) []quakemap.Tri {
	mesh := &p.Mesh
	tex := mapTextureName(p)
	w, h := DefaultMapTextureSize, DefaultMapTextureSize
	if t := p.Material.BaseColorTexture; t != nil && t.Image != nil && !t.Image.Bounds().Empty() {
		w, h = t.Image.Bounds().Dx(), t.Image.Bounds().Dy()
	}
	hasUV := len(mesh.UVs) == len(mesh.Positions)
	idx := mesh.Indices
	if len(idx) == 0 {
		idx = make([]uint32, len(mesh.Positions))
		for i := range idx {
			idx[i] = uint32(i)
		}
	}
	// A transform that mirrors turns the triangles inside out.
	flip := m.Det() < 0
	out := make([]quakemap.Tri, 0, len(idx)/3)
	for i := 0; i+2 < len(idx); i += 3 {
		t := quakemap.Tri{Texture: tex, HasUV: hasUV}
		for k := range 3 {
			vi := idx[i+k]
			if int(vi) >= len(mesh.Positions) {
				return nil
			}
			wp := m.TransformPoint(mesh.Positions[vi])
			t.P[k] = SceneToMap([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, scale)
			if hasUV {
				uv := mesh.UVs[vi]
				t.Texel[k] = [2]float64{float64(uv.X) * float64(w), float64(uv.Y) * float64(h)}
			}
		}
		if flip {
			t.P[1], t.P[2] = t.P[2], t.P[1]
			t.Texel[1], t.Texel[2] = t.Texel[2], t.Texel[1]
		}
		out = append(out, t)
	}
	return out
}

// mapTextureName is the texture a part's faces name: its material's name, a material file's name without its directory and .material.yaml, or TrenchBroom's __TB_empty for an unnamed material; spaces become underscores, which a .map texture name cannot hold.
func mapTextureName(p *scenemodel.Part) string {
	name := p.Material.Name
	if name == "" {
		name = p.MaterialExportName()
		if strings.HasPrefix(name, "material_") {
			if _, err := strconv.Atoi(strings.TrimPrefix(name, "material_")); err == nil {
				return "__TB_empty"
			}
		}
		if strings.HasSuffix(name, ".yaml") {
			name = strings.TrimSuffix(strings.TrimSuffix(path.Base(name), ".yaml"), ".material")
		}
	}
	name = strings.Map(func(r rune) rune {
		if r <= ' ' || r == '"' {
			return '_'
		}
		return r
	}, name)
	if name == "" {
		return "__TB_empty"
	}
	return name
}
