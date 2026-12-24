package raceline

import (
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/vehicle3d"
)

// VehicleTrack is the line as an NSGo Game vehicle3d track named name: its checkpoint gates in order, the first on the start/finish line, and the racing line's stations as the AI's waypoints at their speeds. vehicle3d.NewRaceFromTrack builds the gates' triggers and a one-lap race from it. It fails when the track does not validate, such as with more gates than vehicle3d takes.
func (l *Line) VehicleTrack(name string) (*vehicle3d.Track, error) {
	t := &vehicle3d.Track{Version: vehicle3d.TrackVersion, Name: name}
	for _, cp := range l.Checkpoints {
		t.Checkpoints = append(t.Checkpoints, vehicle3d.CheckpointGate{
			Name:        fmt.Sprintf("gate-%d", cp.Index),
			Center:      f32x3(cp.Position),
			HalfExtents: f32x3(cp.HalfExtents),
			Rotation:    [4]float32{float32(cp.Rotation[0]), float32(cp.Rotation[1]), float32(cp.Rotation[2]), float32(cp.Rotation[3])},
		})
	}
	for _, s := range l.Stations {
		t.RacingLine = append(t.RacingLine, vehicle3d.Waypoint{Position: f32x3(s.Position), TargetSpeed: float32(s.Speed)})
	}
	if err := t.Validate(); err != nil {
		return nil, err
	}
	return t, nil
}

func f32x3(v [3]float64) [3]float32 { return [3]float32{float32(v[0]), float32(v[1]), float32(v[2])} }
