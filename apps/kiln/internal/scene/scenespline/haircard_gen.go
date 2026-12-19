package scenespline

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/scenehaircardgen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func newCustomScalp(headPath string) (*scenescatter.ScalpSurface, error) {
	verts, tris, err := sceneclothedit3.LoadMeshTriangles(headPath)
	if err != nil {
		return nil, fmt.Errorf("scene: load head mesh %q: %w", headPath, err)
	}
	return scenehaircardgen.NewScalpFromTriangles(verts, tris)
}

// BuildHairCards generates layered, curved, tapered game hair-card ribbons draped cleanly over the default head ellipsoid or a custom head mesh (-head) via surfaceBVH. Each vertex colour holds the shader masks (root-to-tip t, strand ID, root AO), not a colour; export with ExportHairGLB, which moves them to HairMaskAttribute.
func BuildHairCards(spec scenescatter.HairCardSpec) (*sceneclothedit1.Scene, scenescatter.HairCardStats, error) {
	style := strings.ToLower(strings.TrimSpace(spec.Style))
	if style == "" {
		style = scenescatter.HairStyleBob
	}
	defs, err := scenescatter.HairStyleDefaults(style)
	if err != nil {
		return nil, scenescatter.HairCardStats{}, err
	}

	strands := spec.Strands
	if strands == 0 {
		strands = scenescatter.DefaultHairCardStrands
	}
	if strands < 1 || strands > scenescatter.MaxHairCardStrands {
		return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: strands must be between 1 and %d, got %d", scenescatter.MaxHairCardStrands, strands)
	}

	segments := spec.Segments
	if segments == 0 {
		segments = scenescatter.DefaultHairCardSegments
	}
	if segments < scenescatter.MinHairCardSegments || segments > scenescatter.MaxHairCardSegments {
		return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: segments must be between %d and %d, got %d", scenescatter.MinHairCardSegments, scenescatter.MaxHairCardSegments, segments)
	}

	if math.IsNaN(spec.Width) || math.IsInf(spec.Width, 0) || spec.Width < 0 {
		return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: width must be finite and >= 0, got %v", spec.Width)
	}
	if math.IsNaN(spec.Length) || math.IsInf(spec.Length, 0) || spec.Length < 0 {
		return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: length must be finite and >= 0, got %v", spec.Length)
	}

	curl := defs.Curl
	if spec.Curl != nil {
		curl = *spec.Curl
	}
	if math.IsNaN(curl) || math.IsInf(curl, 0) || curl < 0 {
		return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: curl must be finite and >= 0, got %v", curl)
	}

	gravity := defs.Gravity
	if spec.Gravity != nil {
		gravity = *spec.Gravity
	}
	if math.IsNaN(gravity) || math.IsInf(gravity, 0) {
		return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: gravity must be finite, got %v", gravity)
	}

	tiles := spec.AtlasTiles
	if tiles < 0 || tiles > scenescatter.MaxHairCardAtlasTiles {
		return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: atlas tiles must be between 0 and %d, got %d", scenescatter.MaxHairCardAtlasTiles, tiles)
	}
	atlasPath := strings.TrimSpace(spec.AtlasPath)
	colorStr := spec.Color
	if colorStr == "" {
		colorStr = scenescatter.DefaultHairCardColor
		if atlasPath != "" {
			colorStr = "#ffffff"
		}
	}
	baseColor, err := scenescatter.ParseCurveColor(colorStr)
	if err != nil {
		return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: hair color: %w", err)
	}

	var scalp *scenescatter.ScalpSurface
	if strings.TrimSpace(spec.HeadPath) != "" {
		scalp, err = newCustomScalp(spec.HeadPath)
		if err != nil {
			return nil, scenescatter.HairCardStats{}, err
		}
	} else {
		scalp = scenescatter.NewDefaultScalp()
	}

	width := spec.Width
	if width == 0 {
		width = scalp.MeanR * defs.WidthRatio
	}
	length := spec.Length
	if length == 0 {
		length = scalp.MeanR * defs.LengthRatio
	}

	rng := scenescatter.NewHairRNG(spec.Seed)
	plans := scenescatter.PlanHairStrands(style, strands, scalp, rng)

	const acrossVerts = 3 // left, arched center, right
	nRings := segments + 1
	totalVerts := len(plans) * nRings * acrossVerts
	totalTris := len(plans) * segments * (acrossVerts - 1) * 2

	positions := make([]math3d.Vec3, 0, totalVerts)
	normals := make([]math3d.Vec3, 0, totalVerts)
	uvs := make([]math3d.Vec2, 0, totalVerts)
	vcolors := make([]math3d.Vec4, 0, totalVerts)
	indices := make([]uint32, 0, totalTris*3)

	boundsMin := scenecore2.Vec{math.Inf(1), math.Inf(1), math.Inf(1)}
	boundsMax := scenecore2.Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	groom := &scenescatter.HairGroom{Strands: make([]scenescatter.HairStrand, 0, len(plans))}
	for _, plan := range plans {
		spine := scenescatter.TraceHairStrand(plan, style, scalp, length*plan.LengthScale, segments, curl, gravity, rng)
		groom.Strands = append(groom.Strands, scenescatter.NewHairStrand(spine, width*plan.WidthScale, defs.TipTaper, scalp.Center))
		scenescatter.EmitHairRibbon(
			spine, plan, scalp, width*plan.WidthScale, defs.TipTaper,
			&positions, &normals, &uvs, &vcolors, &indices,
			&boundsMin, &boundsMax,
		)
	}

	var tileStrands []int
	if tiles > 1 {
		// Every strand emits nRings*acrossVerts vertices in plan order; its random strandID picks the tile, so the seed decides the layout.
		tileStrands = make([]int, tiles)
		per := nRings * acrossVerts
		for i, plan := range plans {
			tile := min(tiles-1, int(plan.StrandID*float64(tiles)))
			tileStrands[tile]++
			for v := i * per; v < (i+1)*per; v++ {
				uvs[v].X = (float32(tile) + uvs[v].X) / float32(tiles)
			}
		}
	}

	mesh := render3d.Mesh{
		Positions:    positions,
		Normals:      normals,
		UVs:          uvs,
		Indices:      indices,
		LinearColors: vcolors,
	}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: haircard tangents: %w", err)
	}

	mat := scenemodel.Material{
		BaseColor:   baseColor,
		Roughness:   scenescatter.DefaultHairCardRoughness,
		Metallic:    0,
		DoubleSided: true,
	}
	if atlasPath != "" {
		tex, err := scenelod.LoadTextureFile(atlasPath)
		if err != nil {
			return nil, scenescatter.HairCardStats{}, fmt.Errorf("scene: hair atlas: %w", err)
		}
		// Clamp, so the outer tiles do not wrap into each other at U 0 and 1.
		tex.Sampler = render3d.SamplerLinearClamp()
		mat.BaseColorTexture = tex
		mat.AlphaMode = render3d.AlphaMask
		mat.AlphaCutoff = 0.5
	}

	nodeName := spec.Name
	if nodeName == "" {
		nodeName = "hair_" + style
	}
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, scenescatter.HairCardStats{}, err
	}
	part := scenemodel.Part{
		Mesh:         mesh,
		MeshID:       1,
		MaterialID:   1,
		Material:     mat,
		VertexColors: vcolors,
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}

	sc := &sceneclothedit1.Scene{
		Path:              nodeName + ".glb",
		Built:             built,
		MaterialNames:     map[uint32]string{1: nodeName + "_mat"},
		InternalHairGroom: groom,
	}
	stats := scenescatter.HairCardStats{
		Mode:            scenescatter.HairCardModeCards,
		Style:           style,
		CustomHead:      scalp.Custom,
		Strands:         len(plans),
		Segments:        segments,
		Width:           scenescatter.Round6(width),
		Length:          scenescatter.Round6(length),
		Curl:            scenescatter.Round6(curl),
		Gravity:         scenescatter.Round6(gravity),
		Seed:            spec.Seed,
		Vertices:        len(mesh.Positions),
		Triangles:       len(mesh.Indices) / 3,
		Bounds:          scenecore4.Box{Min: scenescatter.RoundVec(boundsMin), Max: scenescatter.RoundVec(boundsMax)},
		HasTangents:     len(mesh.Tangents) == len(mesh.Positions),
		HasVertexColors: len(mesh.LinearColors) == len(mesh.Positions),
		DoubleSided:     mat.DoubleSided,
		TileStrands:     tileStrands,
		Atlas:           atlasPath,
	}
	if tiles > 1 {
		stats.AtlasTiles = tiles
	}
	return sc, stats, nil
}

// BuildFurShells generates N concentric offset shell layers over src, pushed outward along
// welded smooth vertex normals by (i/(N-1))*length with optional quadratic -Y gravity droop,
// preserving UV0 and baking the shell masks (R=h, G=1-h, B=root AO, A=1) into the vertex colours for real-time shell fur shaders; export with ExportHairGLB, which moves them to HairMaskAttribute.
func BuildFurShells(src *sceneclothedit1.Scene, spec scenescatter.FurShellSpec) (*sceneclothedit1.Scene, scenescatter.FurShellStats, error) {
	if src == nil || src.Built == nil {
		return nil, scenescatter.FurShellStats{}, errors.New("scene: nil source scene for fur shells")
	}
	layers := spec.Layers
	if layers == 0 {
		layers = scenescatter.DefaultFurShellLayers
	}
	if layers < scenescatter.MinFurShellLayers || layers > scenescatter.MaxFurShellLayers {
		return nil, scenescatter.FurShellStats{}, fmt.Errorf("scene: fur-shell layers must be between %d and %d, got %d", scenescatter.MinFurShellLayers, scenescatter.MaxFurShellLayers, layers)
	}
	length := spec.Length
	if length == 0 {
		length = scenescatter.DefaultFurShellLength
	}
	if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
		return nil, scenescatter.FurShellStats{}, fmt.Errorf("scene: fur-shell length must be positive, got %v", length)
	}
	if math.IsNaN(spec.GravityDroop) || math.IsInf(spec.GravityDroop, 0) {
		return nil, scenescatter.FurShellStats{}, fmt.Errorf("scene: gravity-droop must be finite, got %v", spec.GravityDroop)
	}

	var colorOverride *math3d.Vec4
	if strings.TrimSpace(spec.Color) != "" {
		c, err := scenescatter.ParseCurveColor(spec.Color)
		if err != nil {
			return nil, scenescatter.FurShellStats{}, fmt.Errorf("scene: fur color: %w", err)
		}
		colorOverride = &c
	}

	// Pass 1: collect visible parts in world space and accumulate area-weighted smooth normals
	// by quantized world position so UV/hard-edge seams extrude seamlessly without splitting.
	type sourcePart struct {
		worldPos []math3d.Vec3
		uvs      []math3d.Vec2
		indices  []uint32
		mat      scenemodel.Material
		matName  string
	}
	var parts []sourcePart
	smoothAccum := make(map[scenecore3.QuantVert][3]float64)
	srcVerts := 0
	srcTris := 0

	var jm []math3d.Mat4
	for _, d := range src.Built.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			world := scenecore6.PartWorldPositions(d, pi, &jm)
			if len(world) == 0 {
				continue
			}
			idxs := p.Mesh.Indices
			if len(idxs) < 3 {
				nTri := len(world) / 3
				if nTri == 0 {
					continue
				}
				idxs = make([]uint32, nTri*3)
				for i := range idxs {
					idxs[i] = uint32(i)
				}
			}

			for t := 0; t+2 < len(idxs); t += 3 {
				i0, i1, i2 := idxs[t], idxs[t+1], idxs[t+2]
				if int(i0) >= len(world) || int(i1) >= len(world) || int(i2) >= len(world) {
					continue
				}
				p0 := [3]float64{float64(world[i0].X), float64(world[i0].Y), float64(world[i0].Z)}
				p1 := [3]float64{float64(world[i1].X), float64(world[i1].Y), float64(world[i1].Z)}
				p2 := [3]float64{float64(world[i2].X), float64(world[i2].Y), float64(world[i2].Z)}
				fn := scenecore3.Cross3(scenecore3.Sub3(p1, p0), scenecore3.Sub3(p2, p0)) // area-weighted face normal
				for _, idx := range [3]uint32{i0, i1, i2} {
					k := scenecore5.QuantizeWorld(world[idx])
					acc := smoothAccum[k]
					acc[0] += fn[0]
					acc[1] += fn[1]
					acc[2] += fn[2]
					smoothAccum[k] = acc
				}
			}

			matName := ""
			if src.MaterialNames != nil {
				matName = src.MaterialNames[p.MaterialID]
			}
			parts = append(parts, sourcePart{
				worldPos: world,
				uvs:      p.Mesh.UVs,
				indices:  idxs,
				mat:      p.Material,
				matName:  matName,
			})
			srcVerts += len(world)
			srcTris += len(idxs) / 3
		}
	}
	if len(parts) == 0 || srcTris == 0 {
		return nil, scenescatter.FurShellStats{}, errors.New("scene: source mesh has no visible triangles for fur shells")
	}

	// Normalize welded smooth vertex normals.
	smoothNorm := make(map[scenecore3.QuantVert][3]float64, len(smoothAccum))
	for k, acc := range smoothAccum {
		if scenescatter.HcLen(acc) > 1e-12 {
			smoothNorm[k] = scenescatter.HcNormalize(acc)
		} else {
			smoothNorm[k] = [3]float64{0, 1, 0}
		}
	}

	// Pass 2: extrude N concentric shell layers per source part.
	nodeName := spec.Name
	if nodeName == "" {
		nodeName = "fur_shells"
	}
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, scenescatter.FurShellStats{}, err
	}

	outParts := make([]scenemodel.Part, 0, len(parts))
	matNames := make(map[uint32]string, len(parts))
	totalVerts := 0
	totalTris := 0
	allTangents := true
	boundsMin := scenecore2.Vec{math.Inf(1), math.Inf(1), math.Inf(1)}
	boundsMax := scenecore2.Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for pi, sp := range parts {
		nSrcV := len(sp.worldPos)
		nSrcI := len(sp.indices)
		hasUV := len(sp.uvs) == nSrcV

		positions := make([]math3d.Vec3, 0, nSrcV*layers)
		normals := make([]math3d.Vec3, 0, nSrcV*layers)
		uvs := make([]math3d.Vec2, 0, nSrcV*layers)
		vcolors := make([]math3d.Vec4, 0, nSrcV*layers)
		indices := make([]uint32, 0, nSrcI*layers)

		// Precompute per-vertex smooth normal and fallback UV if source lacks UV0.
		vNorms := make([][3]float64, nSrcV)
		vUVs := make([]math3d.Vec2, nSrcV)
		for vi, wp := range sp.worldPos {
			n, ok := smoothNorm[scenecore5.QuantizeWorld(wp)]
			if !ok {
				n = [3]float64{0, 1, 0}
			}
			vNorms[vi] = n
			if hasUV {
				vUVs[vi] = sp.uvs[vi]
			} else {
				u := 0.5 + math.Atan2(n[0], n[2])/(2*math.Pi)
				v := 0.5 - math.Asin(max(-1.0, min(1.0, n[1])))/math.Pi
				vUVs[vi] = math3d.Vec2{X: float32(u), Y: float32(v)}
			}
		}

		for li := range layers {
			h := float64(li) / float64(layers-1)
			offset := h * length
			droopY := -spec.GravityDroop * h * h
			taperMask := 1.0 - h
			rootAO := 0.25 + 0.75*h
			vc := math3d.Vec4{
				X: float32(h),
				Y: float32(taperMask),
				Z: float32(rootAO),
				W: 1.0,
			}

			base := uint32(len(positions))
			for vi, wp := range sp.worldPos {
				n := vNorms[vi]
				px := float64(wp.X) + n[0]*offset
				py := float64(wp.Y) + n[1]*offset + droopY
				pz := float64(wp.Z) + n[2]*offset

				positions = append(positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
				normals = append(normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
				uvs = append(uvs, vUVs[vi])
				vcolors = append(vcolors, vc)
				scenescatter.ExpandBounds(&boundsMin, &boundsMax, [3]float64{px, py, pz})
			}

			for _, idx := range sp.indices {
				indices = append(indices, base+idx)
			}
		}

		mesh := render3d.Mesh{
			Positions:    positions,
			Normals:      normals,
			UVs:          uvs,
			Indices:      indices,
			LinearColors: vcolors,
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, scenescatter.FurShellStats{}, fmt.Errorf("scene: fur-shell tangents: %w", err)
		}
		if len(mesh.Tangents) != len(mesh.Positions) {
			allTangents = false
		}

		mat := sp.mat
		mat.DoubleSided = true
		if colorOverride != nil {
			mat.BaseColor = *colorOverride
		}
		matID := uint32(pi + 1)
		mName := sp.matName
		if mName == "" {
			mName = fmt.Sprintf("%s_mat_%d", nodeName, matID)
		}
		matNames[matID] = mName

		outParts = append(outParts, scenemodel.Part{
			Mesh:         mesh,
			MeshID:       matID,
			MaterialID:   matID,
			Material:     mat,
			VertexColors: vcolors,
		})
		totalVerts += len(positions)
		totalTris += len(indices) / 3
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  outParts,
		}},
		Meshes:    len(outParts),
		Materials: len(outParts),
	}
	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := scenescatter.FurShellStats{
		Mode:            scenescatter.HairCardModeFurShells,
		Layers:          layers,
		Length:          scenescatter.Round6(length),
		GravityDroop:    scenescatter.Round6(spec.GravityDroop),
		SourceVertices:  srcVerts,
		SourceTriangles: srcTris,
		Vertices:        totalVerts,
		Triangles:       totalTris,
		Bounds:          scenecore4.Box{Min: scenescatter.RoundVec(boundsMin), Max: scenescatter.RoundVec(boundsMax)},
		HasTangents:     allTangents,
		HasVertexColors: true,
		DoubleSided:     true,
	}
	return sc, stats, nil
}
