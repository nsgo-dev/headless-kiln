package scenebiome

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/landscape"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
)

// islandRule limits where a category goes. Counts are for an island of the default radius at full density.
type islandRule struct {
	count    int
	minY     float64 // metres above the sea
	maxFrac  float64 // share of the island's height
	maxSlope float64 // degrees
	spacing  float64
	min, max float64 // scales
}

type islandTree struct {
	spec  scenevfx.TreeSpec // a preset of palm is a landscape.Palm
	share float64
}

type islandProfile struct {
	seabed    float64
	trees     []islandTree
	rocks     []landscape.RockStyle
	grass     []landscape.PlantStyle
	treeRule  islandRule
	rockRule  islandRule
	grassRule islandRule
	cover     int
	stones    int
}

const islandPalm = "palm"

func islandProfileFor(preset IslandPreset) islandProfile {
	tree := func(kind string, height float64, bark, leaf string, share float64) islandTree {
		return islandTree{spec: scenevfx.TreeSpec{Preset: kind, Height: height, BarkColor: bark, LeafColor: leaf}, share: share}
	}
	made := func(kind string, size float64, color string, lichen, moss float64) landscape.RockStyle {
		r := landscape.RockStyle{Kind: kind, Size: size, Color: color, Coats: []scenelook.Coat{coat("lichen", lichen)}}
		if moss > 0 {
			r.Coats = append(r.Coats, coat("moss", moss))
		}
		return r
	}
	switch preset {
	case IslandPresetVolcanic:
		return islandProfile{
			seabed:   -5.8,
			trees:    []islandTree{tree(scenevfx.TreePresetDead, 4.2, "#4a423d", "", 0.25), tree(scenevfx.TreePresetBush, 1.3, "#4a4036", "#5d6b34", 0.75)},
			rocks:    []landscape.RockStyle{made("cliff", 1.7, "#3d383a", 0, 0), made("boulder", 1.4, "#474042", 0, 0)},
			grass:    []landscape.PlantStyle{{Kind: "tuft", Color: "#62752f"}},
			treeRule: islandRule{70, 1.6, 0.45, 32, 2.4, 0.75, 1.35}, rockRule: islandRule{110, -0.3, 0.8, 44, 1.6, 0.7, 1.8}, grassRule: islandRule{40, 1.2, 0.42, 30, 1.6, 0.9, 1.4},
			cover: 9000, stones: 2200,
		}
	case IslandPresetNordic:
		return islandProfile{
			seabed:   -6.2,
			trees:    []islandTree{tree(scenevfx.TreePresetPine, 7.4, "#5c4a3b", "#36583a", 0.55), tree(scenevfx.TreePresetPine, 5.2, "#5a4838", "#3f6540", 0.45)},
			rocks:    []landscape.RockStyle{made("boulder", 1.5, "#7d8085", 0.4, 0.2), made("cliff", 1.7, "#74787d", 0.4, 0.1)},
			grass:    []landscape.PlantStyle{{Kind: "moss", Color: "#5f7434"}, {Kind: "tuft", Color: "#617a34"}},
			treeRule: islandRule{220, 1.6, 0.62, 33, 2.6, 0.7, 1.3}, rockRule: islandRule{110, -0.3, 0.9, 44, 1.6, 0.6, 1.6}, grassRule: islandRule{60, 1.1, 0.65, 32, 1.4, 0.9, 1.4},
			cover: 12000, stones: 2400,
		}
	case IslandPresetAtoll:
		return islandProfile{
			seabed:   -5,
			trees:    []islandTree{tree(islandPalm, 8.2, "", "#4f7731", 0.62), tree(scenevfx.TreePresetBush, 1.7, "#6d573d", "#4f7a37", 0.38)},
			rocks:    []landscape.RockStyle{made("pebble", 0.9, "#cfc4a8", 0, 0), made("boulder", 1, "#b5ab93", 0.2, 0)},
			grass:    []landscape.PlantStyle{{Kind: "fern", Color: "#4c8a34"}, {Kind: "tuft", Color: "#6b9440"}},
			treeRule: islandRule{240, 1.3, 1, 32, 2.1, 0.75, 1.25}, rockRule: islandRule{50, -0.3, 0.5, 40, 1.4, 0.6, 1.5}, grassRule: islandRule{60, 1.3, 1, 32, 1.4, 0.9, 1.5},
			cover: 10000, stones: 900,
		}
	case IslandPresetRockyCrag:
		return islandProfile{
			seabed:   -6.4,
			trees:    []islandTree{tree(scenevfx.TreePresetDead, 3.6, "#6d665c", "", 0.2), tree(scenevfx.TreePresetBush, 1.3, "#5d564b", "#5c7440", 0.8)},
			rocks:    []landscape.RockStyle{made("cliff", 1.9, "#8a8378", 0.35, 0), made("slab", 1.7, "#928b7f", 0.35, 0.15)},
			grass:    []landscape.PlantStyle{{Kind: "tuft", Color: "#677f3a"}, {Kind: "moss", Color: "#5f7434"}},
			treeRule: islandRule{70, 1.8, 0.6, 32, 2, 0.75, 1.4}, rockRule: islandRule{150, -0.5, 0.95, 46, 1.6, 0.6, 1.8}, grassRule: islandRule{50, 1.5, 0.8, 34, 1.4, 0.9, 1.4},
			cover: 10000, stones: 1600,
		}
	}
	return islandProfile{ // IslandPresetTropical
		seabed:   -5,
		trees:    []islandTree{tree(islandPalm, 8.6, "", "#4b7230", 0.6), tree(scenevfx.TreePresetBush, 2.3, "#634c35", "#44722f", 0.4)},
		rocks:    []landscape.RockStyle{made("boulder", 1.4, "#85817a", 0.35, 0.4), made("pebble", 0.9, "#938d80", 0.2, 0.2)},
		grass:    []landscape.PlantStyle{{Kind: "fern", Color: "#4c8a34"}, {Kind: "tuft", Color: "#6b9440"}},
		treeRule: islandRule{360, 1.1, 1, 38, 2.1, 0.75, 1.25}, rockRule: islandRule{70, -0.3, 0.9, 42, 1.4, 0.6, 1.5}, grassRule: islandRule{60, 1.1, 1, 34, 1.4, 0.9, 1.5},
		cover: 14000, stones: 1200,
	}
}

// islandHeight is the ground of an island and its islets at any point.
func islandHeight(norm islandNormalizedOptions, seabed, extent, channelAngle float64, islets []islandSatellite) func(x, z float64) float64 {
	half := extent / 2
	seed := uint64(norm.seed) ^ 0x9e3779b97f4a7c15
	r := norm.radius
	return func(x, z float64) float64 {
		// The coast wanders, but the middle stays where it is.
		bend := 0.11 * r * islandSmoothstep(0.25, 0.7, math.Hypot(x, z)/r)
		px := x + bend*(islandFBM(x/r*4+7.3, z/r*4, 4, seed+61)-0.5)*2
		pz := z + bend*(islandFBM(x/r*4, z/r*4+3.9, 4, seed+67)-0.5)*2
		h := islandEvalMainHeight(norm, seabed, channelAngle, seed, px, pz)
		for k, sat := range islets {
			h = islandSmoothMax(h, islandEvalSatelliteHeight(norm.preset, sat, seabed, seed+uint64(k+1)*0x517cc1b7, px, pz), 0.85)
		}
		// Water has cut gullies into the slopes.
		if h > 1 {
			gully := islandRidgedFBM(px/r*6.5+1.9, pz/r*6.5-4.1, 5, seed+71)
			h *= 1 + 0.3*(gully-0.45)*islandSmoothstep(1, 5, h)
		}
		if edge := math.Max(math.Abs(x), math.Abs(z)) / half; edge > 0.82 {
			h = propkit.Mix(h, seabed, islandSmoothstep(0.82, 0.98, edge))
		}
		return h
	}
}

// BuildIsland generates a deterministic coastal island or archipelago: painted ground, the sea at height 0, lava in the crater of a volcano, trees and rocks on dry land, and an optional scene with the open sea and the sky around it.
func BuildIsland(opts IslandOptions) (*IslandResult, error) {
	norm, err := islandNormalizeOptions(opts)
	if err != nil {
		return nil, err
	}
	profile := islandProfileFor(norm.preset)
	extent := norm.radius * islandExtentScale
	res, stride := norm.resolution, norm.resolution+1

	rng := islandNewRNG(norm.seed ^ 0x49736c616e64476e) // "IslandGn"
	channelAngle := rng.Float64() * 2.0 * math.Pi
	height := islandHeight(norm, profile.seabed, extent, channelAngle, islandGenerateSatellites(norm, channelAngle, rng))
	out := &IslandResult{Resolution: res, Extent: extent, Heights: make([]float64, stride*stride)}
	low, peak := math.Inf(1), 0.0
	for iz := range stride {
		for ix := range stride {
			h := height((float64(ix)/float64(res)-0.5)*extent, (float64(iz)/float64(res)-0.5)*extent)
			out.Heights[iz*stride+ix] = h
			low, peak = min(low, h), max(peak, h)
		}
	}

	style := landscape.NewIsland(string(norm.preset), norm.radius, extent, max(peak, 1), norm.seed, height)
	surface := func(x, z float64) float64 {
		y, _, _ := out.SampleHeight(x, z)
		return y
	}
	style.Land.Surface = surface
	out.Placements = islandScatter(norm, profile, out, peak)
	if norm.wantScene {
		// Only a scene has the trees and rocks that change the ground under them.
		for _, p := range out.Placements {
			switch p.Category {
			case "tree":
				style.Land.Shade(p.Position[0], p.Position[2], p.reach)
			case "rock":
				style.Land.Set(p.Position[0], p.Position[2], p.reach)
			}
		}
	}

	if err := islandModel(norm, profile, out, style, height); err != nil {
		return nil, fmt.Errorf("island: %w", err)
	}
	if norm.wantScene {
		if err := islandScene(norm, profile, out, style, peak); err != nil {
			return nil, fmt.Errorf("island: %w", err)
		}
	}
	half := extent / 2
	out.Stats.Type, out.Stats.Seed, out.Stats.Islets = string(norm.preset), norm.seed, norm.islets
	out.Stats.Radius, out.Stats.PeakHeight = scenescatter.Round6(norm.radius), scenescatter.Round6(peak)
	out.Stats.PropCount = len(out.Placements)
	out.Stats.Bounds = scenecore4.Box{
		Min: [3]float64{scenescatter.Round6(-half), scenescatter.Round6(low), scenescatter.Round6(-half)},
		Max: [3]float64{scenescatter.Round6(half), scenescatter.Round6(peak), scenescatter.Round6(half)},
	}
	return out, nil
}

// islandModel makes the model of the island: its ground, the sea over it and the lava of a volcano, each a mesh of its own.
func islandModel(norm islandNormalizedOptions, profile islandProfile, out *IslandResult, style *landscape.Style, height func(x, z float64) float64) error {
	mesh, err := islandTerrainMesh(out.Heights, out.Resolution, out.Extent)
	if err != nil {
		return err
	}
	root := scene3d.NewNode("main")
	built := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	names := map[uint32]string{}
	add := func(name string, part scenemodel.Part) error {
		node := scene3d.NewNode(name)
		if err := root.AddChild(node); err != nil {
			return err
		}
		built.Objects[name] = node
		id := uint32(len(built.Drawables) + 1)
		part.MeshID, part.MaterialID, part.Material.Name = id, id, name
		names[id] = name
		built.Drawables = append(built.Drawables, &scenemodel.Drawable{Node: node, Object: name, Parts: []scenemodel.Part{part}})
		built.Meshes, built.Materials = int(id), int(id)
		out.Stats.Vertices += len(part.Mesh.Positions)
		out.Stats.Triangles += len(part.Mesh.Indices) / 3
		out.Stats.Materials++
		return nil
	}
	if err := add("island_terrain", scenemodel.Part{Mesh: mesh, VertexColors: mesh.LinearColors}); err != nil {
		return err
	}
	if err := style.PaintGround("island_terrain", built); err != nil {
		return err
	}
	near, far, err := style.Sea("island_ocean", norm.propPrefix+"_sea", out.Resolution+1)
	if err != nil {
		return err
	}
	if err := add("island_ocean", near.Scene.Built.Drawables[0].Parts[0]); err != nil {
		return err
	}
	if norm.preset == IslandPresetVolcanic {
		pool, err := style.LavaPool("island_caldera_lava", norm.radius*0.145)
		if err != nil {
			return err
		}
		part := pool.Scene.Built.Drawables[0].Parts[0]
		y := float32(max(height(0, 0)+0.35, 0.35))
		for i := range part.Mesh.Positions {
			part.Mesh.Positions[i].Y = y
		}
		if err := add("island_caldera_lava", part); err != nil {
			return err
		}
	}
	out.Scene = &sceneclothedit1.Scene{Path: norm.name + ".glb", Built: built, MaterialNames: names}
	if norm.wantScene {
		out.asset(far, "water")
	}
	return nil
}

func (r *IslandResult) asset(o landscape.Object, category string) {
	r.PropAssets = append(r.PropAssets, IslandPropAsset{Name: o.Name, Category: category, Scene: o.Scene, Vertices: o.Vertices, Triangles: o.Triangles})
}

// islandTerrainMesh is the ground, with UVs that run once over it.
func islandTerrainMesh(heights []float64, res int, extent float64) (render3d.Mesh, error) {
	stride := res + 1
	step := extent / float64(res)
	var m render3d.Mesh
	at := func(i, j int) float64 {
		return heights[landscape.Clampi(j, 0, res)*stride+landscape.Clampi(i, 0, res)]
	}
	for iz := range stride {
		for ix := range stride {
			x, z := (float64(ix)/float64(res)-0.5)*extent, (float64(iz)/float64(res)-0.5)*extent
			n := propkit.Unit(propkit.Vec{at(ix-1, iz) - at(ix+1, iz), 2 * step, at(ix, iz-1) - at(ix, iz+1)})
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Y: float32(at(ix, iz)), Z: float32(z)})
			m.Normals = append(m.Normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(ix) / float32(res), Y: float32(iz) / float32(res)})
			m.LinearColors = append(m.LinearColors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
		}
	}
	for iz := range uint32(res) {
		for ix := range uint32(res) {
			a := iz*uint32(stride) + ix
			b, c, d := a+1, a+uint32(stride), a+uint32(stride)+1
			m.Indices = append(m.Indices, a, c, d, a, d, b)
		}
	}
	if err := sceneuvpack.RegeneratePartTangents(&m); err != nil {
		return m, err
	}
	return m, m.Validate()
}

// islandScatter places trees, rocks and single plants on the island.
func islandScatter(norm islandNormalizedOptions, profile islandProfile, res *IslandResult, peak float64) []IslandPlacement {
	if norm.foliage <= 0 || peak <= 0.3 {
		return nil
	}
	r := propkit.NewRand(norm.seed + 0x50726f70)
	area := norm.radius / DefaultIslandRadius
	area *= area
	type spot struct{ x, z, r float64 }
	var taken []spot
	var all []IslandPlacement
	counts := map[string]int{}
	ground := func(x, z float64) float64 {
		y, _, _ := res.SampleHeight(x, z)
		return y
	}
	free := func(x, z, d float64) bool {
		for _, t := range taken {
			if math.Hypot(t.x-x, t.z-z) < t.r+d {
				return false
			}
		}
		return true
	}
	allowed := func(rule islandRule, x, z float64) (slope float64, ok bool) {
		if half := res.Extent * 0.44; math.Abs(x) > half || math.Abs(z) > half {
			return 0, false
		}
		// The crater of a volcano stays empty.
		if norm.preset == IslandPresetVolcanic && math.Hypot(x, z) < norm.radius*0.28 {
			return 0, false
		}
		y, _, slope := res.SampleHeight(x, z)
		return slope, y >= rule.minY && y <= peak*rule.maxFrac && slope <= rule.maxSlope
	}
	target := func(rule islandRule) int {
		return landscape.Clampi(int(math.Round(float64(rule.count)*area*norm.foliage)), 1, islandMaxProps)
	}
	put := func(category, file string, rest landscape.Rest, scale, slope, reach, room float64) {
		counts[category]++
		p := IslandPlacement{ID: fmt.Sprintf("%s_%03d", category, counts[category]), Category: category, Model: norm.propPrefix + file, Scale: scenescatter.Round6(scale), SlopeDeg: scenescatter.Round6(slope), reach: reach}
		for k := range 3 {
			p.Position[k], p.Rotation[k] = scenescatter.Round6(rest.Position[k]), scenescatter.Round6(rest.Rotation[k])
		}
		all = append(all, p)
		taken = append(taken, spot{rest.Position[0], rest.Position[2], room})
	}
	span := res.Extent * 0.44

	rule := profile.treeRule
	for left, tries := target(rule), 0; left > 0 && tries < 400*target(rule)+4000; tries++ {
		x, z := r.Off(span), r.Off(span)
		pick, luck, scale, yaw := r.F(), r.F(), r.In(rule.min, rule.max), r.F()*2*math.Pi
		slope, ok := allowed(rule, x, z)
		// They grow in groves.
		grove := islandFBM(x/norm.radius*5+3.7, z/norm.radius*5-1.3, 3, uint64(norm.seed)+81)
		if !ok || luck > islandSmoothstep(0.32, 0.6, grove) {
			continue
		}
		k := 0
		for k < len(profile.trees)-1 && pick >= profile.trees[k].share {
			pick -= profile.trees[k].share
			k++
		}
		t := profile.trees[k]
		room := rule.spacing * scale / 2
		if t.spec.Height < 2.5 {
			room *= 0.6
		}
		if !free(x, z, room) {
			continue
		}
		put("tree", fmt.Sprintf("_tree_%d.glb", k), landscape.SetTree(ground, landscape.Foot(t.spec.Preset, t.spec.Height)*scale, x, z, yaw), scale, slope, 0.36*t.spec.Height*scale, room)
		left--
	}

	rule = profile.rockRule
	left := target(rule)
	set := func(k int, x, z, scale, slope float64) {
		style := profile.rocks[k]
		size := style.Size * scale
		rest := landscape.SetRock(ground, style.Kind, size, x, z, r.F()*2*math.Pi)
		if rest.Clear > 0 {
			return
		}
		put("rock", fmt.Sprintf("_rock_%d.glb", k), rest, scale, slope, size, 0.6*size)
		left--
	}
	for tries := 0; left > 0 && tries < 400*target(rule)+4000; tries++ {
		x, z := r.Off(span), r.Off(span)
		luck, k, scale := r.F(), r.N(len(profile.rocks)), r.In(rule.min, rule.max)
		slope, ok := allowed(rule, x, z)
		// Most lie on the shore.
		if !ok || luck > propkit.Mix(1, 0.25, islandSmoothstep(0.6, 2.5, ground(x, z))) || !free(x, z, rule.spacing*scale/2) {
			continue
		}
		set(k, x, z, scale, slope)
		turn := r.F() * 2 * math.Pi
		for range r.N(4) {
			j, small := r.N(len(profile.rocks)), scale*r.In(0.25, 0.6)
			turn += r.In(0.5, 1.6)
			d := profile.rocks[k].Size*scale*r.In(0.85, 1.25) + profile.rocks[j].Size*small*0.8
			px, pz := x+d*math.Cos(turn), z+d*math.Sin(turn)
			if slope, ok := allowed(rule, px, pz); ok && left > 0 && free(px, pz, 0.3*small) {
				set(j, px, pz, small, slope)
			}
		}
	}

	rule = profile.grassRule
	for left, tries := target(rule), 0; left > 0 && tries < 400*target(rule)+4000; tries++ {
		x, z := r.Off(span), r.Off(span)
		k, scale, yaw := r.N(len(profile.grass)), r.In(rule.min, rule.max), r.F()*2*math.Pi
		slope, ok := allowed(rule, x, z)
		if !ok || !free(x, z, 0.4) {
			continue
		}
		y, n, _ := res.SampleHeight(x, z)
		rx, ry, rz := landscape.Euler(propkit.Lerp(propkit.Vec{0, 1, 0}, n, 0.7), yaw)
		put("grass", fmt.Sprintf("_grass_%d.glb", k), landscape.Rest{Position: propkit.Vec{x, y, z}, Rotation: propkit.Vec{rx, ry, rz}}, scale, slope, 0, 0.4)
		left--
	}
	return all
}

// islandScene makes the models of what stands on the island, the sky and the scene that puts them together.
func islandScene(norm islandNormalizedOptions, profile islandProfile, out *IslandResult, style *landscape.Style, peak float64) error {
	file := func(kind string, i int) string { return fmt.Sprintf("%s_%s_%d", norm.propPrefix, kind, i) }
	for i, t := range profile.trees {
		seed := norm.seed + 1000 + int64(i)*31
		if t.spec.Preset == islandPalm {
			o, err := landscape.Palm(file("tree", i), t.spec.Height, t.spec.LeafColor, seed)
			if err != nil {
				return err
			}
			out.asset(o, "tree")
			continue
		}
		spec := t.spec
		spec.Seed = seed
		sc, stats, err := landscape.Tree(spec)
		if err != nil {
			return err
		}
		out.asset(landscape.Object{Name: file("tree", i) + ".glb", Scene: sc, Vertices: stats.BarkVertices + stats.LeafVertices, Triangles: stats.BarkTriangles + stats.LeafTriangles}, "tree")
	}
	for i, rock := range profile.rocks {
		rock.Name, rock.Seed = file("rock", i), norm.seed+2000+int64(i)*47
		o, err := landscape.Rock(rock)
		if err != nil {
			return err
		}
		out.asset(o, "rock")
	}
	for i, plant := range profile.grass {
		o, err := landscape.Clump(file("grass", i), plant, norm.seed+3000+int64(i)*61)
		if err != nil {
			return err
		}
		out.asset(o, "grass")
	}
	area := norm.radius / DefaultIslandRadius
	more := propkit.Clamp(area, 0.3, 2) * math.Sqrt(norm.foliage/DefaultIslandFoliage)
	meadow := norm.propPrefix + "_meadow"
	o, err := style.Meadow(meadow, int(float64(profile.cover)*more), int(float64(profile.stones)*more), norm.seed)
	if err != nil {
		return err
	}
	if o.Triangles > 0 {
		out.asset(o, "grass")
	}
	if out.Sky, err = style.SkyHDR(); err != nil {
		return err
	}
	out.SkyFile = norm.propPrefix + "_sky.hdr"

	k := norm.radius / DefaultIslandRadius
	eye := [3]float64{style.Eye[0] * k, max(style.Eye[1]*k, peak*0.55), style.Eye[2] * k}
	aim := [3]float64{style.Aim[0] * k, style.Aim[1] * k, style.Aim[2] * k}
	fov, near, far := float32(48), float32(0.25), float32(out.Extent*40)
	camera := func(id, name string, from, to [3]float64, current bool) sceneformat.ObjectDoc {
		pitch, yaw := LookAtEuler(from[0], from[1], from[2], to[0], to[1], to[2])
		return sceneformat.ObjectDoc{
			ID: id, Name: name, X: RoundF32Signed(from[0]), Y: RoundF32Signed(from[1]), PosZ: RoundF32Signed(from[2]), RotX: RoundF32Signed(pitch), RotY: RoundF32Signed(yaw),
			Camera: &sceneformat.Camera3DDoc{FOV: &fov, Near: &near, Far: &far, Current: current},
		}
	}
	shore, along := islandShore(out)
	objects := []sceneformat.ObjectDoc{
		camera("hero_cam", "Aerial Hero Camera", eye, aim, true),
		camera("shore_cam", "Shoreline Camera", shore, along, false),
		{ID: "island", Name: "Island", Groups: []string{"island", "terrain"}, Model: norm.islandModelRef},
		{ID: "sea", Name: "Open Sea", Groups: []string{"water"}, Model: norm.propPrefix + "_sea.glb"},
	}
	if o.Triangles > 0 {
		objects = append(objects, sceneformat.ObjectDoc{ID: "meadow", Name: "Meadow", Groups: []string{"grass"}, Model: meadow + ".glb"})
	}
	for _, p := range out.Placements {
		s := RoundF32Signed(p.Scale)
		objects = append(objects, sceneformat.ObjectDoc{
			ID: p.ID, Groups: []string{p.Category}, Model: p.Model,
			X: RoundF32Signed(p.Position[0]), Y: RoundF32Signed(p.Position[1]), PosZ: RoundF32Signed(p.Position[2]),
			RotX: RoundF32Signed(p.Rotation[0]), RotY: RoundF32Signed(p.Rotation[1]), RotZ: RoundF32Signed(p.Rotation[2]),
			ScaleX: &s, ScaleY: &s, ScaleZ: &s,
		})
	}
	title := strings.ToUpper(string(norm.preset)[:1]) + string(norm.preset)[1:] + " Island"
	doc := &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Name: title, Layers: []sceneformat.LayerDoc{{Name: "main", Objects: objects}}}
	style.Light(doc, out.SkyFile)
	if err := sceneformat.Validate(doc); err != nil {
		return err
	}
	out.SceneDoc = doc
	out.SceneYAML, err = sceneformat.Encode(doc)
	return err
}

// islandShore is where a person on the front shore stands and what they look at along the beach.
func islandShore(out *IslandResult) (eye, aim [3]float64) {
	best := math.Inf(1)
	r := out.Extent / islandExtentScale
	for i := range 80 {
		x := (float64(i)/79*1.4 - 0.7) * r
		// From the open sea in over the ground just above the waves.
		for z := out.Extent / 2; z > 0; z -= out.Extent / 240 {
			y, _, slope := out.SampleHeight(x, z)
			if y < 0.6 {
				continue
			}
			if y > 3 {
				break
			}
			near := 0.0
			for _, p := range out.Placements {
				if p.Category != "grass" && math.Hypot(p.Position[0]-x, p.Position[2]-z) < p.reach+2.5 {
					near = 100
				}
			}
			// Best is flat ground and a view along the beach, with more land than sea in it, and no slope, crown or rock that closes it.
			for turn := range 32 {
				sin, cos := math.Sincos(float64(turn) * math.Pi / 16)
				land, high := 0.0, 0.0
				for k := range 7 {
					s, c := math.Sincos((float64(k) - 3) * 0.16)
					dx, dz := cos*c-sin*s, sin*c+cos*s
					for _, d := range [4]float64{4, 10, 22, 45} {
						h, _, _ := out.SampleHeight(x+dx*d, z+dz*d)
						if h > 0.2 {
							land++
						}
						high = max(high, (h-y-1)/d)
					}
				}
				shut := near
				for _, p := range out.Placements {
					dx, dz := p.Position[0]-x, p.Position[2]-z
					ahead := dx*cos + dz*sin
					if p.Category != "grass" && ahead > 0 && ahead < 12 && math.Abs(dz*cos-dx*sin) < p.reach+0.35*ahead {
						shut += 5 * (1 - ahead/12) * (1 + p.reach)
					}
				}
				if cost := shut + slope + 40*high + 90*math.Abs(land/28-0.62) + 6*math.Abs(x/r); cost < best {
					best, eye, aim = cost, [3]float64{x, y + 1.7, z}, [3]float64{x + 30*cos, y + 3, z + 30*sin}
				}
			}
		}
	}
	if math.IsInf(best, 1) {
		return [3]float64{-1.15 * r, 5, 0.95 * r}, [3]float64{0, 1, 0}
	}
	return eye, aim
}
