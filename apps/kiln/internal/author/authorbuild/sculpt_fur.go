package authorbuild

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// SculptFurInfo is one coat of fur a sculpt grew: the materials it covers and what it is made of.
type SculptFurInfo struct {
	Materials []string `json:"materials"`
	// Length is the longest the fur is asked to be, in metres of the written model.
	Length float64 `json:"length"`
	furcoat.Stats
}

// furKind is what one coat shares: materials whose fur differs in it grow coats of their own, while length and colour may change within one.
type furKind struct {
	density, clump float64
	comb           [3]float64
	triangles      int
}

// growSculptFur grows the fur the materials of field ask for on sc, its finished, painted and skinned mesh, whose vertices transform moved out of sculpt space. A format without glTF's alpha masks and vertex alphas draws shells as solid skins, so only a .glb has them.
func growSculptFur(ctx context.Context, sc *sceneclothedit1.Scene, field *sceneclothedit2.SculptField, transform math3d.Mat4, format, inPath, name string) ([]SculptFurInfo, []diag.Diagnostic, error) {
	mats := len(field.Materials)
	base := field.Materials[0].Fur
	furs := make([]*scenesculpt.FurCoat, mats)
	wanted := false
	for m := range field.Materials {
		s := &field.Materials[m]
		switch {
		case s.Fur != nil:
			furs[m] = s.Fur
		case base != nil && !s.Lit && !furcoat.BareLook(&s.Mat) && !furcoat.BareName(s.Name):
			furs[m] = base
		}
		if furs[m] != nil && furs[m].Bare {
			furs[m] = nil
		}
		wanted = wanted || furs[m] != nil
	}
	if !wanted {
		return nil, nil, nil
	}
	dropped := func(why, fix string) []diag.Diagnostic {
		return []diag.Diagnostic{{Severity: diag.Warning, Code: diag.CodeSculptFurDropped, Stage: diag.StageExport, File: inPath, Object: name, Message: name + ": " + why, Fix: fix}}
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
	lengthOf := func(f *scenesculpt.FurCoat) float64 {
		if f.Length > 0 {
			return f.Length * scale
		}
		return auto
	}

	// shares is how much of each vertex each material colours.
	d := sc.Built.Drawables[0]
	shares := make([][]float32, len(d.Parts))
	keeps := field.NewKeeps(scenesculpt.BlendColour, 0)
	for pi := range d.Parts {
		p := &d.Parts[pi]
		shares[pi] = make([]float32, mats*len(p.Mesh.Positions))
		if err := scenesculpt.ParallelChunksCtx(ctx, len(p.Mesh.Positions), func(lo, hi int) {
			w := make([]float64, len(field.Prims))
			near := keeps.Cursor()
			for v := lo; v < hi; v++ {
				if v&63 == 0 && ctx.Err() != nil {
					return
				}
				q := inv.TransformPoint(p.Mesh.Positions[v])
				x, y, z := float64(q.X), float64(q.Y), float64(q.Z)
				tag := sc.ShellTag(pi, v)
				sf, keep := near.At(tag, x, y, z)
				sf.BlendOf(keep, x, y, z, 0, w, nil, scenesculpt.BlendColour)
				for _, i := range keep.Prims {
					m := sf.Prims[i].Mat
					// The document's fur covers the fused solid; a separate group, such as an eye, a hat or a collar, has fur only where a material of its own says so.
					if tag != 0 && (m == 0 || field.Materials[m].Fur == nil) {
						continue
					}
					shares[pi][v*mats+m] += float32(w[i])
				}
			}
		}); err != nil {
			return nil, nil, err
		}
	}

	var kinds []furKind
	var longest []float64
	kindOf := make([]int, mats)
	for m, f := range furs {
		kindOf[m] = -1
		if f == nil {
			continue
		}
		k := furKind{f.Density, f.Clump, f.Comb, f.Triangles}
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
	var out []SculptFurInfo
	for at, k := range kinds {
		worn := make([]bool, mats)
		cover := func(pi, v int) furcoat.Cover {
			var c furcoat.Cover
			var most, other, sum float32
			for m, s := range shares[pi][v*mats : (v+1)*mats] {
				if kindOf[m] >= 0 {
					sum += s
				}
				switch {
				case s <= 0 || kindOf[m] < 0:
				case kindOf[m] != at:
					other += s
				default:
					worn[m] = true
					c.Share += float64(s) * lengthOf(furs[m]) / longest[at]
					if s > most {
						most, c.Root, c.Tip = s, furs[m].Root, furs[m].Tip
					}
				}
			}
			c.Bare = float64(min(max(1-sum, 0), 1))
			// What a wide blend of materials leaves of the fur is bare skin.
			if c.Share < 0.05 {
				c.Share = 0
				if other >= 0.05 {
					c.Share = -1
				}
			}
			return c
		}
		st, err := furcoat.Grow(sc.Built, d, cover, furcoat.Options{Length: longest[at], Density: k.density, Clump: k.clump, Variation: furcoat.DefaultVariation, Comb: k.comb, Triangles: k.triangles, Seed: int64(at + 1)})
		if errors.Is(err, furcoat.ErrBare) {
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf("sculpt fur: %w", err)
		}
		info := SculptFurInfo{Length: longest[at], Stats: st}
		for m, yes := range worn {
			if yes {
				info.Materials = append(info.Materials, field.Materials[m].Name)
			}
		}
		out = append(out, info)
	}
	if len(out) == 0 {
		return nil, dropped("nothing that shows wears the sculpt's fur, so the file has none", "put fur on a material the sculpt's primitives use, or on the document for the fused solid"), nil
	}
	return out, nil, nil
}
