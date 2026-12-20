package scenespline

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// FloorplanNSGo is a floorplan as an NSGo Game scene that keeps the level editable as CSG, the way a Godot CSG blockout is: each storey and the roof is a root combiner with a collider, holding a walls combiner (the facade and interior walls as box primitives, then the doorways and windows as subtract boxes), a slab combiner and a trim combiner (window frames, panes and sills, the entrance frame, the apron and the stair rail). The stairs and furniture, which are not boxes, are a model each storey draws from PropsFile.
type FloorplanNSGo struct {
	// Doc is the scene, written as <stem>.scene.yaml.
	Doc *sceneformat.SceneDoc
	// Materials are the material files the primitives name, by file name, <stem>.<material>.material.yaml.
	Materials map[string]*resource.Material
	// EmissiveMap names the white 1x1 PNG the lit windows' material reads as its emission map, empty when no window is lit.
	EmissiveMap string
	// PropsFile names the .glb with the stairs and furniture, one node <storey>_props per storey that has any, and Props is its content; both are empty when there are none.
	PropsFile string
	Props     *scenemodel.Built
	// Primitives counts the box primitives, and Openings the subtract boxes among them.
	Primitives int
	Openings   int
}

// fpPropPrefixes are the part name prefixes of the stairs and furniture, the parts FloorplanNSGo keeps in its props model.
var fpPropPrefixes = []string{"stairs_", "furniture_"}

// fpFloorSkin is the thickness of the floor or roof surface box on top of each slab, which takes the floor or roof material while the rest of the slab takes the ceiling's.
const fpFloorSkin = 0.02

// fpWindowRecess is how far a window's frame and pane sit back from the facade.
const fpWindowRecess = 0.12

// fpCut is how far an opening's subtract box reaches past the faces of the wall it cuts, so no face of the result is coplanar with one of the opening's.
const fpCut = 0.01

// BuildFloorplanNSGo is BuildFloorplan that also returns the floorplan as an NSGo Game CSG scene whose files are named after stem.
func BuildFloorplanNSGo(spec FloorplanSpec, stem string) (*sceneclothedit1.Scene, FloorplanStats, *FloorplanNSGo, error) {
	p, sc, stats, err := buildFloorplan(spec)
	if err != nil {
		return nil, FloorplanStats{}, nil, err
	}
	w := &fpCSGWriter{p: p, stem: stem, used: map[string]bool{}}
	out, err := w.scene(sc, stats)
	if err != nil {
		return nil, FloorplanStats{}, nil, err
	}
	return sc, stats, out, nil
}

type fpCSGWriter struct {
	p          *fpPlan
	stem       string
	used       map[string]bool
	prims, cut int
}

func (w *fpCSGWriter) materialFile(name string) string {
	return w.stem + "." + name + ".material.yaml"
}

// box is a union box primitive of material mat spanning [x0, x1] x [y0, y1] x [z0, z1].
func (w *fpCSGWriter) box(id, mat string, x0, x1, y0, y1, z0, z1 float64) sceneformat.ObjectDoc {
	w.prims++
	w.used[mat] = true
	return sceneformat.ObjectDoc{
		ID:       id,
		X:        float32((x0 + x1) / 2),
		Y:        float32((y0 + y1) / 2),
		PosZ:     float32((z0 + z1) / 2),
		Material: w.materialFile(mat),
		CSG:      &sceneformat.CSGDoc{Shape: "box", Size: [3]float32{float32(x1 - x0), float32(y1 - y0), float32(z1 - z0)}},
	}
}

// hole is a subtract box: the faces it cuts into the wall take material mat.
func (w *fpCSGWriter) hole(id, mat string, x0, x1, y0, y1, z0, z1 float64) sceneformat.ObjectDoc {
	o := w.box(id, mat, x0, x1, y0, y1, z0, z1)
	o.CSG.Op = "subtract"
	w.cut++
	return o
}

func (w *fpCSGWriter) slotBoxes(prefix string, boxes []slotBox, n *int, dst *[]sceneformat.ObjectDoc) {
	for _, b := range boxes {
		*n++
		*dst = append(*dst, w.box(fmt.Sprintf("%s%d", prefix, *n), b.slot, b.x0, b.x1, b.y0, b.y1, b.z0, b.z1))
	}
}

func fpCombiner(id string, children []sceneformat.ObjectDoc) sceneformat.ObjectDoc {
	return sceneformat.ObjectDoc{ID: id, CSG: &sceneformat.CSGDoc{}, Children: children}
}

// slab is a level's slab, the footprint less any stairwell, as a ceiling box under a floor or roof surface box.
func (w *fpCSGWriter) slab(prefix string, level int, top string) []sceneformat.ObjectDoc {
	p := w.p
	y := float64(level) * p.norm.floorHeight
	rects := p.wingRects()
	if p.core != nil && level > 0 && level < p.norm.floors {
		rects = fpRectsMinus(rects, []scenecore2.FpRect{p.core.well})
	}
	var out []sceneformat.ObjectDoc
	for i, r := range rects {
		out = append(out,
			w.box(fmt.Sprintf("%s_slab%d", prefix, i+1), "ceiling", r.X0, r.X1, y-fpSlab, y-fpFloorSkin, r.Z0, r.Z1),
			w.box(fmt.Sprintf("%s_%s%d", prefix, top, i+1), top, r.X0, r.X1, y-fpFloorSkin, y, r.Z0, r.Z1))
	}
	return out
}

// bands are the facade walls between y0 and y1, one box per footprint edge.
func (w *fpCSGWriter) bands(prefix string, y0, y1 float64) []sceneformat.ObjectDoc {
	var out []sceneformat.ObjectDoc
	for ei, e := range w.p.edges {
		b := w.p.edgeBand(e)
		out = append(out, w.box(fmt.Sprintf("%s_facade%d", prefix, ei+1), "facade", b.X0, b.X1, y0, y1, b.Z0, b.Z1))
	}
	return out
}

// edgeHole is a subtract box through the facade wall of edge e over [u0, u1] x [y0, y1].
func (w *fpCSGWriter) edgeHole(id string, e fpEdge, u0, u1, y0, y1 float64) sceneformat.ObjectDoc {
	b := w.p.edgeBand(e)
	if e.alongX {
		return w.hole(id, "facade", u0, u1, y0, y1, b.Z0-fpCut, b.Z1+fpCut)
	}
	return w.hole(id, "facade", b.X0-fpCut, b.X1+fpCut, y0, y1, u0, u1)
}

func (w *fpCSGWriter) storey(f int) sceneformat.ObjectDoc {
	p := w.p
	norm := p.norm
	fl := &p.floors[f]
	name := p.groupName(f)
	y := float64(f) * norm.floorHeight
	ceil := y + norm.floorHeight - fpSlab
	half := norm.wall / 2

	// The facade of a storey runs from the bottom of its slab to the bottom of the next, so each storey's slab is inside its own walls.
	walls := w.bands(name, y-fpSlab, ceil)
	for i, r := range fl.runs {
		walls = append(walls, w.box(fmt.Sprintf("%s_wall%d", name, i+1), "wall", r.X0, r.X1, y, ceil, r.Z0, r.Z1))
	}
	for _, di := range fl.doors {
		d := p.doors[di]
		id := fmt.Sprintf("door%d", di+1)
		if d.b < 0 {
			if e, ok := p.doorEdge(d); ok {
				walls = append(walls, w.edgeHole(id, e, d.u0, d.u1, -fpSlab-fpCut, norm.doorHeight))
			}
			continue
		}
		if d.alongX {
			walls = append(walls, w.hole(id, "wall", d.u0, d.u1, y-fpCut, y+norm.doorHeight, d.line-half-fpCut, d.line+half+fpCut))
		} else {
			walls = append(walls, w.hole(id, "wall", d.line-half-fpCut, d.line+half+fpCut, y-fpCut, y+norm.doorHeight, d.u0, d.u1))
		}
	}
	for i, win := range fl.windows {
		walls = append(walls, w.edgeHole(fmt.Sprintf("%s_window%d", name, i+1), p.edges[win.edge], win.u0, win.u1, win.y0, win.y1))
	}

	// The trim goes on after the openings are cut, so the frames and panes inside them stay.
	var trim []sceneformat.ObjectDoc
	n := 0
	for _, win := range fl.windows {
		e := p.edges[win.edge]
		w.slotBoxes(name+"_trim", wallWindowBoxes(fpEdgeFace(e), e.line-e.out*fpWindowRecess, (win.u0+win.u1)/2, win.y0, win.y1, win.u1-win.u0, fpWindowRecess, win.lit, true), &n, &trim)
	}
	if f == 0 && p.entrance >= 0 {
		d := p.doors[p.entrance]
		if e, ok := p.doorEdge(d); ok {
			w.slotBoxes(name+"_trim", p.entranceFrameBoxes(e, d), &n, &trim)
		}
		if !p.apron.Empty() {
			a := p.apron
			trim = append(trim, w.box(name+"_apron", "facade", a.X0, a.X1, -fpSlab, 0, a.Z0, a.Z1))
		}
	}
	if c := p.core; c != nil && f == norm.floors-1 {
		r := c.rail
		trim = append(trim, w.box(name+"_rail", "trim", r.X0, r.X1, y, y+1.0, r.Z0, r.Z1))
	}

	children := []sceneformat.ObjectDoc{fpCombiner(name+"_walls", walls), fpCombiner(name+"_slab", w.slab(name, f, "floor"))}
	if len(trim) > 0 {
		children = append(children, fpCombiner(name+"_trim", trim))
	}
	o := fpCombiner(name, children)
	o.CSG.Collision = true
	return o
}

func (w *fpCSGWriter) roof() sceneformat.ObjectDoc {
	p := w.p
	top := float64(p.norm.floors) * p.norm.floorHeight
	name := p.groupName(p.norm.floors)
	o := fpCombiner(name, []sceneformat.ObjectDoc{
		fpCombiner(name+"_parapet", w.bands(name, top-fpSlab, top+fpParapet)),
		fpCombiner(name+"_slab", w.slab(name, p.norm.floors, "roof")),
	})
	o.CSG.Collision = true
	return o
}

// doorEdge is the footprint edge whose wall the entrance d is in.
func (p *fpPlan) doorEdge(d fpDoor) (fpEdge, bool) {
	for _, e := range p.edges {
		if d.alongX == e.alongX && math.Abs(d.line-e.line) < 1e-6 && e.u0 <= d.u0+1e-6 && d.u1 <= e.u1+1e-6 {
			return e, true
		}
	}
	return fpEdge{}, false
}

// fpEdgeFace is the face index addWallWindow takes for a window in the wall of edge e.
func fpEdgeFace(e fpEdge) int {
	switch {
	case e.alongX && e.out > 0:
		return 0
	case e.alongX:
		return 1
	case e.out > 0:
		return 2
	}
	return 3
}

// fpProps returns the stairs and furniture of sc as their own model, one node per storey that has any.
func fpProps(sc *sceneclothedit1.Scene) (*scenemodel.Built, []string, error) {
	root := scene3d.NewNode("main")
	built := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	var names []string
	for _, d := range sc.Built.Drawables {
		var parts []scenemodel.Part
		for _, pt := range d.Parts {
			if slices.ContainsFunc(fpPropPrefixes, func(pre string) bool { return strings.HasPrefix(pt.Material.Name, pre) }) {
				parts = append(parts, pt)
			}
		}
		if len(parts) == 0 {
			continue
		}
		name := d.Object + "_props"
		node := scene3d.NewNode(name)
		if err := root.AddChild(node); err != nil {
			return nil, nil, err
		}
		built.Objects[name] = node
		built.Drawables = append(built.Drawables, &scenemodel.Drawable{Node: node, Object: name, Parts: parts})
		built.Meshes += len(parts)
		built.Materials += len(parts)
		names = append(names, name)
	}
	if len(names) == 0 {
		return nil, nil, nil
	}
	return built, names, nil
}

func (w *fpCSGWriter) scene(sc *sceneclothedit1.Scene, stats FloorplanStats) (*FloorplanNSGo, error) {
	p := w.p
	out := &FloorplanNSGo{Materials: map[string]*resource.Material{}}
	var building []sceneformat.ObjectDoc
	for f := range p.floors {
		building = append(building, w.storey(f))
	}
	building = append(building, w.roof())
	props, names, err := fpProps(sc)
	if err != nil {
		return nil, err
	}
	if props != nil {
		out.Props, out.PropsFile = props, w.stem+".props.glb"
		for _, name := range names {
			building = append(building, sceneformat.ObjectDoc{ID: name, Model: out.PropsFile, ModelNode: name})
		}
	}

	for _, m := range p.materials() {
		if !w.used[m.name] {
			continue
		}
		rough := m.roughness
		rm := &resource.Material{Header: resource.NewHeader(resource.KindMaterial), Name: m.name, BaseColor: m.color, Roughness: &rough, Metallic: m.metallic}
		if m.emissive > 0 {
			// A material file's emissive is a CSS colour, at most 1, and only an emission map has a strength, so the lit windows read a white 1x1 map at the strength the .glb gives them (resource.Material, pkg/resource/material.go:455 in NSGo Game v0.7.0; https://github.com/nsgo-dev/nsgo-game/issues/4249).
			strength := m.emissive
			out.EmissiveMap = w.stem + ".emissive.png"
			rm.Emissive = m.color
			rm.EmissiveMap = &resource.TextureMap{Texture: out.EmissiveMap, Strength: &strength}
		}
		if err := rm.Validate(); err != nil {
			return nil, fmt.Errorf("scene: floorplan material %s: %w", m.name, err)
		}
		out.Materials[w.materialFile(m.name)] = rm
	}
	out.Primitives, out.Openings = w.prims, w.cut

	objects := fpViewObjects(stats)
	objects = append(objects, sceneformat.ObjectDoc{ID: "floorplan_" + p.norm.style, Children: building})
	ambient := scenecore3.DefaultAssetAmbientIntensity
	out.Doc = &sceneformat.SceneDoc{
		Version:     sceneformat.CurrentVersion,
		Name:        w.stem,
		Environment: &sceneformat.EnvironmentDoc{Sky: &sceneformat.SkyDoc{Kind: scenecore3.DefaultAssetSkyKind}, AmbientIntensity: &ambient},
		Layers:      []sceneformat.LayerDoc{{Name: "main", Objects: objects}},
	}
	if err := sceneformat.Validate(out.Doc); err != nil {
		return nil, fmt.Errorf("scene: floorplan NSGo scene: %w", err)
	}
	return out, nil
}

// fpViewObjects are the camera and the key and fill lights kiln render gives the .glb, so the scene renders as the model does.
func fpViewObjects(stats FloorplanStats) []sceneformat.ObjectDoc {
	b := stats.Bounds
	var c, d [3]float64
	for a := range 3 {
		c[a] = (b.Min[a] + b.Max[a]) / 2
		d[a] = b.Max[a] - b.Min[a]
	}
	rad := math.Max(math.Sqrt(d[0]*d[0]+d[1]*d[1]+d[2]*d[2])*0.5, scenecore4.MinFrameRadius)
	dist := rad * 3.1
	dir := [3]float64{0.58, 0.42, 0.70}
	l := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
	pos := [3]float64{c[0] + dir[0]/l*dist, c[1] + dir[1]/l*dist, c[2] + dir[2]/l*dist}
	to := [3]float64{c[0] - pos[0], c[1] - pos[1], c[2] - pos[2]}
	fov := float32(40)
	key, fill := float32(2.4), float32(0.8)
	return []sceneformat.ObjectDoc{
		{
			ID: "cam", X: float32(pos[0]), Y: float32(pos[1]), PosZ: float32(pos[2]),
			RotX:   float32(math.Atan2(to[1], math.Hypot(to[0], to[2]))),
			RotY:   float32(math.Atan2(-to[0], -to[2])),
			Camera: &sceneformat.Camera3DDoc{FOV: &fov, Near: scenecore4.ImportCameraNear(dist), Current: true},
		},
		{ID: "key_light", Y: 6, RotX: -0.65, RotY: 0.6, Light: &sceneformat.LightDoc{Kind: sceneformat.LightDirectional, Color: "#fff4e6", Intensity: &key, Shadows: true}},
		{ID: "fill_light", Y: 4, RotX: -0.35, RotY: -0.85, Light: &sceneformat.LightDoc{Kind: sceneformat.LightDirectional, Color: "#c8dcff", Intensity: &fill}},
	}
}
