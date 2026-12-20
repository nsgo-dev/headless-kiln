package spriteshatter

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritephysics"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// EngineNSGo is the -engine value of NSGo Game files.
const EngineNSGo = "nsgo"

// DefaultSpeed is the speed in pixels per second a shard of the mean shard mass flies off at.
const DefaultSpeed = 120.0

// Momentum is the momentum, in mass times pixels per second, every shard gets along its Impulse so that a shard of the mean shard mass flies off at speed: the same push for each, so light shards fly faster than heavy ones.
func (r *Result) Momentum(speed float64) float64 {
	if len(r.Shards) == 0 {
		return 0
	}
	total := 0.0
	for _, s := range r.Shards {
		total += s.Mass
	}
	return round4(speed * total / float64(len(r.Shards)))
}

// Velocity is the velocity in pixels per second, y down, that momentum along the shard's Impulse gives it: momentum × Impulse / Mass.
func (s Shard) Velocity(momentum float64) [2]float64 {
	if s.Mass <= 0 {
		return [2]float64{}
	}
	return [2]float64{round4(momentum * s.Impulse[0] / s.Mass), round4(momentum * s.Impulse[1] / s.Mass)}
}

// NSGoSheet describes the shards as spritephysics frames of an atlas of atlasW x atlasH whose frames[name] is each shard's rectangle: untrimmed W x H frames pivoted at the shard's centre of mass, its pieces as the frame's shapes, so spritephysics.EncodeNSGoAtlas writes them as NSGo Game reads them.
func (r *Result) NSGoSheet(frames map[string]mediasprite.SpriteRect, atlasW, atlasH int) (*spritephysics.Sheet, error) {
	sheet := &spritephysics.Sheet{Version: 1, Width: atlasW, Height: atlasH, PieceVerts: spritephysics.MaxPieceVerts}
	for _, s := range r.Shards {
		fr, ok := frames[s.Name]
		if !ok || fr.W != s.W || fr.H != s.H {
			return nil, fmt.Errorf("nsgo: shard %s is %dx%d but its atlas frame is %+v", s.Name, s.W, s.H, fr)
		}
		pivot := [2]float64{s.Pivot[0] - float64(s.X), s.Pivot[1] - float64(s.Y)}
		f := spritephysics.FrameShapes{Name: s.Name, X: fr.X, Y: fr.Y, W: s.W, H: s.H, SourceW: s.W, SourceH: s.H, Pivot: pivot, Empty: len(s.Pieces) == 0}
		if len(s.Pieces) > 0 {
			var p spritephysics.Polygon
			for _, piece := range s.Pieces {
				loop := make([][2]float64, len(piece))
				for i, v := range piece {
					loop[i] = [2]float64{v[0] + pivot[0], v[1] + pivot[1]}
				}
				p.Pieces = append(p.Pieces, loop)
			}
			f.Polygons = []spritephysics.Polygon{p}
		}
		sheet.Frames = append(sheet.Frames, f)
	}
	return sheet, nil
}

// EncodeNSGoScene writes an NSGo Game 2D scene named name the size of the sprite, an object per shard of sheet (from NSGoSheet) with its origin at the shard's centre of mass where it lies on the sprite, so at rest the shards rebuild it. A shard with collider pieces is a dynamic body2d of its mass moving at its Velocity of momentum, with a collider2d of shape sprite; one without is a plain sprite. NSGo Game collides a dynamic sprite body on the convex hull of its pieces rather than each piece (nsgo-game v0.7.0 pkg/sceneformat/physics.go:1272 and physics_sprite.go:168, https://github.com/nsgo-dev/nsgo-game/issues/4231), so a shard concave in the sprite's outline collides a little wider than its pixels.
func (r *Result) EncodeNSGoScene(sheet *spritephysics.Sheet, name, atlas string, momentum float64) ([]byte, error) {
	if len(sheet.Frames) != len(r.Shards) {
		return nil, fmt.Errorf("nsgo: %d frames for %d shards", len(sheet.Frames), len(r.Shards))
	}
	var objects []sceneformat.ObjectDoc
	for i, s := range r.Shards {
		var body map[string]any
		if len(s.Pieces) > 0 {
			// NSGo Game builds a dynamic body of mass 0 as a static one, so a shard whose mass rounds to 0 would hang in the air.
			if s.Mass <= 0 {
				return nil, fmt.Errorf("nsgo: shard %s has mass %v; raise -mass", s.Name, s.Mass)
			}
			v := s.Velocity(momentum)
			body = map[string]any{"kind": spritephysics.BodyDynamic, "mass": s.Mass, "vx": v[0], "vy": v[1]}
		}
		objects = append(objects, spritephysics.NSGoObject(sheet.Frames[i], s.Pivot[0], s.Pivot[1], atlas, body))
	}
	return spritephysics.EncodeNSGoObjects(name, float64(r.Width), float64(r.Height), objects)
}
