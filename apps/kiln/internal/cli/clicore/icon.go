package clicore

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaachieve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

const (
	IconDefaultSize = 256
	IconMinSize     = 16
	IconMaxSize     = 4096
	IconMaxOutline  = 32
)

type IconEntry struct {
	Input     string  `json:"input"`
	Output    string  `json:"output"`
	Size      int     `json:"size"`
	FillRatio float64 `json:"fillRatio"`
	PixelHash string  `json:"pixelHash"`
}

type IconResult struct {
	JSONResult
	Input        string      `json:"input"`
	Output       string      `json:"output,omitempty"`
	OutDir       string      `json:"outDir,omitempty"`
	Size         int         `json:"size"`
	Yaw          float64     `json:"yaw"`
	Pitch        float64     `json:"pitch"`
	Roll         float64     `json:"roll,omitempty"`
	Pad          float64     `json:"pad"`
	Trim         bool        `json:"trim"`
	Outline      int         `json:"outline,omitempty"`
	OutlineColor string      `json:"outlineColor,omitempty"`
	DropShadow   bool        `json:"dropShadow,omitempty"`
	Rarity       string      `json:"rarity"`
	StudioPreset string      `json:"studioPreset"`
	FillRatio    float64     `json:"fillRatio,omitempty"`
	PixelHash    string      `json:"pixelHash,omitempty"`
	Count        int         `json:"count,omitempty"`
	Icons        []IconEntry `json:"icons,omitempty"`
	DeviceDoc
	GOARCH string `json:"goarch"`
}

// iconCamera builds an auto-framed perspective camera at spherical yaw/pitch with an optional roll around the view axis.
func IconCamera(bounds math3d.AABB, yawDeg, pitchDeg, rollDeg, fovDeg float64) *scene3d.Camera {
	cam := scenecore7.OrbitCamera(bounds, float32(yawDeg), float32(pitchDeg), 0, float32(fovDeg), 1.0)
	if rollDeg == 0 {
		return cam
	}
	azRad := float64(math3d.DegToRad(float32(yawDeg)))
	elRad := float64(math3d.DegToRad(float32(pitchDeg)))
	cosE, sinE := math.Cos(elRad), math.Sin(elRad)
	sinA, cosA := math.Sin(azRad), math.Cos(azRad)
	dir := math3d.Vec3{X: float32(cosE * sinA), Y: float32(sinE), Z: float32(cosE * cosA)}.Norm()

	baseUp := math3d.Vec3{Y: 1}
	if math.Abs(float64(dir.Y)) > 0.995 {
		if dir.Y > 0 {
			baseUp = math3d.Vec3{Z: -1}
		} else {
			baseUp = math3d.Vec3{Z: 1}
		}
	}
	forward := dir.Scale(-1).Norm()
	right := forward.Cross(baseUp).Norm()
	camUp := right.Cross(forward).Norm()

	rollRad := float64(math3d.DegToRad(float32(rollDeg)))
	cosR, sinR := float32(math.Cos(rollRad)), float32(math.Sin(rollRad))
	rolledUp := camUp.Scale(cosR).Add(right.Scale(sinR)).Norm()
	cam.LookAt(bounds.Center(), rolledUp)
	return cam
}

// AchievementResult is the -json document of kiln icon -achievement: achievements.json plus the run's directory and device.
type AchievementResult struct {
	JSONResult
	Manifest string `json:"manifest"`
	OutDir   string `json:"outDir"`
	mediaachieve.Output
	DeviceDoc
}

// IconCatalogEntry is one item of kiln icon -catalog: its model, the asset: URI its icon has and the file written there; SharedWith names the earlier item whose icon it shares, which was baked once.
type IconCatalogEntry struct {
	ID         string  `json:"id"`
	Model      string  `json:"model"`
	Icon       string  `json:"icon"`
	Output     string  `json:"output"`
	SharedWith string  `json:"sharedWith,omitempty"`
	FillRatio  float64 `json:"fillRatio,omitempty"`
	PixelHash  string  `json:"pixelHash,omitempty"`
}

// IconCatalogResult is the -json document of kiln icon -catalog: every baked item, the ids of items without a model, and the rewritten catalog.
type IconCatalogResult struct {
	JSONResult
	Catalog   string             `json:"catalog"`
	OutDir    string             `json:"outDir"`
	Size      int                `json:"size"`
	Rarity    string             `json:"rarity"`
	Count     int                `json:"count"`
	Items     []IconCatalogEntry `json:"items"`
	Missing   []string           `json:"missing"`
	Rewrite   string             `json:"rewrite,omitempty"`
	Rewritten int                `json:"rewritten,omitempty"`
	DeviceDoc
	GOARCH string `json:"goarch"`
}
