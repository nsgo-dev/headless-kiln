package scenespline

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/landscape"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
)

// EcosystemSkyFile is the panorama of an ecosystem's sky beside its scene.
const EcosystemSkyFile = "sky.hdr"

// ecosystemLand is the painted ground of a terrain and everything around it. Its coordinates start at the middle of the terrain.
type ecosystemLand struct {
	sampler *ecosystemTerrainSampler
	style   *landscape.Style
	cx, cz  float64
	closed  bool // whether the terrain reaches every edge of its bounds, so that land can go on from there
}

func newEcosystemLand(opts EcosystemOptions, s *ecosystemTerrainSampler) *ecosystemLand {
	e := &ecosystemLand{sampler: s, cx: (s.xMin + s.xMax) / 2, cz: (s.zMin + s.zMax) / 2}
	wide, deep := s.xMax-s.xMin, s.zMax-s.zMin
	exact := func(x, z float64) float64 {
		// A point on the very edge may just miss the last triangle.
		x, z = propkit.Clamp(x, -wide*0.49999, wide*0.49999), propkit.Clamp(z, -deep*0.49999, deep*0.49999)
		if y, _, _, ok := s.Sample(e.cx+x, e.cz+z); ok {
			return y
		}
		return math.NaN()
	}
	const n = 513
	grid := make([]float64, n*n)
	landscape.Rows(n, func(j int) {
		for i := range n {
			grid[j*n+i] = exact((float64(i)/(n-1)-0.5)*wide, (float64(j)/(n-1)-0.5)*deep)
		}
	})
	at := func(x, z float64) float64 {
		u, v := propkit.Clamp(x/wide+0.5, 0, 1)*(n-1), propkit.Clamp(z/deep+0.5, 0, 1)*(n-1)
		i, j := min(int(u), n-2), min(int(v), n-2)
		u, v = u-float64(i), v-float64(j)
		k := j*n + i
		return propkit.Mix(propkit.Mix(grid[k], grid[k+1], u), propkit.Mix(grid[k+n], grid[k+n+1], u), v)
	}
	holes := 0
	for i := range n {
		for _, k := range [4]int{i, (n-1)*n + i, i * n, i*n + n - 1} {
			if math.IsNaN(grid[k]) {
				holes++
			}
		}
	}
	e.closed = holes < n/50
	e.style = landscape.NewWild(string(opts.Preset), landscape.Terrain{SizeX: wide, SizeZ: deep, At: at, Water: opts.WaterLevel, HasWater: opts.HasWaterLevel}, opts.Seed)
	e.style.Land.Surface = exact
	return e
}

// height is the ground's height in the coordinates of the scene.
func (e *ecosystemLand) height(x, z float64) float64 {
	if y, _, _, ok := e.sampler.Sample(x, z); ok {
		return y
	}
	return e.style.Land.Height(x-e.cx, z-e.cz)
}

// ecosystemModels makes the four models an ecosystem places many times.
func ecosystemModels(cfg ecosystemPresetConfig, seed int64) ([]EcosystemAsset, error) {
	tree := func(name, layer string, spec scenevfx.TreeSpec, seed int64) (EcosystemAsset, error) {
		if spec.Preset == ecosystemPalm {
			o, err := landscape.Palm(name, spec.Height, spec.LeafColor, seed)
			return EcosystemAsset{Name: o.Name, Layer: layer, Scene: o.Scene, Vertices: o.Vertices, Triangles: o.Triangles}, err
		}
		spec.Seed = seed
		sc, stats, err := landscape.Tree(spec)
		return EcosystemAsset{Name: name + ".glb", Layer: layer, Scene: sc, Vertices: stats.BarkVertices + stats.LeafVertices, Triangles: stats.BarkTriangles + stats.LeafTriangles}, err
	}
	canopy, err := tree("canopy", EcosystemLayerCanopy, cfg.canopySpec, seed+101)
	if err != nil {
		return nil, err
	}
	var shrub EcosystemAsset
	switch {
	case cfg.shrubPlant.Kind != "":
		o, err := landscape.Clump("shrub", cfg.shrubPlant, seed+202)
		if err != nil {
			return nil, err
		}
		shrub = EcosystemAsset{Name: o.Name, Layer: EcosystemLayerShrub, Scene: o.Scene, Vertices: o.Vertices, Triangles: o.Triangles}
	case cfg.shrubTree.Preset != "":
		if shrub, err = tree("shrub", EcosystemLayerShrub, cfg.shrubTree, seed+202); err != nil {
			return nil, err
		}
	default:
		spec := cfg.shrubSpec
		spec.Seed = seed + 202
		sc, stats, err := BuildBush(spec)
		if err != nil {
			return nil, err
		}
		shrub = EcosystemAsset{Name: "shrub.glb", Layer: EcosystemLayerShrub, Scene: sc, Vertices: stats.Vertices, Triangles: stats.Triangles}
	}
	style := cfg.rock
	style.Name, style.Seed = "rock", seed+303
	rock, err := landscape.Rock(style)
	if err != nil {
		return nil, err
	}
	grass, err := landscape.Clump("grass", cfg.grass, seed+404)
	if err != nil {
		return nil, err
	}
	assets := []EcosystemAsset{
		canopy, shrub,
		{Name: rock.Name, Layer: EcosystemLayerRock, Scene: rock.Scene, Vertices: rock.Vertices, Triangles: rock.Triangles},
		{Name: grass.Name, Layer: EcosystemLayerGrass, Scene: grass.Scene, Vertices: grass.Vertices, Triangles: grass.Triangles},
	}
	for i := range assets {
		for _, d := range assets[i].Scene.Built.Drawables {
			assets[i].Parts += len(d.Parts)
		}
	}
	return assets, nil
}

// painted is the terrain with a ground of its own, or nil when it already has an image.
func (e *ecosystemLand) painted(terrain *sceneclothedit1.Scene) (*sceneclothedit1.Scene, error) {
	for _, d := range terrain.Built.Drawables {
		for _, p := range d.Parts {
			if p.Material.BaseColorTexture != nil {
				return nil, nil
			}
		}
	}
	built := *terrain.Built
	built.Drawables = make([]*scenemodel.Drawable, len(terrain.Built.Drawables))
	size := e.style.Land.Size
	for i, d := range terrain.Built.Drawables {
		c := *d
		c.Parts = append([]scenemodel.Part(nil), d.Parts...)
		world := math3d.Mat4Identity()
		if d.Node != nil {
			world = d.Node.WorldMatrix()
		}
		for k := range c.Parts {
			p := &c.Parts[k]
			p.VertexColors, p.Mesh.LinearColors = nil, nil
			p.Mesh.UVs = make([]math3d.Vec2, len(p.Mesh.Positions))
			for v, at := range p.Mesh.Positions {
				w := world.TransformPoint(at)
				p.Mesh.UVs[v] = math3d.Vec2{X: float32((float64(w.X)-e.cx)/size + 0.5), Y: float32((float64(w.Z)-e.cz)/size + 0.5)}
			}
			if err := sceneuvpack.RegeneratePartTangents(&p.Mesh); err != nil {
				return nil, fmt.Errorf("terrain: %w", err)
			}
		}
		built.Drawables[i] = &c
	}
	if err := e.style.PaintGround("terrain", &built); err != nil {
		return nil, err
	}
	return &sceneclothedit1.Scene{Path: terrain.Path, Built: &built, MaterialNames: terrain.MaterialNames}, nil
}

// surroundings makes the plants of the ground, the water, the land and woods around the terrain and the sky.
func (e *ecosystemLand) surroundings(opts EcosystemOptions, cfg ecosystemPresetConfig, canopy *sceneclothedit1.Scene) (extras []EcosystemAsset, sky []byte, err error) {
	add := func(o landscape.Object, layer string) {
		if o.Triangles > 0 {
			extras = append(extras, EcosystemAsset{Name: o.Name, Layer: layer, Scene: o.Scene, Vertices: o.Vertices, Triangles: o.Triangles, Parts: len(o.Scene.Built.Drawables[0].Parts)})
		}
	}
	st, land := e.style, e.style.Land
	const around = 129
	if e.closed {
		o, err := land.Backdrop("backdrop", around)
		if err != nil {
			return nil, nil, err
		}
		add(o, "terrain")
	}
	if land.HasWater {
		var o landscape.Object
		if e.closed {
			o, err = st.WaterMesh("water", around)
		} else {
			o, _, err = st.Sea("water", "water_far", around)
		}
		if err != nil {
			return nil, nil, err
		}
		add(o, "water")
	}
	area := math.Sqrt(e.sampler.eligibleArea) / 64
	count := func(n int) int { return int(float64(n) * propkit.Clamp(area, 0.2, 2.5) * math.Sqrt(opts.Density)) }
	meadow, err := st.Meadow("meadow", count(cfg.cover*8/5), count(cfg.stones), opts.Seed)
	if err != nil {
		return nil, nil, err
	}
	add(meadow, EcosystemLayerGrass)
	if e.closed && cfg.woods > 0 {
		woods, err := st.Woods("woods", []*scenemodel.Built{canopy.Built}, count(cfg.woods), opts.Seed)
		if err != nil {
			return nil, nil, err
		}
		add(woods, EcosystemLayerCanopy)
	}
	sky, err = st.SkyHDR()
	return extras, sky, err
}

// cameras are the vista camera over the front edge of the terrain, which sees all of it, the overview camera higher up, and a person's view from inside.
func (e *ecosystemLand) cameras(instances []EcosystemInstance) ([]sceneformat.ObjectDoc, float64) {
	s := e.sampler
	wide, deep := s.xMax-s.xMin, s.zMax-s.zMin
	target := [3]float64{e.cx, s.meanElev, e.cz}
	if land := e.style.Land; land.HasWater {
		target[1] = max(target[1], land.Water)
	}
	spots := make([][3]float64, len(instances))
	for i, inst := range instances {
		spots[i] = inst.Position
	}
	corners := scenebiome.TerrainCorners(s.xMin, s.xMax, s.yMax, s.zMin, s.zMax)
	const fov = 50.0
	fit := func(x, y, z float64) ([3]float64, float64) {
		eye, dist := scenebiome.StepBackToFit([3]float64{target[0] + x*wide, target[1] + y*math.Hypot(wide, deep), target[2] + z*deep}, target, fov, spots, corners)
		eye[1] = max(eye[1], e.height(eye[0], eye[2])+0.04*dist)
		return eye, dist
	}
	vista, dist := fit(0.12, 0.13, 0.62)
	over, _ := fit(-0.1, 0.42, 0.62)
	camera := func(id, name string, eye, at [3]float64, current bool) sceneformat.ObjectDoc {
		pitch, yaw := scenebiome.LookAtEuler(eye[0], eye[1], eye[2], at[0], at[1], at[2])
		f, near, far := float32(fov), float32(0.1), float32(math.Hypot(wide, deep)*16)
		r := scenebiome.RoundF32Signed
		return sceneformat.ObjectDoc{ID: id, Name: name, X: r(eye[0]), Y: r(eye[1]), PosZ: r(eye[2]), RotX: r(pitch), RotY: r(yaw),
			Camera: &sceneformat.Camera3DDoc{FOV: &f, Near: &near, Far: &far, Current: current}}
	}
	person := e.person(instances)
	e.style.Front = 0.1 * deep
	for i, eye := range [][3]float64{vista, over, person} {
		e.style.Views = append(e.style.Views, landscape.View{Eye: propkit.Vec{eye[0] - e.cx, eye[1], eye[2] - e.cz}, Aim: propkit.Vec{target[0] - e.cx, target[1], target[2] - e.cz}, Among: i == 2})
	}
	return []sceneformat.ObjectDoc{
		camera("vista_cam", "Vista Camera", vista, target, true),
		camera("overview_cam", "Overview Camera", over, target, false),
		camera("person_cam", "Person Camera", person, [3]float64{e.cx, propkit.Mix(person[1]-0.4, s.meanElev+1.5, 0.15), e.cz - 0.1*deep}, false),
	}, dist
}

// person is where someone stands near the front of the terrain with room around them.
func (e *ecosystemLand) person(instances []EcosystemInstance) [3]float64 {
	s := e.sampler
	best, at := math.Inf(-1), [3]float64{e.cx, s.yMax + 1.7, e.cz}
	for j := range 16 {
		for i := range 25 {
			x := e.cx + (float64(i)/24-0.5)*0.8*(s.xMax-s.xMin)
			z := e.cz + (0.05+0.4*float64(j)/15)*(s.zMax-s.zMin)
			y, _, slope, ok := s.Sample(x, z)
			if !ok || e.style.Land.HasWater && y < e.style.Land.Water+0.1 {
				continue
			}
			// Room around them, and a view that no crown closes.
			room, view := 6.0, 16.0
			fx, fz := e.cx-x, e.cz-0.1*(s.zMax-s.zMin)-z
			far := max(math.Hypot(fx, fz), 1e-6)
			fx, fz = fx/far, fz/far
			for _, inst := range instances {
				if inst.Layer == EcosystemLayerGrass {
					continue
				}
				dx, dz := inst.Position[0]-x, inst.Position[2]-z
				d, ahead := math.Hypot(dx, dz), dx*fx+dz*fz
				room = min(room, d)
				if ahead > 0 && math.Abs(dx*fz-dz*fx) < 1.6+0.2*ahead {
					view = min(view, d)
				}
			}
			for step := range 6 {
				d := 2 + 2*float64(step)
				if h, _, _, ok := s.Sample(x+fx*d, z+fz*d); ok && h > y+1.2 {
					view = min(view, d)
				}
			}
			if score := room + 0.7*view - 0.12*slope; score > best {
				best, at = score, [3]float64{x, y + 1.7, z}
			}
		}
	}
	return at
}

// scene puts the ecosystem together.
func (e *ecosystemLand) scene(opts EcosystemOptions, cameras []sceneformat.ObjectDoc, dist float64, instances []EcosystemInstance, extras []EcosystemAsset, title string) (*sceneformat.SceneDoc, error) {
	r := scenebiome.RoundF32Signed
	objects := cameras
	objects = append(objects, sceneformat.ObjectDoc{ID: "terrain", Name: "Terrain", Groups: []string{"terrain"}, Model: opts.TerrainFile})
	for _, x := range extras {
		name := x.Name[:len(x.Name)-len(".glb")]
		o := sceneformat.ObjectDoc{ID: name, Groups: []string{x.Layer}, Model: x.Name, X: r(e.cx), PosZ: r(e.cz)}
		if x.Layer == "water" {
			o.Y = r(opts.WaterLevel)
		}
		objects = append(objects, o)
	}
	for _, inst := range instances {
		sx, sy, sz := r(inst.Scale[0]), r(inst.Scale[1]), r(inst.Scale[2])
		objects = append(objects, sceneformat.ObjectDoc{
			ID: inst.ID, Groups: []string{inst.Layer}, Model: inst.Prototype,
			X: r(inst.Position[0]), Y: r(inst.Position[1]), PosZ: r(inst.Position[2]),
			RotX: r(inst.turn[0]), RotY: r(inst.turn[1]), RotZ: r(inst.turn[2]),
			ScaleX: &sx, ScaleY: &sy, ScaleZ: &sz,
		})
	}
	doc := &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Name: title, Layers: []sceneformat.LayerDoc{{Name: "main", Objects: objects}}}
	// The fog begins behind the terrain.
	k := e.style.Land.Size / 64
	e.style.FogStart = max(e.style.FogStart, 1.15*dist/k)
	e.style.FogEnd = max(e.style.FogEnd, 7*dist/k)
	e.style.Light(doc, EcosystemSkyFile)
	return doc, sceneformat.Validate(doc)
}
