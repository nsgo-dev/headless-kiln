package interiormap

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// The baked room is roomSize metres wide and tall; its depth is depth times that. A furnished room this size reads right behind a window of any size, since the shader stretches it to the window.
const roomSize = 3.0

// Room kinds, picked per room from the seed.
const (
	KindLiving  = "living"
	KindBedroom = "bedroom"
	KindOffice  = "office"
)

var roomKinds = []string{KindLiving, KindBedroom, KindOffice}

var (
	wallPalette    = []string{"#d9cfbf", "#c9d3cf", "#e0d2b8", "#b9c4cf", "#d8c0b0", "#c7c0d2", "#e3dccd", "#a9b8a2"}
	floorPalette   = []string{"#7a5536", "#a07850", "#5d4636", "#8c8478", "#b49a74", "#4f4a46"}
	fabricPalette  = []string{"#8b2f3a", "#2f5e7a", "#c9a24a", "#5a7a46", "#d8d0c0", "#6a4a7a"}
	picturePalette = []string{"#3d6e8f", "#c26b3d", "#4f8a5b", "#a83f4a", "#d1b45a"}
)

// Room is one atlas column: a furnished box room every variant dresses and lights the same way.
type Room struct {
	Index int    `json:"index"`
	Kind  string `json:"kind"`
	Style string `json:"style"`
	Wall  string `json:"wall"`
	Floor string `json:"floor"`

	fabric, picture string
	furnitureSeed   int64
	bedX, deskX     float64
	occupantX       float64
	// bare leaves the room unfurnished, with plain walls, for tests that measure the projection.
	bare bool
	// backWall overrides the back wall colour when set.
	backWall string
}

// PlanRooms picks n rooms from seed: a kind, wall and floor colours and furniture for each, in furniture style.
func PlanRooms(n int, seed int64, style string) []Room {
	r := newRNG(seed, 1)
	kindOffset := r.intn(len(roomKinds))
	rooms := make([]Room, n)
	for i := range rooms {
		rooms[i] = Room{
			Index:         i,
			Kind:          roomKinds[(kindOffset+i)%len(roomKinds)],
			Style:         style,
			Wall:          wallPalette[r.intn(len(wallPalette))],
			Floor:         floorPalette[r.intn(len(floorPalette))],
			fabric:        fabricPalette[r.intn(len(fabricPalette))],
			picture:       picturePalette[r.intn(len(picturePalette))],
			furnitureSeed: int64(r.next() >> 33),
			bedX:          r.rangef(-0.35, 0.35),
			deskX:         r.rangef(-0.5, 0.5),
			occupantX:     r.rangef(-0.7, 0.7),
		}
	}
	return rooms
}

// meshB accumulates one material's triangles.
type meshB struct {
	pos, nrm []math3d.Vec3
	uv       []math3d.Vec2
	idx      []uint32
}

func v3(x, y, z float64) math3d.Vec3 { return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)} }

// quad adds p0..p3, counter-clockwise seen from the side n faces.
func (b *meshB) quad(p0, p1, p2, p3, n math3d.Vec3) {
	base := uint32(len(b.pos))
	b.pos = append(b.pos, p0, p1, p2, p3)
	b.nrm = append(b.nrm, n, n, n, n)
	b.uv = append(b.uv, math3d.Vec2{X: 0, Y: 1}, math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0, Y: 0})
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *meshB) box(x0, y0, z0, x1, y1, z1 float64) {
	b.quad(v3(x0, y0, z1), v3(x1, y0, z1), v3(x1, y1, z1), v3(x0, y1, z1), v3(0, 0, 1))
	b.quad(v3(x1, y0, z0), v3(x0, y0, z0), v3(x0, y1, z0), v3(x1, y1, z0), v3(0, 0, -1))
	b.quad(v3(x1, y0, z1), v3(x1, y0, z0), v3(x1, y1, z0), v3(x1, y1, z1), v3(1, 0, 0))
	b.quad(v3(x0, y0, z0), v3(x0, y0, z1), v3(x0, y1, z1), v3(x0, y1, z0), v3(-1, 0, 0))
	b.quad(v3(x0, y1, z1), v3(x1, y1, z1), v3(x1, y1, z0), v3(x0, y1, z0), v3(0, 1, 0))
	b.quad(v3(x0, y0, z0), v3(x1, y0, z0), v3(x1, y0, z1), v3(x0, y0, z1), v3(0, -1, 0))
}

// cylinder adds a capped vertical cylinder of radius r around (cx, cz) from y0 to y1.
func (b *meshB) cylinder(cx, cz, r, y0, y1 float64) {
	const seg = 10
	for i := range seg {
		a0 := 2 * math.Pi * float64(i) / seg
		a1 := 2 * math.Pi * float64(i+1) / seg
		s0, c0 := math.Sincos(a0)
		s1, c1 := math.Sincos(a1)
		p0 := v3(cx+r*s0, y0, cz+r*c0)
		p1 := v3(cx+r*s1, y0, cz+r*c1)
		n := v3(math.Sin((a0+a1)/2), 0, math.Cos((a0+a1)/2))
		b.quad(p0, p1, v3(cx+r*s1, y1, cz+r*c1), v3(cx+r*s0, y1, cz+r*c0), n)
		base := uint32(len(b.pos))
		b.pos = append(b.pos, v3(cx, y1, cz), v3(cx+r*s0, y1, cz+r*c0), v3(cx+r*s1, y1, cz+r*c1))
		b.nrm = append(b.nrm, v3(0, 1, 0), v3(0, 1, 0), v3(0, 1, 0))
		b.uv = append(b.uv, math3d.Vec2{}, math3d.Vec2{}, math3d.Vec2{})
		b.idx = append(b.idx, base, base+1, base+2)
	}
}

// sphere adds a UV sphere of radius r at c.
func (b *meshB) sphere(cx, cy, cz, r float64) {
	const rings, seg = 6, 10
	pt := func(i, j int) (math3d.Vec3, math3d.Vec3) {
		th := math.Pi * float64(i) / rings
		ph := 2 * math.Pi * float64(j) / seg
		n := v3(math.Sin(th)*math.Sin(ph), math.Cos(th), math.Sin(th)*math.Cos(ph))
		return v3(cx+r*float64(n.X), cy+r*float64(n.Y), cz+r*float64(n.Z)), n
	}
	for i := range rings {
		for j := range seg {
			base := uint32(len(b.pos))
			for _, ij := range [4][2]int{{i + 1, j}, {i + 1, j + 1}, {i, j + 1}, {i, j}} {
				p, n := pt(ij[0], ij[1])
				b.pos = append(b.pos, p)
				b.nrm = append(b.nrm, n)
				b.uv = append(b.uv, math3d.Vec2{})
			}
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

// roomBuilder collects the parts of one baked room.
type roomBuilder struct {
	built  *scenemodel.Built
	root   *scene3d.Node
	nextID uint32
	// d is the room's depth in metres.
	d float64
}

func (rb *roomBuilder) add(name string, node *scene3d.Node, parts []scenemodel.Part) error {
	if node == nil {
		node = scene3d.NewNode(name)
	}
	if err := rb.root.AddChild(node); err != nil {
		return err
	}
	for i := range parts {
		parts[i].MeshID = rb.nextID
		parts[i].MaterialID = rb.nextID
		rb.nextID++
	}
	rb.built.Objects[name] = node
	rb.built.Drawables = append(rb.built.Drawables, &scenemodel.Drawable{Node: node, Object: name, Parts: parts})
	rb.built.Meshes += len(parts)
	rb.built.Materials += len(parts)
	return nil
}

func (rb *roomBuilder) addMesh(name string, b *meshB, color [3]float32, roughness float32, emissive float32) error {
	if len(b.idx) == 0 {
		return nil
	}
	mat := scenemodel.Material{
		Name:      name,
		BaseColor: math3d.Vec4{X: color[0], Y: color[1], Z: color[2], W: 1},
		Roughness: roughness,
	}
	if emissive > 0 {
		mat.Emissive = math3d.Vec3{X: color[0] * emissive, Y: color[1] * emissive, Z: color[2] * emissive}
	}
	part := scenemodel.Part{Mesh: render3d.Mesh{Positions: b.pos, Normals: b.nrm, UVs: b.uv, Indices: b.idx}, Material: mat}
	return rb.add(name, nil, []scenemodel.Part{part})
}

// Anchors place a furniture piece: against the back wall facing the window, against a side wall facing across the room, or free-standing.
const (
	anchorBack = iota
	anchorLeft
	anchorRight
	anchorFree
)

// furniture builds piece and places it. along is the position along the wall it stands against (x for the back wall, depth for side walls), or the centre for anchorFree; yaw turns a free-standing piece. A piece deeper than maxDepth is scaled down to fit.
func (rb *roomBuilder) furniture(name, piece, style string, seed int64, anchor int, along, freeZ, yawDeg, maxDepth float64, lit bool) error {
	spec := sceneobject.FurnitureSpec{Piece: piece, Style: style, Scale: 1, Seed: seed}
	sc, st, err := sceneobject.BuildFurniture(spec)
	if err != nil {
		return err
	}
	depthAxis := 2
	if anchor == anchorFree && math.Mod(math.Abs(yawDeg), 180) == 90 {
		depthAxis = 0
	}
	if d := st.Bounds.Max[depthAxis] - st.Bounds.Min[depthAxis]; maxDepth > 0 && d > maxDepth {
		spec.Scale = math.Max(0.3, maxDepth/d)
		if sc, st, err = sceneobject.BuildFurniture(spec); err != nil {
			return err
		}
	}
	mn, mx := st.Bounds.Min, st.Bounds.Max
	w := roomSize / 2
	const gap = 0.03
	var pos math3d.Vec3
	var yaw float64
	switch anchor {
	case anchorBack:
		pos = v3(along-(mn[0]+mx[0])/2, 0, -rb.d+gap-mn[2])
	case anchorLeft:
		yaw = 90
		pos = v3(-w+gap-mn[2], 0, along+(mn[0]+mx[0])/2)
	case anchorRight:
		yaw = -90
		pos = v3(w-gap+mn[2], 0, along-(mn[0]+mx[0])/2)
	default:
		yaw = yawDeg
		s, c := math.Sincos(yaw * math.Pi / 180)
		cx, cz := (mn[0]+mx[0])/2, (mn[2]+mx[2])/2
		pos = v3(along-(cx*c+cz*s), 0, freeZ-(-cx*s+cz*c))
	}
	node := scene3d.NewNode(name)
	node.SetPosition(pos)
	node.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(yaw*math.Pi/180)))
	var parts []scenemodel.Part
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			part := scenemodel.Part{Mesh: p.Mesh, Material: p.Material}
			if !lit {
				// A lamp is switched off with the room's lights.
				part.Material.Emissive = math3d.Vec3{}
			}
			parts = append(parts, part)
		}
	}
	return rb.add(name, node, parts)
}

// BuildRoom builds room dressed as v, depth times as deep as it is wide, with its open front in the plane z = 0 and the room behind it towards -Z. The lights and environment are in the returned scene.
func BuildRoom(room Room, v Variant, depth float64) (*scenemodel.Built, error) {
	w, h, d := roomSize/2, roomSize, roomSize*depth
	rb := &roomBuilder{
		built: &scenemodel.Built{Objects: map[string]*scene3d.Node{}},
		root:  scene3d.NewNode("room"),
		d:     d,
	}
	rb.built.Layers = map[string]*scene3d.Node{"main": rb.root}

	wall := srgb(room.Wall)
	back := wall
	if room.backWall != "" {
		back = srgb(room.backWall)
	}
	// The side walls reach a little past the window plane, so the image edge never shows a gap.
	const lip = 0.05
	var walls, backB, floor, ceiling meshB
	backB.quad(v3(-w, 0, -d), v3(w, 0, -d), v3(w, h, -d), v3(-w, h, -d), v3(0, 0, 1))
	walls.quad(v3(-w, 0, lip), v3(-w, 0, -d), v3(-w, h, -d), v3(-w, h, lip), v3(1, 0, 0))
	walls.quad(v3(w, 0, -d), v3(w, 0, lip), v3(w, h, lip), v3(w, h, -d), v3(-1, 0, 0))
	floor.quad(v3(-w, 0, lip), v3(w, 0, lip), v3(w, 0, -d), v3(-w, 0, -d), v3(0, 1, 0))
	ceiling.quad(v3(-w, h, -d), v3(w, h, -d), v3(w, h, lip), v3(-w, h, lip), v3(0, -1, 0))
	steps := []struct {
		name  string
		b     *meshB
		color [3]float32
		rough float32
	}{
		{"back_wall", &backB, back, 0.9},
		{"walls", &walls, wall, 0.9},
		{"floor", &floor, srgb(room.Floor), 0.6},
		{"ceiling", &ceiling, srgb("#ece8e0"), 0.95},
	}
	for _, s := range steps {
		if err := rb.addMesh(s.name, s.b, s.color, s.rough, 0); err != nil {
			return nil, err
		}
	}

	if !room.bare {
		if err := furnish(rb, room, d, v.Lit); err != nil {
			return nil, err
		}
		var fixture meshB
		fixture.box(-0.25, h-0.06, -d/2-0.25, 0.25, h, -d/2+0.25)
		glow := float32(0)
		if v.Lit {
			glow = 4
		}
		if err := rb.addMesh("ceiling_light", &fixture, srgb("#fff4e0"), 0.4, glow); err != nil {
			return nil, err
		}
	}
	if v.Curtains {
		var c meshB
		cw := roomSize * 0.17
		c.box(-w, 0.08, -0.14, -w+cw, h-0.14, -0.08)
		c.box(w-cw, 0.08, -0.14, w, h-0.14, -0.08)
		c.box(-w, h-0.14, -0.16, w, h-0.09, -0.11)
		if err := rb.addMesh("curtains", &c, srgb(room.fabric), 0.95, 0); err != nil {
			return nil, err
		}
	}
	if v.Blinds {
		var bl meshB
		for y := h - 0.08; y > h*0.45; y -= 0.09 {
			bl.box(-w, y-0.055, -0.07, w, y, -0.05)
		}
		if err := rb.addMesh("blinds", &bl, srgb("#e6dfcf"), 0.7, 0); err != nil {
			return nil, err
		}
	}
	if v.Occupied {
		var p meshB
		x, z := room.occupantX, -d*0.55
		p.cylinder(x-0.1, z, 0.085, 0, 0.88)
		p.cylinder(x+0.1, z, 0.085, 0, 0.88)
		p.cylinder(x, z, 0.21, 0.85, 1.45)
		p.cylinder(x-0.28, z, 0.06, 0.88, 1.42)
		p.cylinder(x+0.28, z, 0.06, 0.88, 1.42)
		p.sphere(x, 1.6, z, 0.12)
		if err := rb.addMesh("occupant", &p, srgb("#141414"), 0.9, 0); err != nil {
			return nil, err
		}
	}

	env, err := scenecore3.BuildEnvironment(nil)
	if err != nil {
		return nil, err
	}
	env.Present = true
	env.SkyKind = sceneformat.SkyColor
	env.SkyColor = math3d.Vec3{}
	if v.Lit {
		env.Ambient = render3d.AmbientLight{Color: math3d.Vec3{X: 1, Y: 0.95, Z: 0.88}, Intensity: 0.35}
		in := float32(9)
		k := float32(v.Kelvin)
		n := scene3d.NewNode("_ceiling_light")
		n.SetPosition(v3(0, h-0.35, -d/2))
		rb.built.Lights = []*scenemodel.Light{{
			Node:   n,
			Object: "_ceiling_light",
			Doc:    sceneformat.LightDoc{Kind: sceneformat.LightPoint, Intensity: &in, Temperature: &k},
		}}
	} else {
		env.Ambient = render3d.AmbientLight{Color: math3d.Vec3{X: 0.55, Y: 0.62, Z: 0.85}, Intensity: 0.12}
	}
	rb.built.Environment = env
	return rb.built, nil
}

// furnish places room's kind of furniture in a room d metres deep.
func furnish(rb *roomBuilder, room Room, d float64, lit bool) error {
	w := roomSize / 2
	seed := room.furnitureSeed
	style := room.Style
	type item struct {
		piece         string
		anchor        int
		along, freeZ  float64
		yaw, maxDepth float64
	}
	var items []item
	picture := false
	switch room.Kind {
	case KindLiving:
		picture = true
		items = []item{
			{sceneobject.FurniturePieceCouch, anchorBack, 0, 0, 0, d * 0.4},
			{sceneobject.FurniturePieceRug, anchorFree, 0, -d * 0.5, 0, d * 0.6},
			{sceneobject.FurniturePieceTable, anchorFree, 0, -d * 0.42, 0, d * 0.25},
			{sceneobject.FurniturePieceLamp, anchorBack, w - 0.3, 0, 0, d * 0.3},
			{sceneobject.FurniturePieceBookshelf, anchorLeft, -d * 0.55, 0, 0, w * 0.5},
		}
	case KindBedroom:
		items = []item{
			{sceneobject.FurniturePieceBed, anchorBack, room.bedX, 0, 0, d * 0.7},
			{sceneobject.FurniturePieceCabinet, anchorRight, -d * 0.3, 0, 0, w * 0.4},
			{sceneobject.FurniturePieceLamp, anchorBack, -w + 0.3, 0, 0, d * 0.3},
			{sceneobject.FurniturePieceRug, anchorFree, 0, -d * 0.35, 0, d * 0.5},
		}
	default:
		picture = true
		items = []item{
			{sceneobject.FurniturePieceDesk, anchorBack, room.deskX, 0, 0, d * 0.35},
			{sceneobject.FurniturePieceChair, anchorFree, room.deskX, -d + d*0.35 + 0.35, 180, d * 0.25},
			{sceneobject.FurniturePieceBookshelf, anchorRight, -d * 0.5, 0, 0, w * 0.5},
			{sceneobject.FurniturePieceCabinet, anchorLeft, -d * 0.35, 0, 0, w * 0.4},
		}
	}
	for i, it := range items {
		name := fmt.Sprintf("%s_%d", it.piece, i)
		if err := rb.furniture(name, it.piece, style, seed+int64(i), it.anchor, it.along, it.freeZ, it.yaw, it.maxDepth, lit); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	if picture {
		var frame, canvas meshB
		frame.box(-0.55, 1.55, -d+0.005, 0.55, 2.25, -d+0.035)
		canvas.box(-0.48, 1.62, -d+0.03, 0.48, 2.18, -d+0.045)
		if err := rb.addMesh("picture_frame", &frame, srgb("#2b2420"), 0.6, 0); err != nil {
			return err
		}
		if err := rb.addMesh("picture", &canvas, srgb(room.picture), 0.8, 0); err != nil {
			return err
		}
	}
	return nil
}

// roomCamera is the bake camera: a 90 degree square frustum from roomSize/2 in front of the opening, so the opening fills the image and the back wall, depth times roomSize further, fills the centred square BackWallRatio(depth) wide.
func roomCamera() *scene3d.Camera {
	f := roomSize / 2
	cam := scene3d.NewPerspectiveCamera(v3(0, roomSize/2, f), math.Pi/2, 1, 0.05, 100)
	cam.LookAt(v3(0, roomSize/2, -1), math3d.Vec3{Y: 1})
	return cam
}

// BackWallRatio is the share of a cell's width and height the back wall covers, centred, in an atlas baked at depth: 1 / (1 + 2 depth).
func BackWallRatio(depth float64) float64 { return 1 / (1 + 2*depth) }
