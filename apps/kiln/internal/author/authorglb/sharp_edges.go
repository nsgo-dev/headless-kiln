package authorglb

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
)

const (
	// hardEdgeDeg is the angle in degrees from which an edge counts as hard in SharpEdges, and softEdgeDeg the least angle at each side of a bevel.
	hardEdgeDeg = 60
	softEdgeDeg = 20
	// sharpEdgesMin is how many hard edges a model has, and sharpEdgesShare the share of their length left without a bevel, before SharpEdgesFinding speaks: a crate has 12, a wedge or a tile fewer, and the crests of a thread, which no one bevels, are half of a finished bolt's.
	sharpEdgesMin   = 12
	sharpEdgesShare = 0.6
)

// SharpEdges measures the hard edges of a model's rigid parts: how many of them have no bevel, and the share of the length of all hard edges that is theirs, a bevel counting as the hard edge it replaced. Parts with a normal map are left out, since the map can round their edges.
func SharpEdges(sc *sceneclothedit1.Scene) (count int, share float64) {
	if sc == nil || sc.Built == nil {
		return 0, 0
	}
	hardCos, softCos := math.Cos(hardEdgeDeg*math.Pi/180), math.Cos(softEdgeDeg*math.Pi/180)
	skinned := map[string]bool{}
	for _, d := range sc.Built.Drawables {
		if d.Skin != nil {
			skinned[d.Object] = true
		}
	}
	var hard, bevelled float64
	meshes, parts := sceneclothedit3.WorldMeshesParts(sc, "", true)
	for mi, m := range meshes {
		if skinned[m.Object] {
			continue
		}
		type side struct {
			n    cadcore.Vec3
			more bool
		}
		edges := make(map[cadcore.EdgeKey]side, len(m.Tris)*3/2)
		at := func(i int32) cadcore.Vec3 { v := m.Verts[i]; return cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]} }
		// The second triangle of an edge closes it, so the sums run in triangle order.
		for ti, t := range m.Tris {
			if p := parts[mi][ti]; p != nil && p.Material.NormalTexture != nil {
				continue
			}
			a, b, c := at(t[0]), at(t[1]), at(t[2])
			n := b.Sub(a).Cross(c.Sub(a)).Norm()
			if n.LenSq() == 0 {
				continue
			}
			for k := range 3 {
				e := cadcore.MakeEdgeKey(int(t[k]), int(t[(k+1)%3]))
				s, ok := edges[e]
				if !ok {
					edges[e] = side{n: n}
					continue
				}
				if s.more {
					continue
				}
				s.more = true
				edges[e] = s
				l := at(int32(e.A)).Sub(at(int32(e.B))).Len()
				switch cos := s.n.Dot(n); {
				case cos <= hardCos+1e-9:
					hard += l
					count++
				case cos <= softCos:
					bevelled += l / 2
				}
			}
		}
	}
	if hard == 0 {
		return 0, 0
	}
	return count, hard / (hard + bevelled)
}

// SharpEdgesFinding is a hint that most hard edges of the model at path have no bevel, or nil. fix says how to give them one, and gets the model's size in metres.
func SharpEdgesFinding(path string, sc *sceneclothedit1.Scene, fix func(size float64) string) []diag.Diagnostic {
	n, share := SharpEdges(sc)
	if n < sharpEdgesMin || share <= sharpEdgesShare {
		return nil
	}
	bb := cadcore.EmptyBBox()
	meshes, _ := sceneclothedit3.WorldMeshesParts(sc, "", false)
	for _, m := range meshes {
		for _, v := range m.Verts {
			bb.Expand(cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]})
		}
	}
	return []diag.Diagnostic{{
		Severity: diag.Info,
		Code:     diag.CodeEdgesSharp,
		Stage:    diag.StageScene,
		File:     path,
		Message:  fmt.Sprintf("%.0f%% of the length of the model's hard edges has no bevel, so they catch no light and the model looks unfinished up close", 100*share),
		Fix:      fix(bb.Max.Sub(bb.Min).Len()),
	}}
}
