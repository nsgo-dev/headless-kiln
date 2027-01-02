package sceneinspect

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// glintRoughness is the roughness up to which a surface mirrors a lamp so sharply that the light inside it shows as a spot of its own.
const glintRoughness = 0.2

// maxLamp is the diagonal in metres of the largest glowing mesh that counts as a lamp around a light, so that a house with lit windows does not.
const maxLamp = 2

// lampGlint reports a light inside a glowing lamp that the camera sees in a smooth floor or a sheet of water as a hard white spot, since a light has no size to spread its highlight over, where the lamp's own reflection belongs.
func (in *Inspector) lampGlint() {
	if in.cam == nil {
		return
	}
	eye4 := in.cam.Eye()
	if eye4.W == 0 {
		return
	}
	eye := math3d.Vec3{X: eye4.X / eye4.W, Y: eye4.Y / eye4.W, Z: eye4.Z / eye4.W}
	var mirrors, lamps []*scenescatter.DrawInfo
	for i := range in.draws {
		d := &in.draws[i]
		smooth, glows := false, false
		for pi := range d.D.Parts {
			m := &d.D.Parts[pi].Material
			smooth = smooth || mirrorsLamps(m)
			glows = glows || m.Emissive != (math3d.Vec3{})
		}
		if smooth && in.frustum.IntersectsAABB(d.Box) {
			mirrors = append(mirrors, d)
		}
		if glows {
			lamps = append(lamps, d)
		}
	}
	if len(mirrors) == 0 || len(lamps) == 0 {
		return
	}
	mirror := ""
	if !in.S.Built.Environment.HasSSR {
		mirror = "; add ssr: {} to the environment too, without which only -renderer pathtrace shows the lamps in it"
	}
	for _, m := range mirrors {
		var lights []string
		var jm []math3d.Mat4
		for pi := range m.D.Parts {
			part := &m.D.Parts[pi]
			if !mirrorsLamps(&part.Material) {
				continue
			}
			var world []math3d.Vec3
			for _, l := range in.S.Built.Lights {
				if k := l.Doc.Kind; (k != sceneformat.LightPoint && k != sceneformat.LightSpot) || l.Doc.SpecularCut() == 1 || slices.Contains(lights, l.Object) {
					continue
				}
				if l.Node == nil || !l.Node.EffectiveVisible() || !l.Node.EffectiveEnabled() || !render3d.LightMatchesLayer(l.Doc.LightMask, drawLayer(m.D)) {
					continue
				}
				p := l.Node.WorldTransform().Pos
				if !insideAny(lamps, p) {
					continue
				}
				if world == nil {
					world = scenecore6.PartWorldPositions(m.D, pi, &jm)
				}
				if !liesFlat(world) {
					break
				}
				if at, ok := mirroredIn(world, part.Mesh.Indices, p, eye); ok && in.frustum.ContainsPoint(at) && !in.blocked(at, eye, nil) && !in.blocked(at, p, &l.Doc) {
					lights = append(lights, l.Object)
				}
			}
		}
		if len(lights) == 0 {
			continue
		}
		msg := fmt.Sprintf("light %q shines inside a lamp, and %s shows it as a hard white spot instead of the lamp's shape", lights[0], scenescatter.CasterLabel(m))
		if n := len(lights); n > 1 {
			msg = fmt.Sprintf("%d lights (%s) shine inside lamps, and %s shows each as a hard white spot instead of the lamp's shape", n, listFew(lights), scenescatter.CasterLabel(m))
		}
		in.Add(lights[0], "light", diag.Warning, diag.CodeLampGlint, msg,
			fmt.Sprintf("give %q layers: 2 and the lights lightMask: 1, so that it reflects only the lamps; when it is one mesh with the ground, set specular: 0 on the lights and let the lamps glow more%s", m.Owner.Id, mirror))
	}
}

// mirrorsLamps reports whether m, or a clear coat over it, is smooth enough to show a lamp's shape.
func mirrorsLamps(m *scenemodel.Material) bool {
	return !m.Unlit && m.MetallicRoughnessTexture == nil && m.RoughnessTexture == nil && m.Roughness <= glintRoughness || m.Clearcoat > 0.5 && m.ClearcoatRoughnessTexture == nil && m.ClearcoatRoughness <= glintRoughness
}

// liesFlat reports whether the points are those of a floor or a sheet of water: at least half a metre wide, and hardly any height.
func liesFlat(pos []math3d.Vec3) bool {
	b := math3d.AABBEmpty()
	for _, p := range pos {
		b = b.ExpandPoint(p)
	}
	size := b.Size()
	wide := max(size.X, size.Z)
	return wide >= 0.5 && size.Y <= 0.1*wide
}

// listFew names up to four of the ids.
func listFew(ids []string) string {
	if len(ids) > 4 {
		return strings.Join(ids[:3], ", ") + fmt.Sprintf(" and %d more", len(ids)-3)
	}
	return strings.Join(ids, ", ")
}

func drawLayer(d *scenemodel.Drawable) uint32 {
	if d.LightMask != 0 {
		return d.LightMask
	}
	return d.Node.Layer
}

// blocked reports whether something solid stands between a point on a surface and another point, counting only what casts shadows when the way is that of a light, which shines through its own lamp when it has no shadows.
func (in *Inspector) blocked(from, to math3d.Vec3, light *sceneformat.LightDoc) bool {
	way := to.Sub(from)
	dist := way.Len()
	// Clear of the surface itself, and of a neighbour that lies on it.
	start, end := float64(min(0.01, dist/4)), float64(dist)*0.999
	ray := math3d.Ray{Origin: from, Dir: way.Scale(1 / dist)}
	for i := range in.draws {
		d := &in.draws[i]
		if light != nil && (!d.D.Shadow.CastsShadow() || !light.Shadows && scenescatter.StrictlyInside(d.Box, to)) {
			continue
		}
		if near, _, ok := ray.IntersectAABB(d.Box); !ok || float64(near) > end {
			continue
		}
		s := in.surface(i)
		for at := start; ; {
			hit := s.tree().Raycast(wide(from), wide(ray.Dir), at, end)
			if !hit.Hit {
				break
			}
			if t := &s.tris[hit.TriIndex]; !t.holes && !t.clear {
				return true
			}
			at = hit.Dist + 1e-4
		}
	}
	return false
}

func insideAny(draws []*scenescatter.DrawInfo, p math3d.Vec3) bool {
	for _, d := range draws {
		b := d.Box
		if p.X > b.Min.X && p.X < b.Max.X && p.Y > b.Min.Y && p.Y < b.Max.Y && p.Z > b.Min.Z && p.Z < b.Max.Z && b.Size().Len() < maxLamp {
			return true
		}
	}
	return false
}

// mirroredIn returns the point of the triangles at which a viewer at eye sees p mirrored, if there is one.
func mirroredIn(pos []math3d.Vec3, idx []uint32, p, eye math3d.Vec3) (math3d.Vec3, bool) {
	for i := 0; i+2 < len(idx); i += 3 {
		a, b, c := pos[idx[i]], pos[idx[i+1]], pos[idx[i+2]]
		n := b.Sub(a).Cross(c.Sub(a))
		area := n.Len()
		if !(area > 1e-12) {
			continue
		}
		n = n.Scale(1 / area)
		up, ue := n.Dot(p.Sub(a)), n.Dot(eye.Sub(a))
		if !(up*ue > 0) {
			continue
		}
		// Where the line from the eye to p's image behind the plane meets it.
		at := eye.Add(p.Sub(n.Scale(2 * up)).Sub(eye).Scale(ue / (ue + up)))
		if n.Dot(b.Sub(a).Cross(at.Sub(a))) >= 0 && n.Dot(c.Sub(b).Cross(at.Sub(b))) >= 0 && n.Dot(a.Sub(c).Cross(at.Sub(c))) >= 0 {
			return at, true
		}
	}
	return math3d.Vec3{}, false
}
