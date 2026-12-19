package osmcity

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Attribution is the credit OpenStreetMap's licence asks for wherever its data is used, which kiln osm records beside every file it writes.
const (
	AttributionAuthor  = "OpenStreetMap contributors"
	AttributionLicense = "ODbL-1.0"
	AttributionSource  = "https://www.openstreetmap.org/copyright"
	AttributionNotice  = "© OpenStreetMap contributors. Map data is available under the Open Database License (ODbL) 1.0: https://opendatacommons.org/licenses/odbl/1-0/"
)

// Scene returns an NSGo Game scene drawing each of the result's models, named by files from the scene's directory, under a sun, framed by a camera looking over the map from the south-east.
func (r *Result) Scene(name string, files map[string]string) *sceneformat.SceneDoc {
	rep := r.Report
	cx, cz := (rep.Min[0]+rep.Max[0])/2, (rep.Min[1]+rep.Max[1])/2
	size := math.Max(50, math.Max(rep.Max[0]-rep.Min[0], rep.Max[1]-rep.Min[1]))
	cy := 0.0
	if t := rep.Ground; t != nil {
		cy = (t.MinY + t.MaxY) / 2
	}
	dir := normalize([3]float64{0.55, 0.62, 0.56})
	dist := size * 1.15
	cam := [3]float64{cx + dir[0]*dist, cy + dir[1]*dist, cz + dir[2]*dist}
	to := [3]float64{cx - cam[0], cy - cam[1], cz - cam[2]}
	yaw := math.Atan2(-to[0], -to[2])
	pitch := math.Atan2(to[1], math.Hypot(to[0], to[2]))
	f32 := func(v float64) float32 { return float32(math.Round(v*1000) / 1000) }
	ptr := func(v float32) *float32 { return &v }

	objects := []sceneformat.ObjectDoc{
		{
			ID: "camera", X: f32(cam[0]), Y: f32(cam[1]), PosZ: f32(cam[2]), RotX: f32(pitch), RotY: f32(yaw),
			Camera: &sceneformat.Camera3DDoc{FOV: ptr(45), Near: ptr(f32(math.Max(0.3, dist/3000))), Far: ptr(f32(dist * 6)), Current: true},
		},
		{
			ID: "sun", Y: f32(cy + size), RotX: -0.95, RotY: 0.75,
			Light: &sceneformat.LightDoc{Kind: sceneformat.LightDirectional, Color: "#fff2df", Intensity: ptr(2.6), Shadows: true},
		},
		{
			ID: "sky_fill", Y: f32(cy + size), RotX: -0.4, RotY: -2.3,
			Light: &sceneformat.LightDoc{Kind: sceneformat.LightDirectional, Color: "#cddcff", Intensity: ptr(0.7)},
		},
	}
	for _, key := range ModelOrder {
		if f, ok := files[key]; ok {
			objects = append(objects, sceneformat.ObjectDoc{ID: key, Model: f})
		}
	}
	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    name,
		Environment: &sceneformat.EnvironmentDoc{
			Sky:              &sceneformat.SkyDoc{Kind: "gradient", Zenith: "#7fa3c9", Horizon: "#c8d4df", Ground: "#a9ad9c"},
			AmbientIntensity: ptr(0.35),
		},
		Layers: []sceneformat.LayerDoc{{Name: "main", Objects: objects}},
	}
}
