package cligen

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// gripper gives the weapon in the .glb file at path, size bytes long, the socket_grip node a hand holds it by, and returns its size after. fs holds the flags it was made with.
type gripper func(path string, size int, fs *flag.FlagSet) (int, error)

// bladed are the mesh generators of weapons and tools held by a handle or a shaft, which their shape shows.
var bladed = []string{"sword", "greatsword", "katana", "dagger", "axe", "hammer", "mace", "flail", "halberd", "scythe", "spear", "staff", "torch"}

// gunGrips are where the trigger hand holds each style of the guns and crossbows: how far ahead of the butt and above the middle of the butt's end, in metres at -scale 1. A style that is a set, a stand or a mount has none.
var gunGrips = map[string]map[string][2]float64{
	"flintlock": {"blunderbuss": {0.185, 0.050}, "double": {0.077, 0.045}, "musket": {0.327, 0.053}, "pistol": {0.075, 0.047}, "steampunk": {0.084, 0.050}},
	"revolver":  {"magnum": {0.042, 0.046}, "snubnose": {0.033, 0.032}, "tactical": {0.038, 0.043}, "topbreak": {0.043, 0.039}, "western": {0.042, 0.041}},
	"shotgun":   {"double": {0.263, 0.046}, "drum": {0.260, -0.066}, "pump": {0.263, 0.045}, "sawedoff": {0.090, 0.046}, "scifi": {0.285, -0.073}, "tactical": {0.306, -0.046}},
	"rifle":     {"bullpup": {0.348, -0.081}, "carbine": {0.287, -0.059}, "lever": {0.262, 0.045}, "scifi": {0.290, -0.062}, "sniper": {0.296, -0.006}},
	"plasmagun": {"cannon": {0.157, -0.168}, "pistol": {0.049, -0.029}, "rifle": {0.331, -0.079}},
	"railgun":   {"rifle": {0.573, -0.079}},
	"crossbow":  {"arbalest": {0.219, 0.024}, "gothic": {0.203, 0.030}, "pistol": {0.055, -0.019}, "repeating": {0.106, -0.146}, "tactical": {0.289, -0.024}},
	"bow":       {"crossbow": {0.218, 0.025}},
}

// aimedAlongZ are the generators of gunGrips whose models point along +Z; the others point along +X.
var aimedAlongZ = []string{"railgun", "crossbow", "bow"}

// gripOf returns the gripper of the generator kind of family, nil when it makes nothing a hand holds as a weapon.
func gripOf(family, kind string) gripper {
	if family != Mesh {
		return nil
	}
	_, gun := gunGrips[kind]
	if !gun && kind != "weapon" && kind != "shield" && !slices.Contains(bladed, kind) {
		return nil
	}
	return func(path string, size int, fs *flag.FlagSet) (int, error) {
		value := func(name string) string {
			if f := fs.Lookup(name); f != nil {
				return f.Value.String()
			}
			return ""
		}
		of, style := kind, value("style")
		if kind == "weapon" {
			if of = value("type"); of == "kit" {
				of = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			}
		}
		if onStand(of, style) || value("stand") == "true" || value("rack") == "true" {
			return size, nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return 0, err
		}
		doc, err := modelfile.Load(data, nil)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", path, err)
		}
		tris, socket := animbvh.PropTriangles(doc, -1)
		if socket != nil || len(tris) == 0 {
			return size, nil
		}
		scale := 1.0
		if _, err := fmt.Sscan(value("scale"), &scale); err != nil || !(scale > 0) {
			scale = 1
		}
		var at math3d.Mat4
		var ok bool
		if of == "shield" {
			at, ok = strapOf(doc)
		} else {
			at, ok = gripAt(of, style, scale, tris)
		}
		if !ok {
			return size, nil
		}
		pos, rot, _, ok := at.Decompose()
		if !ok {
			return size, nil
		}
		out, _, err := authorcrowd.UpsertSockets(data, []authormeshislands.SocketSpec{{
			Name:          animbvh.GripSocket,
			LocalPosition: [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)},
			LocalRotation: [4]float64{float64(rot.X), float64(rot.Y), float64(rot.Z), float64(rot.W)},
			HasQuat:       true,
		}})
		if err != nil {
			return 0, fmt.Errorf("%s: %w", path, err)
		}
		return len(out), mediaexr.WriteFile(path, out)
	}
}

// onStand reports whether style is one of kind's that shows the weapon on a stand or a wall, or shows several.
func onStand(kind, style string) bool {
	switch style {
	case "stand", "display", "pedestal", "rack", "daisho", "kama":
		return true
	}
	return kind == "torch" && style != "handheld" && style != ""
}

// gripAt returns the socket_grip of the weapon tris of kind and style, its +Y toward the index finger and its +Z toward the knuckles, and false when it has none.
func gripAt(kind, style string, scale float64, tris [][3][3]float64) (math3d.Mat4, bool) {
	if at, ok := gunGrips[kind][style]; ok {
		tris = animbvh.LargestPiece(tris)
		aim, turn := 0, float32(math.Pi/2)
		if slices.Contains(aimedAlongZ, kind) {
			aim, turn = 2, 0
		}
		lo, hi := extent(tris, aim)
		bottom, top := math.Inf(1), math.Inf(-1)
		for _, tri := range tris {
			for _, p := range tri {
				if p[aim] < lo+0.03*(hi-lo) {
					bottom, top = min(bottom, p[1]), max(top, p[1])
				}
			}
		}
		var o [3]float64
		o[aim], o[1] = lo+at[0]*scale, (bottom+top)/2+at[1]*scale
		return math3d.TRS(math3d.Vec3{X: float32(o[0]), Y: float32(o[1]), Z: float32(o[2])}, math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, turn), math3d.Vec3One()), true
	}
	if kind == "bow" {
		return math3d.Mat4Identity(), true // its origin lies in the riser
	}
	return animbvh.HandleSocket(tris)
}

// strapOf returns the socket_grip on the strap behind a shield whose face looks along +Z: the middle of its upright bar, or of the upper of a kite's two level ones, which a left fist holds with the index finger toward the middle of the body.
func strapOf(doc *gltf.Document) (math3d.Mat4, bool) {
	var lo, hi [3]float64
	found := false
	for ni := range doc.Nodes {
		n := &doc.Nodes[ni]
		if n.Mesh < 0 {
			continue
		}
		for _, pr := range doc.Meshes[n.Mesh].Primitives {
			if pr.Material < 0 || pr.Material >= len(doc.Materials) || doc.Materials[pr.Material].Name != "shield_grip" {
				continue
			}
			for _, v := range pr.Positions {
				w := n.WorldMatrix.TransformPoint(v)
				for k, x := range [3]float64{float64(w.X), float64(w.Y), float64(w.Z)} {
					if !found {
						lo[k], hi[k] = x, x
					}
					lo[k], hi[k] = min(lo[k], x), max(hi[k], x)
				}
				found = true
			}
		}
	}
	if !found {
		return math3d.Mat4{}, false
	}
	// The bar is half as thick as an upright one is wide, and that far behind its posts.
	const bar = 0.014
	at, turn := math3d.Vec3{X: float32((lo[0] + hi[0]) / 2), Y: float32((lo[1] + hi[1]) / 2), Z: float32(lo[2] + bar/2)}, math3d.QuatIdentity()
	if hi[0]-lo[0] > hi[1]-lo[1] {
		at.Y, turn = float32(hi[1]-bar), math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math.Pi/2)
	}
	return math3d.TRS(at, turn, math3d.Vec3One()), true
}

// extent returns the least and the greatest coordinate of tris along axis.
func extent(tris [][3][3]float64, axis int) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, tri := range tris {
		for _, p := range tri {
			lo, hi = min(lo, p[axis]), max(hi, p[axis])
		}
	}
	return lo, hi
}
