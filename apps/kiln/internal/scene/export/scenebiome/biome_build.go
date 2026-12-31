package scenebiome

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/landscape"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

// BiomeSkyFile is the panorama of a biome's sky beside its scene.
const BiomeSkyFile = "sky.hdr"

// biomeModel is an asset that is placed many times.
type biomeModel struct {
	file   string
	radius float64 // how far it reaches from its middle at scale 1
	kind   string  // of a rock
	size   float64
	foot   float64 // how far the foot of a tree reaches
	share  float64
	min    float64
	max    float64
}

// biomeBuilder makes one biome step by step.
type biomeBuilder struct {
	opts  BiomeOptions
	cfg   biomeConfig
	style *landscape.Style
	rng   *propkit.Rand
	res   BiomeResult

	n                          int // points along a side of the terrain
	trees, rocks, grass, props []biomeModel
	far                        []*scenemodel.Built
	eye, aim                   [3]float64
	taken                      []biomeTaken
	counts                     BiomeInstanceCounts
}

type biomeTaken struct{ x, z, r float64 }

func (b *biomeBuilder) add(o landscape.Object, category string) {
	b.res.Assets = append(b.res.Assets, BiomeAsset{Name: o.Name, Category: category, Scene: o.Scene, Vertices: o.Vertices, Triangles: o.Triangles})
}

func (b *biomeBuilder) addScene(name, category string, sc *sceneclothedit1.Scene, vertices, triangles int) {
	b.res.Assets = append(b.res.Assets, BiomeAsset{Name: name, Category: category, Scene: sc, Vertices: vertices, Triangles: triangles})
}

// ground height as the terrain's triangles have it.
func (b *biomeBuilder) height(x, z float64) float64 {
	if half := b.opts.Size / 2; math.Abs(x) > half || math.Abs(z) > half {
		return b.style.Land.Height(x, z)
	}
	y, _, _ := SampleTerrainHeight(b.res.Terrain, x, z)
	return y
}

func (b *biomeBuilder) scale() float64 { return b.opts.Size / DefaultBiomeSize }

func (b *biomeBuilder) terrainMesh() error {
	size, land := b.opts.Size, b.style.Land
	b.n = landscape.Clampi(int(math.Round(size/0.4))+1, 97, 257)
	top := land.Level(b.n)
	heights := image.NewGray16(image.Rect(0, 0, b.n, b.n))
	step := size / float64(b.n-1)
	for j := range b.n {
		for i := range b.n {
			y := land.Height(float64(i)*step-size/2, float64(j)*step-size/2)
			heights.SetGray16(i, j, color.Gray16{Y: uint16(math.Round(propkit.Clamp(y/top, 0, 1) * 65535))})
		}
	}
	terrain, err := sceneterraingen.BuildTerrain(sceneterraingen.TerrainOptions{
		Name: "terrain", Heightmap: heights, ResX: b.n, ResZ: b.n, SizeX: size, SizeZ: size, Height: top, Seed: b.opts.Seed,
		VertexColors: sceneterraingen.TerrainVertexColorsNone,
	})
	if err != nil {
		return err
	}
	b.res.Terrain = terrain
	b.addScene("terrain.glb", "terrain", terrain.Scene, terrain.Stats.Vertices, terrain.Stats.Triangles)

	k := b.scale()
	e, a := b.style.Eye, b.style.Aim
	b.eye, b.aim = [3]float64{e[0] * k, 0, e[2] * k}, [3]float64{a[0] * k, 0, a[2] * k}
	b.aim[1] = b.height(b.aim[0], b.aim[2])
	if land.HasWater {
		b.aim[1] = max(b.aim[1], land.Water)
	}
	b.aim[1] += a[1] * k
	// The camera stands clear of the ground just ahead of it too.
	for i := range 8 {
		t := float64(i) / 8 * 0.3
		b.eye[1] = max(b.eye[1], b.height(propkit.Mix(b.eye[0], b.aim[0], t), propkit.Mix(b.eye[2], b.aim[2], t))+e[1]*k*(1-0.9*t))
	}
	return nil
}

func (b *biomeBuilder) models() error {
	seed := b.opts.Seed
	for i, v := range b.cfg.trees {
		spec := v.spec
		spec.Seed = seed + 1000 + int64(i)*37
		sc, stats, err := landscape.Tree(spec)
		if err != nil {
			return fmt.Errorf("%s: %w", v.filename, err)
		}
		b.addScene(v.filename, "tree", sc, stats.BarkVertices+stats.LeafVertices, stats.BarkTriangles+stats.LeafTriangles)
		b.trees = append(b.trees, biomeModel{file: v.filename, radius: reach(stats.Bounds), size: spec.Height, foot: landscape.Foot(spec.Preset, spec.Height), share: v.share})
		if v.far {
			b.far = append(b.far, sc.Built)
		}
	}
	for i, v := range b.cfg.rocks {
		s := seed + 2000 + int64(i)*53
		style := v.style
		style.Name, style.Seed = strings.TrimSuffix(v.filename, ".glb"), s
		o, err := landscape.Rock(style)
		if err != nil {
			return err
		}
		b.add(o, "rock")
		b.rocks = append(b.rocks, biomeModel{file: v.filename, radius: style.Size, kind: style.Kind, size: style.Size, min: v.min, max: v.max})
	}
	for i, v := range b.cfg.grass {
		o, err := landscape.Clump(strings.TrimSuffix(v.filename, ".glb"), v.style, seed+3000+int64(i)*71)
		if err != nil {
			return err
		}
		b.add(o, "grass")
		b.grass = append(b.grass, biomeModel{file: v.filename, radius: 0.4})
	}
	for i, v := range b.cfg.props {
		sc, vertices, triangles, bounds, err := buildBiomeProp(v, seed+4000+int64(i)*89)
		if err != nil {
			return fmt.Errorf("%s: %w", v.filename, err)
		}
		if err := landscape.Masonry(sc.Built, seed+int64(i)); err != nil {
			return fmt.Errorf("%s: %w", v.filename, err)
		}
		b.addScene(v.filename, "prop", sc, vertices, triangles)
		b.props = append(b.props, biomeModel{file: v.filename, radius: reach(bounds), size: bounds.Max[1]})
	}
	return nil
}

func buildBiomeProp(v biomePropVariant, seed int64) (*sceneclothedit1.Scene, int, int, scenecore4.Box, error) {
	if v.archSpec != nil {
		sc, stats, err := sceneprop.BuildArchPiece(*v.archSpec)
		return sc, stats.Vertices, stats.Triangles, stats.Bounds, err
	}
	spec := *v.propSpec
	spec.Seed = seed
	sc, stats, err := sceneprop.BuildProp(spec)
	return sc, stats.Vertices, stats.Triangles, stats.Bounds, err
}

// reach is how far bounds go from the origin across the ground.
func reach(b scenecore4.Box) float64 {
	return max(-b.Min[0], b.Max[0], -b.Min[2], b.Max[2])
}

// seen reports whether a thing of a radius r at a point shows in the picture of the vista camera.
func (b *biomeBuilder) seen(x, z, r float64) bool {
	fx, fz := b.aim[0]-b.eye[0], b.aim[2]-b.eye[2]
	l := math.Hypot(fx, fz)
	fx, fz = fx/l, fz/l
	dx, dz := x-b.eye[0], z-b.eye[2]
	ahead, aside := dx*fx+dz*fz, math.Abs(dx*fz-dz*fx)
	// The bottom edge of the picture cuts the ground a little way in front of the camera.
	down := math.Atan2(b.eye[1]-b.aim[1], l) + 23*math.Pi/180
	near := (b.eye[1] - b.height(x, z)) / math.Tan(down)
	return ahead > near && aside < 0.8*ahead+0.6*r
}

// person is where someone stands at the front of the level.
func (b *biomeBuilder) person() (x, z float64) {
	return (b.style.Eye[0] + 1.5) * b.scale(), 25 * b.scale()
}

// blocks reports whether a crown of a radius r at a point would hide what a camera looks at. It may reach into a side of the picture.
func (b *biomeBuilder) blocks(x, z, r float64) bool {
	k := b.scale()
	dx, dz := math.Abs(x-b.eye[0]), b.eye[2]-z
	if dz < 24*k && dx < 0.42*dz+0.75*r {
		return true
	}
	px, pz := b.person()
	return math.Hypot(x-px, z-pz) < r+3*k || z < pz && pz-z < 14*k && math.Abs(x-px) < 0.42*(pz-z)+0.75*r
}

func (b *biomeBuilder) free(x, z, r float64) bool {
	for _, t := range b.taken {
		if math.Hypot(t.x-x, t.z-z) < t.r+r {
			return false
		}
	}
	return true
}

func (b *biomeBuilder) put(category string, m biomeModel, rest landscape.Rest, scale, slope float64) {
	n := &b.counts.Trees
	switch category {
	case "rock":
		n = &b.counts.Rocks
	case "grass":
		n = &b.counts.Grass
	case "prop":
		n = &b.counts.Props
	}
	*n++
	b.counts.Total++
	p := BiomePlacement{ID: fmt.Sprintf("%s_%03d", category, *n), Category: category, Model: m.file, Scale: scenescatter.Round6(scale), SlopeDeg: scenescatter.Round6(slope)}
	for k := range 3 {
		p.Position[k], p.Rotation[k] = scenescatter.Round6(rest.Position[k]), scenescatter.Round6(rest.Rotation[k])
	}
	b.res.Placements = append(b.res.Placements, p)
}

// open is how much a point lies in the middle of the picture, where the camera looks across the ground.
func (b *biomeBuilder) open(x, z float64) float64 {
	k := b.scale()
	return propkit.Smooth(1.15, 0.8, math.Hypot(x/(12*k), (z-12*k)/(26*k)))
}

func (b *biomeBuilder) target(count int) int {
	n := int(math.Round(float64(count) * b.scale() * b.scale() * b.opts.Density))
	return landscape.Clampi(n, 3, maxBiomeInstancesPerCategory)
}

// try draws a point where the rule lets something of a radius stand.
func (b *biomeBuilder) try(rule biomeRule, r float64) (x, z, slope float64, ok bool) {
	half := b.opts.Size/2 - max(0.03*b.opts.Size, 0.8)
	x, z = b.rng.Off(half), b.rng.Off(half)
	luck := b.rng.F()
	y, _, slope := SampleTerrainHeight(b.res.Terrain, x, z)
	if land := b.style.Land; land.HasWater && y < land.Water+rule.dry {
		return x, z, slope, false
	}
	return x, z, slope, slope <= rule.maxSlope && luck <= propkit.Mix(1, rule.open, b.open(x, z)) && b.seen(x, z, r)
}

func (b *biomeBuilder) place() error {
	b.placeRuins()
	b.placeTrees()
	b.placeRocks()
	b.placeGrass()
	b.res.Summary.Counts = b.counts
	return nil
}

func (b *biomeBuilder) placeTrees() {
	rule := b.cfg.treeRule
	for left, tries := b.target(rule.count), 0; left > 0 && tries < 60*b.target(rule.count)+400; tries++ {
		pick, scale, yaw := b.rng.F(), b.rng.In(rule.min, rule.max), b.rng.F()*2*math.Pi
		m := b.trees[len(b.trees)-1]
		for _, t := range b.trees {
			if pick < t.share {
				m = t
				break
			}
			pick -= t.share
		}
		x, z, slope, ok := b.try(rule, m.radius*scale)
		if !ok || !b.free(x, z, rule.spacing*scale/2) || b.blocks(x, z, m.radius*scale) {
			continue
		}
		b.put("tree", m, landscape.SetTree(b.height, m.foot*scale, x, z, yaw), scale, slope)
		b.taken = append(b.taken, biomeTaken{x, z, rule.spacing * scale / 2})
		b.style.Land.Shade(x, z, m.radius*scale*1.1)
		left--
	}
}

// placeRocks sets rocks in groups: a large one with smaller stones around its foot, as they lie where they broke off.
func (b *biomeBuilder) placeRocks() {
	rule := b.cfg.rockRule
	left := b.target(rule.count)
	set := func(m biomeModel, x, z, scale, yaw, slope float64) {
		rest := landscape.SetRock(b.height, m.kind, m.size*scale, x, z, yaw)
		if rest.Clear > 0 {
			return
		}
		b.put("rock", m, rest, scale, slope)
		b.taken = append(b.taken, biomeTaken{x, z, m.size * scale * 0.7})
		b.style.Land.Set(x, z, m.size*scale)
		left--
	}
	px, pz := b.person()
	b.taken = append(b.taken, biomeTaken{px, pz, 2.2})
	group := func(x, z, slope float64) {
		m := b.rocks[b.rng.N(len(b.rocks))]
		scale, yaw := b.rng.In(m.min, m.max), b.rng.F()*2*math.Pi
		set(m, x, z, scale, yaw, slope)
		around := b.rng.F() * 2 * math.Pi
		for range 1 + b.rng.N(4) {
			s := b.rocks[b.rng.N(len(b.rocks))]
			small, turn := scale*b.rng.In(0.25, 0.6), b.rng.F()*2*math.Pi
			around += b.rng.In(0.5, 1.6)
			d := m.size*scale*b.rng.In(0.85, 1.25) + s.size*small*0.8
			px, pz := x+d*math.Cos(around), z+d*math.Sin(around)
			half := b.opts.Size/2 - 0.5
			if left <= 0 || math.Abs(px) > half || math.Abs(pz) > half || !b.seen(px, pz, 0) || !b.free(px, pz, s.size*small*0.4) {
				continue
			}
			y, _, sl := SampleTerrainHeight(b.res.Terrain, px, pz)
			if land := b.style.Land; sl > rule.maxSlope || land.HasWater && y < land.Water+rule.dry {
				continue
			}
			set(s, px, pz, small, turn, sl)
		}
	}
	// Two groups stand in the foreground, on either side of what the camera looks at.
	k := b.scale()
	for _, at := range [][2]float64{{-8.5, 24}, {10.5, 19}} {
		x, z := at[0]*k+b.rng.Off(k), at[1]*k+b.rng.Off(k)
		y, _, slope := SampleTerrainHeight(b.res.Terrain, x, z)
		if land := b.style.Land; slope <= rule.maxSlope && b.seen(x, z, 0) && b.free(x, z, 1) && (!land.HasWater || y > land.Water+rule.dry) {
			group(x, z, slope)
		}
	}
	for tries := 0; left > 0 && tries < 60*b.target(rule.count)+400; tries++ {
		x, z, slope, ok := b.try(rule, 0)
		if ok && b.free(x, z, rule.spacing) {
			group(x, z, slope)
		}
	}
}

func (b *biomeBuilder) placeGrass() {
	rule := b.cfg.grassRule
	for left, tries := b.target(rule.count), 0; left > 0 && tries < 60*b.target(rule.count)+400; tries++ {
		m := b.grass[b.rng.N(len(b.grass))]
		scale, yaw := b.rng.In(rule.min, rule.max), b.rng.F()*2*math.Pi
		x, z, slope, ok := b.try(rule, 0)
		if !ok || !b.free(x, z, 0.3) {
			continue
		}
		_, normal, _ := SampleTerrainHeight(b.res.Terrain, x, z)
		up := propkit.Unit(propkit.Lerp(propkit.Vec{0, 1, 0}, normal, 0.7))
		rx, ry, rz := landscape.Euler(up, yaw)
		b.put("grass", m, landscape.Rest{Position: propkit.Vec{x, b.height(x, z), z}, Rotation: propkit.Vec{rx, ry, rz}}, scale, slope)
		b.taken = append(b.taken, biomeTaken{x, z, 0.3})
		left--
	}
}

// placeRuins lines the old road of the ruins with columns, some of them fallen, up to an arch, with two lanterns on the paving where it starts.
func (b *biomeBuilder) placeRuins() {
	if len(b.props) < 3 {
		return
	}
	k := b.scale()
	stand := func(m biomeModel, x, z, yaw, scale float64) {
		_, _, slope := SampleTerrainHeight(b.res.Terrain, x, z)
		b.put("prop", m, landscape.SetTree(b.height, m.radius*scale*0.8, x, z, yaw), scale, slope)
		b.taken = append(b.taken, biomeTaken{x, z, m.radius*scale + 0.5})
		b.style.Land.Set(x, z, m.radius*scale)
	}
	column, arch, lantern := b.props[0], b.props[1], b.props[2]
	size := propkit.Clamp(k, 0.5, 1.6)
	for i, z := range []float64{15, 8, 1, -6, -13} {
		for _, side := range []float64{-1, 1} {
			luck, yaw, tall := b.rng.F(), b.rng.F()*2*math.Pi, b.rng.In(0.85, 1.35)*size
			x := side * (5.4*k + b.rng.Off(0.15))
			at := z*k + b.rng.Off(0.2)
			if i > 0 && luck < 0.16 {
				// Only the ground remembers it.
				continue
			}
			stand(column, x, at, yaw, tall)
		}
	}
	stand(arch, 0, -19*k, 0, 1.9*size)
	for _, side := range []float64{-1, 1} {
		stand(lantern, side*2.3*max(k, 0.6), 13.5*k, side*0.3, size)
	}
	// The road itself stays clear.
	for z := -18.0; z <= 28; z += 2.5 {
		b.taken = append(b.taken, biomeTaken{0, z * k, 2.6 * k})
	}
}

// ground paints the ground, which needs to know what stands on it, and grows the plants.
func (b *biomeBuilder) ground() error {
	st, land, seed := b.style, b.style.Land, b.opts.Seed
	if err := st.PaintGround("terrain", b.res.Terrain.Scene.Built); err != nil {
		return err
	}
	b.res.Assets[0].Scene = b.res.Terrain.Scene
	back, err := land.Backdrop("backdrop", b.n)
	if err != nil {
		return err
	}
	b.add(back, "terrain")
	if land.HasWater {
		o, err := st.WaterMesh("water", b.n)
		if err != nil {
			return err
		}
		b.add(o, "water")
		b.res.Water = &sceneterraingen.WaterMeshResult{Scene: o.Scene, Stats: sceneterraingen.WaterMeshStats{
			Preset: "landscape", SizeX: b.opts.Size, SizeZ: b.opts.Size, Seed: seed, Vertices: o.Vertices, Triangles: o.Triangles, HasTangents: true,
		}}
	}
	more := math.Sqrt(b.scale())
	count := func(n int) int { return int(float64(n) * propkit.Clamp(more, 0.4, 2) * math.Sqrt(b.opts.Density)) }
	if n := count(b.cfg.cover); n > 0 {
		o, err := st.Meadow("meadow", n, count(b.cfg.stones), seed)
		if err != nil {
			return err
		}
		b.add(o, "grass")
	}
	if len(b.far) > 0 && b.cfg.woods > 0 {
		px, pz := b.person()
		over, middle := b.overview()
		st.Front, st.Views = 0.15*b.opts.Size, []landscape.View{{Eye: b.eye, Aim: b.aim}, {Eye: over, Aim: middle}, {Eye: propkit.Vec{px, b.height(px, pz) + 1.7, pz}, Aim: b.aim, Among: true}}
		o, err := st.Woods("woods", b.far, count(b.cfg.woods), seed)
		if err != nil {
			return err
		}
		if o.Triangles > 0 {
			b.add(o, "tree")
		}
	}
	sky, err := st.SkyHDR()
	if err != nil {
		return err
	}
	b.res.Sky = sky
	return nil
}

func (b *biomeBuilder) camera(id, name string, from, to [3]float64, current bool) sceneformat.ObjectDoc {
	pitch, yaw := LookAtEuler(from[0], from[1], from[2], to[0], to[1], to[2])
	fov, near, far := float32(50), float32(0.1), float32(b.opts.Size*16)
	return sceneformat.ObjectDoc{
		ID: id, Name: name, X: RoundF32Signed(from[0]), Y: RoundF32Signed(from[1]), PosZ: RoundF32Signed(from[2]), RotX: RoundF32Signed(pitch), RotY: RoundF32Signed(yaw),
		Camera: &sceneformat.Camera3DDoc{FOV: &fov, Near: &near, Far: &far, Current: current},
	}
}

// overview is where a camera sees the whole level from above, and what it looks at.
func (b *biomeBuilder) overview() (eye, aim [3]float64) {
	size, stats := b.opts.Size, b.res.Terrain.Stats
	spots := make([][3]float64, len(b.res.Placements))
	for i, p := range b.res.Placements {
		spots[i] = p.Position
	}
	aim = [3]float64{0, stats.MeanElevation, 0}
	eye, _ = StepBackToFit([3]float64{0.1 * size, stats.MaxElevation + 0.42*size, 0.72 * size}, aim, 50, spots, TerrainCorners(-size/2, size/2, stats.MaxElevation, -size/2, size/2))
	return eye, aim
}

func (b *biomeBuilder) scene() error {
	size, land, terrain := b.opts.Size, b.style.Land, b.res.Terrain
	top := terrain.Stats.MaxElevation
	over, middle := b.overview()
	// A person's view from the front of the level.
	px, pz := b.person()
	person := [3]float64{px, b.height(px, pz) + 1.7, pz}
	if land.HasWater {
		person[1] = max(person[1], land.Water+1.7)
	}

	still := func(id, name, group, file string) sceneformat.ObjectDoc {
		return sceneformat.ObjectDoc{ID: id, Name: name, Groups: []string{group}, Model: file}
	}
	objects := []sceneformat.ObjectDoc{
		b.camera("vista_cam", "Vista Camera", b.eye, b.aim, true),
		b.camera("overview_cam", "Overview Camera", over, middle, false),
		b.camera("person_cam", "Person Camera", person, [3]float64{b.aim[0], person[1] - 0.2, b.aim[2]}, false),
	}
	for _, a := range b.res.Assets {
		switch a.Name {
		case "terrain.glb":
			objects = append(objects, still("terrain", "Terrain", "terrain", a.Name))
		case "backdrop.glb":
			objects = append(objects, still("backdrop", "Backdrop", "terrain", a.Name))
		case "water.glb":
			o := still("water", "Water", "water", a.Name)
			o.Y = RoundF32Signed(land.Water)
			objects = append(objects, o)
		case "meadow.glb":
			objects = append(objects, still("meadow", "Meadow", "grass", a.Name))
		case "woods.glb":
			objects = append(objects, still("woods", "Woods", "tree", a.Name))
		}
	}
	for _, p := range b.res.Placements {
		s := RoundF32Signed(p.Scale)
		objects = append(objects, sceneformat.ObjectDoc{
			ID: p.ID, Groups: []string{p.Category}, Model: p.Model,
			X: RoundF32Signed(p.Position[0]), Y: RoundF32Signed(p.Position[1]), PosZ: RoundF32Signed(p.Position[2]),
			RotX: RoundF32Signed(p.Rotation[0]), RotY: RoundF32Signed(p.Rotation[1]), RotZ: RoundF32Signed(p.Rotation[2]),
			ScaleX: &s, ScaleY: &s, ScaleZ: &s,
		})
	}
	name := string(b.opts.Preset)
	doc := &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Name: strings.ToUpper(name[:1]) + name[1:] + " Biome", Layers: []sceneformat.LayerDoc{{Name: "main", Objects: objects}}}
	b.style.Light(doc, BiomeSkyFile)
	if err := sceneformat.Validate(doc); err != nil {
		return err
	}
	text, err := sceneformat.Encode(doc)
	if err != nil {
		return err
	}
	b.res.SceneDoc, b.res.SceneYAML = doc, text

	tallest := 4.0
	for _, t := range b.trees {
		tallest = max(tallest, t.size*1.3)
	}
	low := terrain.Stats.MinElevation
	sum := BiomeSummary{
		Biome: name, Seed: b.opts.Seed, Size: scenescatter.Round6(size), Density: scenescatter.Round6(b.opts.Density), Mood: b.cfg.mood,
		HasWater: land.HasWater, Counts: b.counts, SceneFile: "biome.scene.yaml",
	}
	if land.HasWater {
		w := scenescatter.Round6(land.Water)
		sum.WaterLevel, low = &w, min(low, w)
	}
	sum.Bounds = scenecore4.Box{
		Min: [3]float64{scenescatter.Round6(-size / 2), scenescatter.Round6(low), scenescatter.Round6(-size / 2)},
		Max: [3]float64{scenescatter.Round6(size / 2), scenescatter.Round6(top + tallest), scenescatter.Round6(size / 2)},
	}
	for _, a := range b.res.Assets {
		sum.Assets = append(sum.Assets, a.Name)
	}
	b.res.Summary = sum
	return nil
}
