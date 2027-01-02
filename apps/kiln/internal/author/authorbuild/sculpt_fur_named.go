package authorbuild

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const (
	// namedFurLeast is the budget of triangles below which a sculpt is a low-poly one, whose look fur would break.
	namedFurLeast = 3000
	// dryRoughness is the least roughness of the skin under fur, which shows where the fur is thin.
	dryRoughness = 0.85
)

// wearNamedFur gives the materials of a sculpt whose name says they are fur, such as fur or belly_fur, the short fur of an animal, unless the sculpt says something about its fur itself. The other materials of the same animal, such as the cream of its belly, wear it too, but not those of a person who wears fur. triangles is the sculpt's budget, 0 for the usual one.
func wearNamedFur(field *sceneclothedit2.SculptField, triangles int) {
	said := field.Materials[0].Fur
	if said != nil && said.Bare || said == nil && triangles > 0 && triangles < namedFurLeast {
		return
	}
	// plain reports whether a material leaves its surface to the fur: it has no fur key, gives off no light, hides nothing behind it and is no cloth, moss or the like.
	plain := func(s *scenesculpt.SculptSurface) bool {
		if s.Look != nil && s.Look.Kind != nil {
			switch s.Look.Kind.Name {
			case scenelook.Plain, "hide", "skin":
			default:
				return false
			}
		}
		m := s.Mat
		m.Roughness, m.Clearcoat = 1, 0
		return s.Fur == nil && !s.Lit && !furcoat.BareName(s.Name) && !furcoat.BareLook(&m)
	}
	var furry []int
	person := false
	for i := 1; i < len(field.Materials); i++ {
		s := &field.Materials[i]
		if furcoat.FurName(s.Name) && plain(s) {
			furry = append(furry, i)
		}
		person = person || furcoat.PersonName(s.Name)
	}
	if len(furry) == 0 {
		return
	}
	dry := func(s *scenesculpt.SculptSurface) {
		s.Mat.Roughness, s.Mat.Clearcoat = max(s.Mat.Roughness, dryRoughness), 0
	}
	if said != nil {
		// The document's fur covers them, however glossy they were meant to be.
		for _, i := range furry {
			dry(&field.Materials[i])
		}
		return
	}
	short := &scenesculpt.FurCoat{Named: true, Clump: furcoat.ShortClump, Comb: scenesculpt.SculptFurComb}
	kin := *short
	kin.Kin = true
	for _, i := range furry {
		field.Materials[i].Fur = short
		dry(&field.Materials[i])
	}
	if person {
		return
	}
	for i := 1; i < len(field.Materials); i++ {
		s := &field.Materials[i]
		if !plain(s) || s.Mat.Roughness < furcoat.GlossyBelow {
			continue
		}
		if furcoat.PawName(s.Name) {
			dry(s)
		} else if furcoat.PeltName(s.Name) {
			s.Fur = &kin
			dry(s)
		}
	}
}

// furLook says of each material of a sculpt whether paint of it is a marking of the fur it lies on and whether it is an eye, a nose, a claw or the like, an eye and a nose, and of each group whether a material named fur is part of it.
type furLook struct {
	marks, furry []bool
	feature      [][3]bool
}

func newFurLook(field *sceneclothedit2.SculptField) *furLook {
	n := len(field.Materials)
	l := &furLook{marks: make([]bool, n), feature: make([][3]bool, n), furry: make([]bool, len(field.Groups))}
	l.marks[0] = true
	for m := 1; m < n; m++ {
		s := &field.Materials[m]
		l.marks[m] = s.Fur == nil && !s.Lit && !furcoat.BareLook(&s.Mat) && !furcoat.BareName(s.Name) || s.Fur != nil && s.Fur.Kin
		l.feature[m] = [3]bool{furcoat.FaceName(s.Name), furcoat.EyeName(s.Name), furcoat.NoseName(s.Name)}
	}
	for i := range field.Prims {
		cp := &field.Prims[i]
		if f := field.Materials[cp.Mat].Fur; cp.Group >= 0 && cp.Op != "paint" && f != nil && f.Named && !f.Kin {
			l.furry[cp.Group] = true
		}
	}
	return l
}

// short is the fur a name grows on sc: as long as suits the furry surface, and flowing away from the nose, or from between the eyes of an animal whose nose has no material.
func (l *furLook) short(sc *sceneclothedit1.Scene, shares [][]float32, features [][][3]float32, wearers []furWearer) furcoat.Options {
	n := len(wearers)
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	// at and of are the sums of the places of each feature and how many there are.
	var at [3][3]float64
	var of [3]float64
	for pi := range sc.Built.Drawables[0].Parts {
		m := &sc.Built.Drawables[0].Parts[pi].Mesh
		for v, p := range m.Positions {
			q := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			for f, s := range features[pi][v] {
				if s > 0.5 {
					at[f], of[f] = scenecore3.Vec3Add(at[f], q), of[f]+1
				}
			}
			sum := float32(0)
			for i, s := range shares[pi][v*n : (v+1)*n] {
				if wearers[i].fur.Named {
					sum += s
				}
			}
			if sum > 0.5 {
				for k, x := range q {
					lo[k], hi[k] = min(lo[k], x), max(hi[k], x)
				}
			}
		}
	}
	o := furcoat.Short(max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2], 1e-3), sculptTriangles(sc))
	o.Comb = scenesculpt.SculptFurComb
	for f := 1; f < 3; f++ {
		if of[f] > 0 {
			o.From = &[3]float64{at[f][0] / of[f], at[f][1] / of[f], at[f][2] / of[f]}
		}
	}
	return o
}

// sculptTriangles is how many triangles the sculpt's mesh has.
func sculptTriangles(sc *sceneclothedit1.Scene) int {
	n := 0
	for pi := range sc.Built.Drawables[0].Parts {
		n += len(sc.Built.Drawables[0].Parts[pi].Mesh.Indices) / 3
	}
	return n
}
