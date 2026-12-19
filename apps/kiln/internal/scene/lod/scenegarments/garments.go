package scenegarments

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/garment"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/garment/scenegarmentfit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneautorig"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// The outfit's drawables: the opaque pieces in one, the sheer ones in another, as NSGo Game sorts transparent surfaces by object. Their materials are named garmentMaterial and the piece's material.
const (
	OutfitName      = "Outfit"
	OutfitSheerName = "OutfitSheer"
	garmentMaterial = "Garment"
)

// PieceGenerated is the outfit entry that keeps the generated model's clothing where no library piece stands in for it.
const PieceGenerated = "generated"

// isGarmentMaterial reports whether name is an outfit piece's material.
func IsGarmentMaterial(name string) bool { return strings.HasPrefix(name, garmentMaterial) }

// HasOutfitSkirt identifies the fitted tiers, which share the skirt chains across layers.
func HasOutfitSkirt(doc *gltf.Document) bool {
	return slices.ContainsFunc(doc.Materials, func(m gltf.Material) bool { return strings.HasPrefix(m.Name, garmentMaterial+"Skirt") })
}

// OutfitReport says what the outfit built.
type OutfitReport struct {
	// Pieces are the library pieces built, Parts their meshes, Triangles and Quads their faces.
	Pieces    []string `json:"pieces"`
	Parts     int      `json:"parts"`
	Triangles int      `json:"triangles"`
	Quads     int      `json:"quads"`
	// Rigid counts the vertices of the pieces bound wholly to one bone, and RigidOff those of them that are not, which should be none.
	Rigid    int `json:"rigid"`
	RigidOff int `json:"rigidOff"`
	// GeneratedKept counts the generated model's clothing triangles kept for a generated piece, and GeneratedDropped those the library's pieces replaced.
	GeneratedKept    int `json:"generatedKept"`
	GeneratedDropped int `json:"generatedDropped"`
	// Measures are what the concept gave the pieces.
	Measures scenegarmentfit.OutfitMeasures `json:"measures"`
	// IoU is each piece group's silhouette against the concept's in the front and back views.
	IoU map[string][2]float64 `json:"iou,omitempty"`
}

// buildOutfit fits the outfit's library pieces to the body: measured off the concept's views when there are any, and shaped after ref, the generated model's clothing, when it is set.
func BuildOutfit(names []string, sk *basebody.Skeleton, tubes []basebody.Tube, views []*scenegarmentfit.ConceptView, ref garment.Reference) ([]garment.Piece, garment.Measures, scenegarmentfit.OutfitMeasures, error) {
	m := garment.Defaults(sk)
	var meas scenegarmentfit.OutfitMeasures
	if len(views) == 2 {
		meas = scenegarmentfit.MeasureOutfit(views, sk, &m)
	}
	var lib []string
	for _, n := range names {
		if n != PieceGenerated {
			lib = append(lib, n)
		}
	}
	if len(lib) == 0 {
		return nil, m, meas, nil
	}
	pieces, err := garment.Build(garment.Spec{Skeleton: sk, Tubes: tubes, Pieces: lib, Measures: m, Ref: ref})
	if err != nil {
		return nil, m, meas, fmt.Errorf("template body: %w", err)
	}
	return pieces, m, meas, nil
}

// outfitTris are the pieces' triangles in world space, those that cover the body alone when opaque is set.
func OutfitTris(pieces []garment.Piece, opaque bool) [][3][3]float64 {
	var out [][3][3]float64
	for _, pc := range pieces {
		for _, pt := range pc.Parts {
			if opaque && !pt.Covers {
				continue
			}
			for _, t := range pt.Mesh.Tris {
				out = append(out, [3][3]float64{pt.Mesh.Pos[t[0]], pt.Mesh.Pos[t[1]], pt.Mesh.Pos[t[2]]})
			}
		}
	}
	return out
}

// generatedReach is how far from every library piece the generated model's clothing must lie for a generated piece to keep it.
const GeneratedReach = 0.03

// strayReach is how near a piece hair below the neckline must lie to be taken for clothing.
const StrayReach = 0.06

// skirtChain is one of the rig's skirt chains: its angle about the hips, its helper and its three joints, by index in the skin.
type skirtChain struct {
	angle  float64
	helper uint16
	joints [3]uint16
}

// skirtChains finds the rig's skirt chains in skin, Skirt<n>_root and Skirt<n>_0 to _2, and their angles about axis, the hips' (x, z), by their first joints' rest places.
func SkirtChains(skin *scenemodel.Skin, axis [2]float64, compact bool) []skirtChain {
	byName := map[string]int{}
	for i, j := range skin.Joints {
		if j != nil {
			byName[j.Name] = i
		}
	}
	var out []skirtChain
	for n := 0; n < 32; n++ {
		pre := fmt.Sprintf("Skirt%d", n)
		h, ok := byName[pre+"_root"]
		if !ok {
			continue
		}
		c := skirtChain{helper: uint16(h)}
		good := true
		for q := range 3 {
			j, ok := byName[fmt.Sprintf("%s_%d", pre, q)]
			if !ok {
				good = false
				break
			}
			c.joints[q] = uint16(j)
		}
		if !good {
			continue
		}
		p := skin.Joints[c.joints[1]].WorldMatrix().TransformPoint(math3d.Vec3{})
		c.angle = math.Mod(math.Atan2(float64(p.X)-axis[0], float64(p.Z)-axis[1])+2*math.Pi, 2*math.Pi)
		if compact {
			// Use the authored sector to avoid treating rounded 90-degree spans as missing cloth.
			c.angle = float64(n) * math.Pi / 4
		}
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b skirtChain) int {
		switch {
		case a.angle < b.angle:
			return -1
		case a.angle > b.angle:
			return 1
		}
		return 0
	})
	return out
}

// skirtWeights are the weights of a skirt vertex at angle a about the hips and u of the way down the skirt, hung from chains as package autorig hangs a generated skirt: shared between the chains either side by angle, the upper quarter blending from each chain's helper into it, and its three joints shared by depth; with no chains, the hips alone.
func SkirtWeights(chains []skirtChain, hips uint16, a, u float64) map[uint16]float64 {
	w := map[uint16]float64{}
	if len(chains) == 0 {
		w[hips] = 1
		return w
	}
	var idx []int
	var share []float64
	rest := 0.0
	found := false
	for k := range chains {
		a0, a1 := chains[k].angle, chains[(k+1)%len(chains)].angle
		span := math.Mod(a1-a0+2*math.Pi, 2*math.Pi)
		off := math.Mod(a-a0+2*math.Pi, 2*math.Pi)
		if len(chains) == 1 || off > span || span > math.Pi/2+1e-9 {
			continue
		}
		t := off / span
		idx, share, found = []int{k, (k + 1) % len(chains)}, []float64{1 - t, t}, true
		break
	}
	if !found {
		near := 0
		for k := range chains {
			if angleGap(a, chains[k].angle) < angleGap(a, chains[near].angle) {
				near = k
			}
		}
		f := 1 - sceneproctex.Smoothstep(0, math.Pi/4, angleGap(a, chains[near].angle))
		idx, share, rest = []int{near}, []float64{f}, 1-f
	}
	w[hips] += rest
	deep := u * (1 - rest) * (1 - rest)
	// Spread the helper-to-spring blend over the upper folds so the layers bend without pinching.
	root := sceneproctex.Smoothstep(0, 0.27, u)
	b1, b2 := sceneproctex.Smoothstep(0.4, 0.6, deep), sceneproctex.Smoothstep(0.85, 1, deep)
	along := [3]float64{1 - b1, b1 * (1 - b2), b1 * b2}
	for k, ci := range idx {
		c := chains[ci]
		w[c.helper] += share[k] * (1 - root)
		for q := range 3 {
			if x := share[k] * root * along[q]; x > 0 {
				w[c.joints[q]] += x
			}
		}
	}
	return w
}

// angleGap is the absolute difference of two angles, in 0..π.
func angleGap(a, b float64) float64 {
	d := math.Mod(math.Abs(a-b), 2*math.Pi)
	if d > math.Pi {
		d = 2*math.Pi - d
	}
	return d
}

// garmentLook is the toon look of the outfit's materials: the clothing's, from the model's cloth material, with the clothing preset's ramp and rim colour.
func GarmentLook(cloth scenemodel.Material) scenefbx.ToonLook {
	l := scenefbx.ToonLookOfMaterial(cloth)
	l.Part = "cloth"
	p := scenefbx.ToonPresets[scenefbx.ToonCloth]
	l.Ramp, l.RimColor = p.Ramp, p.RimColor
	return l
}

// blendReach is how near a sleeve the clothing over it takes the sleeve's weights, wholly within a third of it.
const BlendReach = 0.024

// blendPoint is a vertex of a piece bound between two bones, and its weights.
type BlendPoint struct {
	P [3]float64         `json:"-" yaml:"-" xml:"-"`
	W map[uint16]float64 `json:"-" yaml:"-" xml:"-"`
}

// nearestBlend is the point of ps nearest p and its distance.
func NearestBlend(ps []BlendPoint, p [3]float64) (BlendPoint, float64) {
	best, bd := BlendPoint{}, math.Inf(1)
	for _, q := range ps {
		if d := scenecore4.Vec3Len(scenecore3.Sub3(p, q.P)); d < bd {
			best, bd = q, d
		}
	}
	return best, bd
}

// garmentMat is a piece's material in the outfit's toon look: its flat colour, times its texture when it has one, blended when sheer, drawn from both sides, as many pieces are single sheets.
func GarmentMat(gm garment.Material, look scenefbx.ToonLook) scenemodel.Material {
	m := scenemodel.Material{
		Name:        garmentMaterial + gm.Name,
		BaseColor:   math3d.Vec4{X: float32(scenecore1.SrgbToLinear(gm.Color[0])), Y: float32(scenecore1.SrgbToLinear(gm.Color[1])), Z: float32(scenecore1.SrgbToLinear(gm.Color[2])), W: float32(gm.Alpha)},
		Roughness:   1,
		DoubleSided: true,
	}
	if gm.Texture != nil {
		m.BaseColorTexture = &scenemodel.Texture{Name: m.Name, Image: gm.Texture, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}
	}
	if gm.Alpha < 1 {
		// A sheer piece shows its outside alone: its inside's faces, shaded away from the light, would grey it a second time through itself.
		m.AlphaMode = render3d.AlphaBlend
		m.DoubleSided = false
	}
	l := look
	// NSGo Game draws no outline round a blended surface, so a sheer piece's look has none: one would not match the material it draws, and the exported file would carry the piece without its toon look.
	if gm.Outline == 0 || gm.Alpha < 1 {
		l.Outline = nil
	} else if l.Outline != nil {
		o := *l.Outline
		o.Width *= float32(gm.Outline)
		l.Outline = &o
	}
	l.Apply(&m)
	return m
}

// rasterGarment labels the outfit's pieces in a view's raster.
const RasterGarment uint8 = scenecore3.RasterSkin + 1

// outfitBand is a band of heights the outfit is compared with the concept in: the clothing its pieces show there against the concept's, both less what the model's hair hides.
type OutfitBand struct {
	Name   string  `json:"-" yaml:"-" xml:"-"`
	Lo, Hi float64 `json:"-" yaml:"-" xml:"-"`
}

// outfitSkirtJoints completes the selected sectors used by autorig when the input model had little or no skirt. Sample the fitted garment in its own hang coordinates so a layered or asymmetric hem determines the chain length.
func OutfitSkirtJoints(skin *scenemodel.Skin, sk *basebody.Skeleton, pieces []garment.Piece, compact bool) ([]basebody.Joint, []sceneautorig.AutoRigChain, error) {
	hips := slices.IndexFunc(sk.Joints, func(j basebody.Joint) bool { return j.Name == "Hips" })
	if hips < 0 {
		return nil, nil, errors.New("template body: missing Hips")
	}
	axis := sk.Joints[hips].Pos
	const sectors = 8
	const step = 2 * math.Pi / sectors
	type sample struct{ radius, y, weight float64 }
	var ring [sectors][3]sample
	for _, piece := range pieces {
		for _, part := range piece.Parts {
			m := part.Mesh
			if m.Bind != garment.BindSkirt {
				continue
			}
			for i, p := range m.Pos {
				x, z := p[0]-axis[0], p[2]-axis[2]
				sector := int(math.Round(math.Atan2(x, z)/step)+sectors) % sectors
				for k, depth := range [3]float64{.08, .5, .97} {
					w := 1 - math.Abs(m.Hang[i]-depth)/.12
					if w <= 0 {
						continue
					}
					s := &ring[sector][k]
					s.radius += w * math.Hypot(x, z)
					s.y += w * p[1]
					s.weight += w
				}
			}
		}
	}
	taken := map[string]bool{}
	for _, j := range skin.Joints {
		if j == nil || j.Name != "Hips" {
			continue
		}
		root := j
		for root.Parent() != nil {
			root = root.Parent()
		}
		root.Walk(func(n *scene3d.Node) bool {
			taken[n.Name] = true
			return true
		})
		break
	}
	joints := slices.Clone(sk.Joints)
	var added []sceneautorig.AutoRigChain
	for n, sector := range ring {
		if compact && n%2 == 0 {
			continue
		}
		if sector[0].weight == 0 || sector[1].weight == 0 || sector[2].weight == 0 {
			continue
		}
		prefix := fmt.Sprintf("Skirt%d", n)
		chain := sceneautorig.AutoRigChain{Kind: "skirt", Helper: prefix + "_root"}
		if slices.ContainsFunc(skin.Joints, func(node *scene3d.Node) bool { return node != nil && node.Name == chain.Helper }) {
			continue
		}
		angle := float64(n) * step
		for q, s := range sector {
			name := fmt.Sprintf("%s_%d", prefix, q)
			if taken[name] || taken[chain.Helper] {
				return nil, nil, fmt.Errorf("template body: node name conflicts with %s skirt chain", prefix)
			}
			radius := s.radius / s.weight
			pos := basebody.V3{axis[0] + math.Sin(angle)*radius, s.y / s.weight, axis[2] + math.Cos(angle)*radius}
			if q == 0 {
				joints = append(joints, basebody.Joint{Name: chain.Helper, Parent: hips, Pos: pos})
			}
			joints = append(joints, basebody.Joint{Name: name, Parent: len(joints) - 1, Pos: pos})
			chain.Joints = append(chain.Joints, name)
		}
		added = append(added, chain)
	}
	return joints, added, nil
}
