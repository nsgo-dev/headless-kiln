package clispatial

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/smokensgo"
)

type SmokesimResult struct {
	clicore.JSONResult
	// DeviceDoc is where the gas solver ran (-device).
	clicore.DeviceDoc
	File          string  `json:"file,omitempty"`
	Atlas         string  `json:"atlas,omitempty"`
	AtlasFormat   string  `json:"atlasFormat"`
	ImportSidecar string  `json:"importSidecar,omitempty"`
	NormalAtlas   string  `json:"normalAtlas,omitempty"`
	MotionAtlas   string  `json:"motionAtlas,omitempty"`
	MotionRange   float64 `json:"motionRange,omitempty"`
	// SixWayPositive and SixWayNegative are the six-way lightmaps -sixway wrote, described by SixWaySidecar.
	SixWayPositive string `json:"sixWayPositive,omitempty"`
	SixWayNegative string `json:"sixWayNegative,omitempty"`
	SixWaySidecar  string `json:"sixWaySidecar,omitempty"`
	Flow           string `json:"flow"`
	// Solver is the gas solver that ran: sharp or nsgo.
	Solver     string  `json:"solver"`
	View       string  `json:"view"`
	Grid       [3]int  `json:"grid"`
	CellMetres float64 `json:"cellMetres"`
	Frames     int     `json:"frames"`
	Cols       int     `json:"cols"`
	Rows       int     `json:"rows"`
	CellWidth  int     `json:"cellWidth"`
	CellHeight int     `json:"cellHeight"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	FPS        int     `json:"fps"`
	Loop       bool    `json:"loop"`
	LoopFrames int     `json:"loopFrames,omitempty"`
	// Steps are the simulation steps taken, warmup and loop frames included.
	Steps       int     `json:"steps"`
	PeakDensity float64 `json:"peakDensity"`
	GOARCH      string  `json:"goarch"`
	PixelSHA256 string  `json:"pixelSha256,omitempty"`
	MS          int64   `json:"ms"`
	// Volume reports the grids -volume wrote.
	Volume *smokeVolumeReport `json:"volume,omitempty"`

	// NSGo reports the scene -engine nsgo wrote.
	NSGo *smokensgo.Report `json:"nsgo,omitempty"`
}

// parseSmokeSize reads one positive size or a positive x,y,z.
func ParseSmokeSize(s string) ([3]float64, error) {
	if !strings.Contains(s, ",") {
		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil || !(v > 0) || math.IsInf(v, 0) {
			return [3]float64{}, fmt.Errorf("want a positive size or x,y,z, got %q", s)
		}
		return [3]float64{v, v, v}, nil
	}
	v, err := ParseVec3CSV(s)
	if err != nil {
		return v, err
	}
	if v[0] < 0 || v[1] < 0 || v[2] < 0 {
		return v, fmt.Errorf("sizes must be >= 0, got %q", s)
	}
	return v, nil
}

func SrgbToLinear(c uint8) float64 {
	v := float64(c) / 255
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}
