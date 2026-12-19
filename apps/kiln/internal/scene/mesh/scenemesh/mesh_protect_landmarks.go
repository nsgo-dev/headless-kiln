package scenemesh

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ResolveProtectRegions returns regions with every preset replaced by the spheres it finds on b at rest, and the regions that weight nothing (no radius, or a weight of 1 or less) left out. The presets other than head fit autorig's humanoid landmarks to b once, however many of them regions name, and fail when no humanoid stands there.
func ResolveProtectRegions(b *scenemodel.Built, regions []ProtectRegion) ([]ProtectRegion, error) {
	out := make([]ProtectRegion, 0, len(regions))
	var lm map[string]math3d.Vec3
	var front float32
	for _, r := range regions {
		switch r.Preset {
		case "":
			r.Name = ""
			out = append(out, r)
		case ProtectHead:
			if hr, ok := headProtectRegion(b, r.Weight); ok {
				out = append(out, hr)
			}
		case ProtectFace, ProtectHands, ProtectCharacter:
			if lm == nil {
				var err error
				if lm, front, err = humanoidLandmarks(b); err != nil {
					return nil, &ProtectPresetError{Preset: r.Preset, Err: err}
				}
			}
			found := landmarkRegions(r.Preset, lm, front, r.Weight)
			if len(found) == 0 {
				return nil, &ProtectPresetError{Preset: r.Preset, Err: errors.New("the humanoid fit did not see the landmarks it needs, only estimated them from body proportions")}
			}
			out = append(out, found...)
		default:
			return nil, &ProtectPresetError{Preset: r.Preset, Err: fmt.Errorf("unknown preset (want %s)", strings.Join(ProtectPresets, ", "))}
		}
	}
	kept := out[:0]
	for _, r := range out {
		if r.Radius > 0 && r.Weight > 1 {
			kept = append(kept, r)
		}
	}
	return kept, nil
}

// landmarkRegions returns the spheres of preset around the landmarks lm of a character facing front (+1 for +Z, -1 for -Z):
//   - the head, a sphere from the base of the skull past its top, which takes in the hair around it;
//   - the face, a smaller sphere in front of the head's centre, over the eyes, nose and mouth, which an anime face draws with few, sharp features;
//   - each hand, a sphere from the wrist past the tip the fit finds, so the fingers it may stop short of are inside.
//
// character names all four.
func landmarkRegions(preset string, lm map[string]math3d.Vec3, front, weight float32) []ProtectRegion {
	var out []ProtectRegion
	head, okHead := lm["head"]
	top, okTop := lm["headTop"]
	skull := top.Sub(head)
	l := skull.Len()
	if !okHead || !okTop {
		l = 0
	}
	if preset == ProtectCharacter && l > 0 {
		out = append(out, ProtectRegion{Name: "head", Center: head.Add(skull.Scale(0.5)), Radius: 0.65 * l, Weight: weight})
	}
	if (preset == ProtectFace || preset == ProtectCharacter) && l > 0 {
		c := head.Add(skull.Scale(0.4)).Add(math3d.Vec3{Z: front * 0.3 * l})
		out = append(out, ProtectRegion{Name: "face", Center: c, Radius: 0.42 * l, Weight: weight})
	}
	if preset == ProtectHands || preset == ProtectCharacter {
		for _, side := range []string{".L", ".R"} {
			w, okW := lm["wrist"+side]
			tip, okT := lm["handTip"+side]
			hand := tip.Sub(w)
			if hl := hand.Len(); okW && okT && hl > 0 {
				out = append(out, ProtectRegion{Name: "hand" + side, Center: w.Add(hand.Scale(0.6)), Radius: 0.9 * hl, Weight: weight})
			}
		}
	}
	return out
}

// humanoidLandmarks fits autorig's humanoid landmarks to the visible parts of b at their rest world positions, standing along +Y, and returns those the fit detected, leaving out those it only estimated from body proportions, with the way the character faces along Z: +1 for +Z, -1 for -Z.
//
// autorig fits a character facing +Z, and on one facing -Z takes its heels for toes and its right for its left, so the facing is settled first and a character facing -Z is fitted turned half round about Y, its landmarks turned back. The facing is the way the feet reach farther from the ankles, toes reaching farther ahead than heels behind, or +Z when the fit finds no ankles, as under a floor-length dress. The head is no guide: a bun, a ponytail or a hood stands out of the back of the head as a nose does out of the front.
func humanoidLandmarks(b *scenemodel.Built) (map[string]math3d.Vec3, float32, error) {
	var mesh autorig.Mesh
	at := map[*scenemodel.Part]int{}
	ForEachRestWorldVertex(b, func(d *scenemodel.Drawable, pi, _ int, wp math3d.Vec3, _ math3d.Mat4) {
		p := &d.Parts[pi]
		if _, ok := at[p]; !ok {
			at[p] = len(mesh.Positions)
		}
		mesh.Positions = append(mesh.Positions, [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)})
	})
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			base, ok := at[&d.Parts[pi]]
			if !ok {
				continue
			}
			scenecore2.ForEachTriangle(d.Parts[pi].Mesh, func(i0, i1, i2 int) {
				mesh.Triangles = append(mesh.Triangles, [3]int32{int32(base + i0), int32(base + i1), int32(base + i2)})
			})
		}
	}
	lm, err := fitLandmarks(mesh, 1)
	if err != nil || feetReach(mesh, lm) >= 0 {
		return lm, 1, err
	}
	lm, err = fitLandmarks(mesh, -1)
	return lm, -1, err
}

// fitLandmarks fits autorig's humanoid landmarks to mesh, a character facing front along Z, and returns those it detected in mesh's frame. One facing -Z is fitted turned half round about Y, which keeps its left its left.
func fitLandmarks(mesh autorig.Mesh, front float32) (map[string]math3d.Vec3, error) {
	if front < 0 {
		turned := mesh
		turned.Positions = make([][3]float64, len(mesh.Positions))
		for i, p := range mesh.Positions {
			turned.Positions[i] = [3]float64{-p[0], p[1], -p[2]}
		}
		mesh = turned
	}
	fit, err := autorig.Fit(autorig.TemplateHumanoid, mesh, autorig.Options{LandmarksOnly: true})
	if err != nil {
		return nil, fmt.Errorf("no upright humanoid found for the landmarks: %w", err)
	}
	lm := map[string]math3d.Vec3{}
	for _, l := range fit.Landmarks {
		if l.Source == autorig.Estimated {
			continue
		}
		p := math3d.Vec3{X: float32(l.Pos[0]), Y: float32(l.Pos[1]), Z: float32(l.Pos[2])}
		if front < 0 {
			p.X, p.Z = -p.X, -p.Z
		}
		lm[l.Name] = p
	}
	return lm, nil
}

// feetReach is how much farther the feet below the detected ankles of lm reach toward +Z than toward -Z from them, summed over both feet: positive for a character facing +Z, whose toes reach farther ahead of the ankles than its heels behind, negative facing -Z, and 0 without detected ankles.
func feetReach(mesh autorig.Mesh, lm map[string]math3d.Vec3) float64 {
	aL, okL := lm["ankle.L"]
	aR, okR := lm["ankle.R"]
	if !okL || !okR {
		return 0
	}
	// A foot is what lies below its ankle and nearer its ankle than the other one across.
	half := math.Abs(float64(aL.X-aR.X)) / 2
	if !(half > 0) {
		return 0
	}
	var reach float64
	for _, a := range []math3d.Vec3{aL, aR} {
		ahead, behind := 0.0, 0.0
		for _, p := range mesh.Positions {
			if p[1] >= float64(a.Y) || math.Abs(p[0]-float64(a.X)) >= half {
				continue
			}
			dz := p[2] - float64(a.Z)
			ahead, behind = max(ahead, dz), max(behind, -dz)
		}
		reach += ahead - behind
	}
	return reach
}
