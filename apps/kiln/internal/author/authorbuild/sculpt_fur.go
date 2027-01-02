package authorbuild

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// SculptFurInfo is one coat of fur a sculpt grew: the materials it covers, the groups whose own fur it holds and what it is made of.
type SculptFurInfo struct {
	Materials []string `json:"materials"`
	Groups    []string `json:"groups,omitempty"`
	// Named is whether no fur key asks for the coat but the name of a material, such as fur.
	Named bool `json:"named,omitempty"`
	// Length is the longest the fur is asked to be, in metres of the written model.
	Length float64 `json:"length"`
	furcoat.Stats
}

// furKind is what one coat shares: materials whose fur differs in it grow coats of their own, while length and colour may change within one.
type furKind struct {
	density, clump float64
	ticked, flat   float64
	comb           [3]float64
	strokes        *[][][3]float64
	tie            *[3]float64
	triangles      int
	named          bool
	// cards is whether it is long hair, and group the group whose own it is, -1 for none: how thin a mane is for its length says nothing about the body's.
	cards bool
	group int
}

// furWearer is a material in a group with fur of its own, or anywhere else for group -1, and the fur it wears there, never nil. main is whether that is the document's, which only the fused solid wears.
type furWearer struct {
	mat, group int
	fur        *scenesculpt.FurCoat
	main       bool
}

// furWearers lists who wears fur in field, in the order of the materials, and at gives the index among them of material m in group g of a primitive, which is -1 outside the groups; -1 stands for bare skin.
func furWearers(field *sceneclothedit2.SculptField) (wearers []furWearer, at func(m, g int) int) {
	base := field.Materials[0].Fur
	var furry []int
	slot := make([]int, len(field.Groups)+1)
	for g := range field.Groups {
		if field.Groups[g].Fur != nil {
			furry = append(furry, g)
			slot[g+1] = len(furry)
		}
	}
	wide := len(furry) + 1
	index := make([]int, wide*len(field.Materials))
	for m := range field.Materials {
		s := &field.Materials[m]
		bare := s.Lit || furcoat.BareLook(&s.Mat) || furcoat.BareName(s.Name)
		for k := range wide {
			w := furWearer{mat: m, group: -1, fur: s.Fur, main: s.Fur == nil || m == 0}
			switch {
			case m > 0 && s.Fur != nil && (k == 0 || !s.Fur.Named):
			case k > 0 && !bare:
				w.group, w.main = furry[k-1], false
				w.fur = field.Groups[w.group].Fur
			case m > 0 && bare:
				w.fur = nil
			default:
				w.fur = base
			}
			i := &index[m*wide+k]
			switch {
			case w.fur == nil || w.fur.Bare:
				*i = -1
			case k > 0 && w.group < 0:
				// The material's own fur, or the document's, is the same in every group.
				*i = index[m*wide]
			default:
				*i = len(wearers)
				wearers = append(wearers, w)
			}
		}
	}
	return wearers, func(m, g int) int { return index[m*wide+slot[g+1]] }
}

// growSculptFur grows the fur the materials of field ask for on sc, its finished, painted and skinned mesh, whose vertices transform moved out of sculpt space. Where each coat lies is taken from kept, when that is not nil, if an earlier build laid the same one. A format without glTF's alpha masks and vertex alphas draws shells as solid skins, so only a .glb has them.
func growSculptFur(ctx context.Context, sc *sceneclothedit1.Scene, field *sceneclothedit2.SculptField, transform math3d.Mat4, format, inPath, name string, kept func(kind string) scenesculpt.SculptKept) ([]SculptFurInfo, []diag.Diagnostic, error) {
	wearers, wearer := furWearers(field)
	if len(wearers) == 0 {
		return nil, nil, nil
	}
	// named is whether a material's name alone grows fur, asked whether a key does.
	named, asked := false, false
	for i := range wearers {
		named, asked = named || wearers[i].fur.Named, asked || !wearers[i].fur.Named
	}
	// Paint keeps the fur of what it lies on, unless its material has fur of its own.
	mode, grouped := scenesculpt.BlendColour, slices.ContainsFunc(field.Groups, func(g scenesculpt.CompiledGroup) bool { return g.Fur != nil })
	if !named && (grouped || slices.ContainsFunc(field.Materials[1:], func(s scenesculpt.SculptSurface) bool { return s.Fur != nil })) {
		mode = scenesculpt.BlendGround
	}
	dropped := func(why, fix string) []diag.Diagnostic {
		return []diag.Diagnostic{{Severity: diag.Warning, Code: diag.CodeSculptFurDropped, Stage: diag.StageExport, File: inPath, Object: name, Message: name + ": " + why, Fix: fix}}
	}
	// What nobody asked for is left out without a word, as where the model is too plain for fur.
	if !asked && (format != "glb" || sculptTriangles(sc) < namedFurLeast) {
		return nil, nil, nil
	}
	if format != "glb" {
		return nil, dropped(fmt.Sprintf("an .%s has no alpha-masked shells, so the file leaves out the sculpt's fur", format), "write a .glb to keep it"), nil
	}
	inv, ok := transform.Inverse()
	if !ok {
		return nil, nil, errors.New("sculpt fur: the mesh transform is not invertible")
	}
	// The modifiers scale the mesh alike along every axis, and a length is written in the sculpt's metres.
	scale := math.Hypot(math.Hypot(float64(transform[0]), float64(transform[1])), float64(transform[2]))
	auto := furcoat.AutoLength(sc.Built)
	// shares is how much of each vertex each wearer covers.
	n := len(wearers)
	d := sc.Built.Drawables[0]
	shares := make([][]float32, len(d.Parts))
	// The fur a material's name grows is bare where paint is, such as a painted eye, and kin grow it on the pieces the named ones are part of.
	look := newFurLook(field)
	features := make([][][3]float32, len(d.Parts))
	laid := make([][]layerPlace, len(d.Parts))
	// Hair leaves the thin lines of a face clear, whatever they are painted in. Fur with colours of its own has no picture to draw them in, so they are bare skin there.
	lines := newFaceLines(sc, field, look, inv, scale)
	coloured := slices.ContainsFunc(wearers, func(w furWearer) bool { return w.fur.Root != nil || w.fur.Tip != nil })
	keeps := field.NewKeeps(scenesculpt.BlendColour, 0)
	for pi := range d.Parts {
		p := &d.Parts[pi]
		shares[pi], features[pi] = make([]float32, n*len(p.Mesh.Positions)), make([][3]float32, len(p.Mesh.Positions))
		laid[pi] = make([]layerPlace, len(p.Mesh.Positions))
		if err := scenesculpt.ParallelChunksCtx(ctx, len(p.Mesh.Positions), func(lo, hi int) {
			w, solid := make([]float64, len(field.Prims)), make([]float64, len(field.Prims))
			near := keeps.Cursor()
			for v := lo; v < hi; v++ {
				if v&63 == 0 && ctx.Err() != nil {
					return
				}
				q := inv.TransformPoint(p.Mesh.Positions[v])
				x, y, z := float64(q.X), float64(q.Y), float64(q.Z)
				tag := sc.ShellTag(pi, v)
				sf, keep := near.At(tag, x, y, z)
				sf.BlendOf(keep, x, y, z, 0, w, nil, mode)
				laid[pi][v] = layerAt(tag, sf.Prims, keep.Prims, w, [3]float64{x, y, z})
				wear := func(m, g int, share float64) {
					// Fur would close the gaps between the fingers of a hand, so only a key grows it there.
					if i := wearer(m, g); i >= 0 && g >= 0 && field.Groups[g].Hand != nil && wearers[i].fur.Named {
						return
					}
					// The document's fur covers the fused solid; a separate group, such as an eye, a hat or a collar, has fur only where it or a material of its own says so.
					if i := wearer(m, g); i >= 0 && (tag == 0 || !wearers[i].main && (!wearers[i].fur.Kin || g >= 0 && look.furry[g])) {
						shares[pi][v*n+i] += float32(share)
					}
				}
				under := false
				for _, i := range keep.Prims {
					cp := &sf.Prims[i]
					for f, is := range look.feature[cp.Mat] {
						if is && !lines.is[i] {
							features[pi][v][f] += float32(w[i])
						}
					}
					line := lines.is[i] && w[i] > 0
					if line && coloured {
						continue
					}
					over := line || named && cp.Op == "paint" && w[i] > 0 && look.marks[cp.Mat]
					if !over && (!grouped || cp.Op != "paint" || w[i] == 0 || field.Materials[cp.Mat].Fur != nil && cp.Mat > 0) {
						wear(cp.Mat, int(cp.Group), w[i])
						continue
					}
					// The paint's material lies on whatever groups the solid here is made of.
					if !under {
						under = true
						sf.BlendOf(keep, x, y, z, 0, solid, nil, scenesculpt.BlendUnpainted)
					}
					for _, j := range keep.Prims {
						switch {
						case solid[j] <= 0:
						case over:
							// A marking without fur of its own lies on that of the animal.
							wear(sf.Prims[j].Mat, int(sf.Prims[j].Group), w[i]*solid[j])
						default:
							wear(cp.Mat, int(sf.Prims[j].Group), w[i]*solid[j])
						}
					}
				}
			}
		}); err != nil {
			return nil, nil, err
		}
	}

	var short furcoat.Options
	if named {
		short = look.short(sc, shares, features, wearers)
	}
	lengthOf := func(f *scenesculpt.FurCoat) float64 {
		switch {
		case f.Length > 0:
			return f.Length * scale
		case f.Named:
			return short.Length
		}
		return auto
	}

	var kinds []furKind
	var longest []float64
	kindOf := make([]int, n)
	for m := range wearers {
		f := wearers[m].fur
		k := furKind{f.Density, f.Clump, f.Ticked, f.Flat, f.Comb, f.Strokes, f.Tie, f.Triangles, f.Named, f.Style == scenesculpt.FurShag || f.Tie != nil || f.Style == "" && !f.Named && lengthOf(f) >= furcoat.LongFrom*auto, -1}
		if k.cards {
			k.group = wearers[m].group
		}
		at := 0
		for at < len(kinds) && kinds[at] != k {
			at++
		}
		if at == len(kinds) {
			kinds, longest = append(kinds, k), append(longest, 0)
		}
		kindOf[m] = at
		longest[at] = max(longest[at], lengthOf(f))
	}
	stats, worns := make([]furcoat.Stats, len(kinds)), make([][]bool, len(kinds))
	var long []furcoat.CardCoat
	var longAt []int
	for at, k := range kinds {
		worn := make([]bool, n)
		worns[at] = worn
		cover := func(pi, v int) furcoat.Cover {
			var c furcoat.Cover
			var most, other, sum float32
			for m, s := range shares[pi][v*n : (v+1)*n] {
				sum += s
				switch {
				case s <= 0:
				case kindOf[m] != at:
					other += s
				default:
					worn[m] = true
					c.Share += float64(s) * lengthOf(wearers[m].fur) / longest[at]
					if s > most {
						most, c.Root, c.Tip = s, wearers[m].fur.Root, wearers[m].fur.Tip
					}
				}
			}
			c.Bare = float64(min(max(1-sum, 0), 1))
			c.Face = (k.named || k.cards) && features[pi][v][0] > 0.5
			if !coloured {
				c.Line = lines.near(pi, v, longest[at])
			}
			// What a wide blend of materials leaves of the fur is bare skin.
			if c.Share < 0.05 {
				c.Share = 0
				if other >= 0.05 {
					c.Share = -1
				}
			}
			switch laid[pi][v] {
			case laidOver:
				c.Laid = true
			case laidUnder:
				c.Share = -1
			}
			return c
		}
		o := furcoat.Options{Length: longest[at], Density: k.density, Clump: k.clump, Variation: furcoat.DefaultVariation, Mottle: furcoat.TuftMottle * k.clump, Ticked: k.ticked, Flat: k.flat, Comb: k.comb, Strokes: strokesIn(k.strokes, field.MirAx, transform), Triangles: k.triangles, Seed: int64(at + 1)}
		if k.tie != nil {
			// A tie beside the mirror plane is one of two, as of pigtails.
			for _, s := range strokesIn(&[][][3]float64{{*k.tie}}, field.MirAx, transform) {
				if len(o.Ties) == 0 || s[0] != o.Ties[0] {
					o.Ties = append(o.Ties, s[0])
				}
			}
		}
		if k.named {
			seed := o.Seed
			o = short
			o.Seed = seed
		}
		if kept != nil {
			o.Kept = kept(fmt.Sprintf("fur %d", at))
		}
		if k.cards {
			long, longAt = append(long, furcoat.CardCoat{Cover: cover, Options: o, Body: k.group < 0}), append(longAt, at)
			continue
		}
		st, err := furcoat.Grow(sc.Built, d, cover, o)
		if errors.Is(err, furcoat.ErrBare) {
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf("sculpt fur: %w", err)
		}
		stats[at] = st
	}
	if len(long) > 0 {
		got, err := furcoat.GrowCards(sc.Built, d, long)
		if err != nil {
			return nil, nil, fmt.Errorf("sculpt fur: %w", err)
		}
		for i, st := range got {
			stats[longAt[i]] = st
		}
	}
	var out []SculptFurInfo
	for at, k := range kinds {
		if stats[at].Triangles == 0 {
			continue
		}
		info := SculptFurInfo{Named: k.named, Length: longest[at], Stats: stats[at]}
		for m, yes := range worns[at] {
			if !yes {
				continue
			}
			if name := field.Materials[wearers[m].mat].Name; !slices.Contains(info.Materials, name) {
				info.Materials = append(info.Materials, name)
			}
			if g := wearers[m].group; g >= 0 && !slices.Contains(info.Groups, field.Groups[g].Name) {
				info.Groups = append(info.Groups, field.Groups[g].Name)
			}
		}
		out = append(out, info)
	}
	if len(out) == 0 && !asked {
		return nil, nil, nil
	}
	if len(out) == 0 {
		return nil, dropped("nothing that shows wears the sculpt's fur, so the file has none", "put fur on a material the sculpt's primitives use, or on the document for the fused solid"), nil
	}
	return out, nil, nil
}

// strokesIn are the strokes of a comb in the space of the written model, with their reflections when the sculpt is mirrored across axis, below 0 for none.
func strokesIn(strokes *[][][3]float64, axis int, transform math3d.Mat4) [][][3]float64 {
	if strokes == nil {
		return nil
	}
	var out [][][3]float64
	for _, s := range *strokes {
		for side := range 2 {
			if side == 1 && axis < 0 {
				break
			}
			to := make([][3]float64, len(s))
			for i, p := range s {
				if side == 1 {
					p[axis] *= -1
				}
				q := transform.TransformPoint(math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
				to[i] = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
			}
			out = append(out, to)
		}
	}
	return out
}
