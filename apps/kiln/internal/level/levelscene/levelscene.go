// Package levelscene makes the NSGo Game scene of a level model that kiln spawns and vcams add to when they are given a model instead of a scene.
package levelscene

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Level, Camera and Sun are the ids of the objects New writes.
const (
	Level  = "level"
	Camera = "overview_camera"
	Sun    = "overview_sun"
)

const (
	fov    = 50.0        // degrees, top to bottom
	aspect = 16.0 / 9    // of the view the level is framed in
	pitch  = 0.9         // radians the camera looks down
	margin = 1.05        // room around the level
	turn   = math.Pi / 8 // radians the camera stands off +Z towards +X, so walls along an axis show a side
)

// New is a 3D scene of the level model at model, a slash-separated path, whose bounds are box in Y-up metres, with a current camera that holds the whole level and a sun, so the scene renders before a game brings its own.
func New(name, model string, box math3d.AABB) *sceneformat.SceneDoc {
	lo := [3]float64{float64(box.Min.X), float64(box.Min.Y), float64(box.Min.Z)}
	hi := [3]float64{float64(box.Max.X), float64(box.Max.Y), float64(box.Max.Z)}
	ptr := func(v float64) *float32 { f := round(v); return &f }
	var mid, half [3]float64
	for k := range mid {
		mid[k], half[k] = (lo[k]+hi[k])/2, (hi[k]-lo[k])/2
	}
	sy, cy := math.Sincos(turn)
	sp, cp := math.Sincos(pitch)
	// The camera's axes: right, up, and back towards the camera.
	right, up, back := [3]float64{cy, 0, -sy}, [3]float64{-sp * sy, cp, -sp * cy}, [3]float64{cp * sy, sp, cp * cy}
	tan := math.Tan(fov / 2 * math.Pi / 180)
	dist, near, far := 0.0, math.Inf(1), 0.0
	corners := make([]float64, 0, 8)
	for i := range 8 {
		p := half
		for k := range p {
			if i>>k&1 == 1 {
				p[k] = -p[k]
			}
		}
		z := dot(p, back)
		dist = max(dist, z+math.Abs(dot(p, up))/tan, z+math.Abs(dot(p, right))/(tan*aspect))
		corners = append(corners, z)
	}
	dist = max(dist*margin, 1)
	for _, z := range corners {
		near, far = min(near, dist-z), max(far, dist-z)
	}
	return &sceneformat.SceneDoc{Version: 4, Name: name, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{
		{ID: Level, Model: model},
		{ID: Camera, X: round(mid[0] + back[0]*dist), Y: round(mid[1] + back[1]*dist), PosZ: round(mid[2] + back[2]*dist), RotX: round(-pitch), RotY: round(turn),
			Camera: &sceneformat.Camera3DDoc{FOV: ptr(fov), Near: ptr(max(near/20, 0.01)), Far: ptr(far*4 + 100), Current: true}},
		{ID: Sun, Y: round(hi[1] + 2*half[1] + 1), RotX: -1.1, RotY: 0.4, Light: &sceneformat.LightDoc{Kind: sceneformat.LightDirectional, Intensity: ptr(2)}},
	}}}}
}

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func round(v float64) float32 { return float32(math.Round(v*1e4) / 1e4) }
