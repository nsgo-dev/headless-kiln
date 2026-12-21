package sceneassembly

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// bakeCageData stores per-part world-space vertex positions of a custom cage mesh
// matching the low-poly mesh's visible parts and vertex ordering.
type bakeCageData struct {
	positions [][][3]float64
}

// extractBakeCage extracts world-space vertex positions from cage and validates that its
// visible part count and per-part vertex counts match lowMeshes.
func extractBakeCage(cage *scenemodel.Built, lowMeshes []render3d.Mesh) (*bakeCageData, error) {
	if cage == nil {
		return nil, nil
	}
	var cagePos [][][3]float64
	cageJMs := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range cage.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			pl := NewBakePlacement(d, p, cageJMs)
			verts := make([][3]float64, n)
			for i, vp := range p.Mesh.Positions {
				wp := pl.At(i).TransformPoint(vp)
				verts[i] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			}
			cagePos = append(cagePos, verts)
		}
	}
	if len(cagePos) == 0 {
		return nil, errors.New("bakemaps: cage scene has no visible parts")
	}
	if len(cagePos) != len(lowMeshes) {
		return nil, fmt.Errorf("bakemaps: cage has %d visible part(s), want %d to match low-poly mesh", len(cagePos), len(lowMeshes))
	}
	for i := range lowMeshes {
		if len(cagePos[i]) != len(lowMeshes[i].Positions) {
			return nil, fmt.Errorf("bakemaps: cage part %d has %d vertices, want %d to match low-poly mesh", i, len(cagePos[i]), len(lowMeshes[i].Positions))
		}
	}
	return &bakeCageData{positions: cagePos}, nil
}

// cageRayForSample computes the projection ray origin, inward direction, outward preference direction,
// cage distance from the low-poly surface, and maximum ray travel distance for one texel sample.
// When cage is non-nil, the ray starts at the barycentrically interpolated cage point C and shoots
// inward toward the low-poly surface point posW.
func cageRayForSample(
	cage *bakeCageData,
	meshIdx int,
	triIdx [3]int,
	bw [3]float64,
	posW, fallbackDir [3]float64,
	fallbackOffset, maxRayDist float64,
	maxRayDistExplicit bool,
) (rayOrig, rayDir, outwardDir [3]float64, cageDist, tMax float64) {
	if cage != nil {
		verts := cage.positions[meshIdx]
		var cPos [3]float64
		for k := range 3 {
			c := verts[triIdx[k]]
			w := bw[k]
			cPos[0] += w * c[0]
			cPos[1] += w * c[1]
			cPos[2] += w * c[2]
		}
		delta := scenecore3.Sub3(posW, cPos)
		dist := math.Sqrt(scenecore3.Dot3(delta, delta))
		if dist > 1e-12 {
			rayOrig = cPos
			rayDir = scenesculpt.Scale3(delta, 1.0/dist)
			outwardDir = scenesculpt.Scale3(rayDir, -1)
			cageDist = dist
			if maxRayDistExplicit {
				tMax = dist + maxRayDist
			} else {
				tMax = dist * 2.0
			}
			return
		}
	}
	rayOrig = [3]float64{
		posW[0] + fallbackOffset*fallbackDir[0],
		posW[1] + fallbackOffset*fallbackDir[1],
		posW[2] + fallbackOffset*fallbackDir[2],
	}
	rayDir = scenesculpt.Scale3(fallbackDir, -1)
	outwardDir = fallbackDir
	cageDist = fallbackOffset
	tMax = fallbackOffset + maxRayDist
	return
}

// bakeLight is a directional or point light evaluated during combined / diffuse-light / shadow baking.
type bakeLight struct {
	isPoint     bool
	dirToLight  [3]float64 // unit vector from surface toward light (directional)
	pos         [3]float64 // world position (point/spot)
	color       [3]float64 // linear RGB
	intensity   float64
	rangeDist   float64 // > 0 limits attenuation distance
	castsShadow bool
}

// bakeLightingRig holds the lights and ambient fill used by Cycles-style direct lighting bakes.
type bakeLightingRig struct {
	lights        []bakeLight
	ambientColor  [3]float64 // linear RGB * intensity
	maxShadowDist float64
}

func parseBakeLightColorLinear(hex string) [3]float64 {
	if strings.TrimSpace(hex) == "" {
		return [3]float64{1, 1, 1}
	}
	c, err := sceneproctex.ParseHexColorRGB(hex)
	if err != nil {
		return [3]float64{1, 1, 1}
	}
	return [3]float64{scenecore1.SrgbToLinear(c[0]), scenecore1.SrgbToLinear(c[1]), scenecore1.SrgbToLinear(c[2])}
}

// buildBakeLightingRig extracts visible scene lights from high, falling back to Kiln's
// calibrated 3-point studio lighting rig when high defines no lights.
func buildBakeLightingRig(high *scenemodel.Built, diagLen float64) bakeLightingRig {
	rig := bakeLightingRig{
		maxShadowDist: max(diagLen*4.0, 10.0),
	}
	if high != nil {
		for _, l := range high.Lights {
			if l == nil || l.Node == nil || !scenecore4.NodeChainVisible(l.Node) {
				continue
			}
			intensity := 1.0
			if l.Doc.Intensity != nil {
				intensity = float64(*l.Doc.Intensity)
			}
			if intensity <= 0 {
				continue
			}
			col := parseBakeLightColorLinear(l.Doc.Color)
			switch l.Doc.Kind {
			case sceneformat.LightPoint, sceneformat.LightSpot:
				wp := l.Node.WorldTransform().Pos
				rig.lights = append(rig.lights, bakeLight{
					isPoint:     true,
					pos:         [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)},
					color:       col,
					intensity:   intensity,
					rangeDist:   float64(l.Doc.Range),
					castsShadow: l.Doc.Shadows,
				})
			default: // directional
				fwd := l.Node.WorldTransform().Rot.Norm().RotateVec3(math3d.Vec3Forward())
				toLight := scenesculpt.Unit3([3]float64{-float64(fwd.X), -float64(fwd.Y), -float64(fwd.Z)})
				if scenecore3.Dot3(toLight, toLight) < 1e-12 {
					toLight = scenesculpt.Unit3([3]float64{0.4, 0.8, 0.4})
				}
				rig.lights = append(rig.lights, bakeLight{
					dirToLight:  toLight,
					color:       col,
					intensity:   intensity,
					castsShadow: l.Doc.Shadows,
				})
			}
		}
	}

	if len(rig.lights) > 0 {
		// Ensure at least one light casts shadows for the shadow map when scene lights omit shadows: true.
		hasShadow := false
		brightestIdx := 0
		for i, l := range rig.lights {
			if l.castsShadow {
				hasShadow = true
				break
			}
			if l.intensity > rig.lights[brightestIdx].intensity {
				brightestIdx = i
			}
		}
		if !hasShadow {
			rig.lights[brightestIdx].castsShadow = true
		}
		if high != nil && high.Environment.Present && high.Environment.Ambient.Intensity > 0 {
			ac := high.Environment.Ambient.Color
			ai := float64(high.Environment.Ambient.Intensity)
			rig.ambientColor = [3]float64{float64(ac.X) * ai, float64(ac.Y) * ai, float64(ac.Z) * ai}
		} else {
			rig.ambientColor = [3]float64{0.18, 0.19, 0.21}
		}
		return rig
	}

	// Fallback: calibrated 3-point studio lighting rig.
	studio := scenecore6.StudioRigFor(scenecore3.StudioPreset3Point)
	for _, spec := range studio.Lights {
		rot := math3d.QuatFromEuler(spec.Pitch, spec.Yaw, 0)
		fwd := rot.RotateVec3(math3d.Vec3Forward())
		toLight := scenesculpt.Unit3([3]float64{-float64(fwd.X), -float64(fwd.Y), -float64(fwd.Z)})
		rig.lights = append(rig.lights, bakeLight{
			dirToLight:  toLight,
			color:       parseBakeLightColorLinear(spec.Color),
			intensity:   float64(spec.Intensity),
			castsShadow: spec.Shadows,
		})
	}
	ai := float64(studio.AmbientInt)
	rig.ambientColor = [3]float64{
		float64(studio.AmbientColor.X) * ai,
		float64(studio.AmbientColor.Y) * ai,
		float64(studio.AmbientColor.Z) * ai,
	}
	return rig
}

// evalBakeDirectLight evaluates shadow-tested direct Lambertian diffuse irradiance and intensity-weighted shadow visibility in [0, 1] at hitPos against bvh, its shadow rays answered by tr.
func evalBakeDirectLight(tr *bakeTracer, bvh *BakeBVH, rig *bakeLightingRig, hitPos, nh, geomN [3]float64, eps float64) (directDiffuse [3]float64, shadowVis float64) {
	orig := [3]float64{
		hitPos[0] + eps*geomN[0],
		hitPos[1] + eps*geomN[1],
		hitPos[2] + eps*geomN[2],
	}
	shadowNum := 0.0
	shadowDen := 0.0

	for i := range rig.lights {
		l := &rig.lights[i]
		var lDir [3]float64
		var maxT, atten float64
		if !l.isPoint {
			lDir = l.dirToLight
			maxT = rig.maxShadowDist
			atten = 1.0
		} else {
			toL := scenecore3.Sub3(l.pos, hitPos)
			d2 := scenecore3.Dot3(toL, toL)
			d := math.Sqrt(d2)
			if d < 1e-9 || (l.rangeDist > 0 && d > l.rangeDist) {
				continue
			}
			lDir = scenesculpt.Scale3(toL, 1.0/d)
			maxT = max(d-eps, eps)
			atten = 1.0 / (1.0 + d2)
			if l.rangeDist > 0 {
				r := d / l.rangeDist
				r4 := r * r * r * r
				win := max(0.0, 1.0-r4)
				atten *= win * win
			}
		}

		ndotl := scenecore3.Dot3(nh, lDir)
		gdotl := scenecore3.Dot3(geomN, lDir)
		vis := 1.0
		if l.castsShadow {
			if gdotl <= 0 || tr.anyHit(bvh, orig, lDir, eps, maxT) {
				vis = 0.0
			}
			shadowNum += vis * l.intensity
			shadowDen += l.intensity
		}
		if ndotl > 0 && vis > 0 {
			s := (vis * atten * l.intensity * ndotl) / math.Pi
			directDiffuse[0] += l.color[0] * s
			directDiffuse[1] += l.color[1] * s
			directDiffuse[2] += l.color[2] * s
		}
	}

	if shadowDen > 0 {
		shadowVis = scenesculpt.ClampF64(shadowNum/shadowDen, 0, 1)
	} else {
		shadowVis = 1.0
	}
	return directDiffuse, shadowVis
}

// evalBakeDiffuseLight returns shadow-tested direct diffuse irradiance plus AO-modulated ambient fill.
func evalBakeDiffuseLight(directDiffuse, ambient [3]float64, ao float64) [3]float64 {
	return [3]float64{
		scenesculpt.ClampF64(directDiffuse[0]+ambient[0]*ao, 0, 1),
		scenesculpt.ClampF64(directDiffuse[1]+ambient[1]*ao, 0, 1),
		scenesculpt.ClampF64(directDiffuse[2]+ambient[2]*ao, 0, 1),
	}
}

// evalBakeCombined returns Cycles-style baked direct lighting + AO-modulated ambient + albedo + emissive.
func evalBakeCombined(directDiffuse, ambient, albedo, emissive [3]float64, ao, metal float64) [3]float64 {
	dirScale := 1.0 - 0.15*scenesculpt.ClampF64(metal, 0, 1)
	return [3]float64{
		scenesculpt.ClampF64(albedo[0]*(directDiffuse[0]*dirScale+ambient[0]*ao)+emissive[0], 0, 1),
		scenesculpt.ClampF64(albedo[1]*(directDiffuse[1]*dirScale+ambient[1]*ao)+emissive[1], 0, 1),
		scenesculpt.ClampF64(albedo[2]*(directDiffuse[2]*dirScale+ambient[2]*ao)+emissive[2], 0, 1),
	}
}

// ParseBakeVColorMap validates a -bake-to-vcolor map name (ao, curvature, thickness, combined, or empty).
func ParseBakeVColorMap(spec string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(spec))
	switch s {
	case "", "ao", "curvature", "thickness", "combined":
		return s, nil
	default:
		return "", fmt.Errorf("unknown bake-to-vcolor map %q (valid: ao, curvature, thickness, combined)", spec)
	}
}

// sampleAtlasBufferBilinear samples a linear RGB float32 atlas buffer at UV coordinate (u, v).
func sampleAtlasBufferBilinear(size int, buf []float32, u, v float64) [3]float64 {
	if size <= 0 || len(buf) < size*size*3 {
		return [3]float64{1, 1, 1}
	}
	fx := scenesculpt.ClampF64(u*float64(size)-0.5, 0, float64(size-1))
	fy := scenesculpt.ClampF64(v*float64(size)-0.5, 0, float64(size-1))
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	x1 := min(x0+1, size-1)
	y1 := min(y0+1, size-1)
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	o00 := (y0*size + x0) * 3
	o10 := (y0*size + x1) * 3
	o01 := (y1*size + x0) * 3
	o11 := (y1*size + x1) * 3

	var out [3]float64
	for ch := range 3 {
		c00 := float64(buf[o00+ch])
		c10 := float64(buf[o10+ch])
		c01 := float64(buf[o01+ch])
		c11 := float64(buf[o11+ch])
		top := c00*(1-tx) + c10*tx
		bot := c01*(1-tx) + c11*tx
		out[ch] = scenesculpt.ClampF64(top*(1-ty)+bot*ty, 0, 1)
	}
	return out
}

// applyBakeToVertexColors samples a dilated linear float32 atlas buffer onto each low-poly
// part's COLOR_0 VertexColors attribute at UV0.
func applyBakeToVertexColors(parts []*scenemodel.Part, size int, buf []float32) {
	if len(buf) < size*size*3 {
		return
	}
	for _, p := range parts {
		if p == nil {
			continue
		}
		n := len(p.Mesh.Positions)
		if n == 0 || len(p.Mesh.UVs) != n {
			continue
		}
		vc := make([]math3d.Vec4, n)
		for i := range n {
			uv := p.Mesh.UVs[i]
			c := sampleAtlasBufferBilinear(size, buf, float64(uv.X), float64(uv.Y))
			vc[i] = math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1}
		}
		p.VertexColors = vc
		p.Mesh.Colors = nil
	}
}
