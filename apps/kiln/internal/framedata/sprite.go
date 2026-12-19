package framedata

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
)

// Phases a sprite frame can be in.
const (
	PhaseStartup  = "startup"
	PhaseActive   = "active"
	PhaseRecovery = "recovery"
)

// ReadAtlas decodes a kiln sprite atlas in Kiln's format (-atlas-format kiln); TexturePacker's, whose frames are keyed by name, is refused.
func ReadAtlas(data []byte) (*spritesheet.Atlas, error) {
	var probe struct {
		Frames json.RawMessage `json:"frames"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, fmt.Errorf("sprite atlas: %w", err)
	}
	if t := bytes.TrimSpace(probe.Frames); len(t) == 0 || t[0] != '[' {
		return nil, errors.New("sprite atlas: not in Kiln's format; bake the sheet with kiln sprite -atlas-format kiln")
	}
	var a spritesheet.Atlas
	if err := json.Unmarshal(data, &a); err != nil {
		return nil, fmt.Errorf("sprite atlas: %w", err)
	}
	return &a, nil
}

// AnnotateAtlas writes the report's windows into the atlas's frames of the same clips, classified by the time each frame poses at the atlas's fps, and returns the clips it wrote; an atlas of one clip takes a report of one move whatever their names.
func AnnotateAtlas(a *spritesheet.Atlas, rep *Report) ([]string, error) {
	if a.FPS < 1 || len(a.Clips) == 0 {
		return nil, errors.New("sprite atlas: the sheet has no -anim clips")
	}
	move := func(name string) *Move {
		for i := range rep.Moves {
			if rep.Moves[i].Clip == name {
				return &rep.Moves[i]
			}
		}
		if len(a.Clips) == 1 && len(rep.Moves) == 1 {
			return &rep.Moves[0]
		}
		return nil
	}
	var done []string
	for ci := range a.Clips {
		c := &a.Clips[ci]
		m := move(c.Name)
		if m == nil {
			continue
		}
		hasHits := len(m.hits) > 0
		active := make([]bool, c.Frames)
		inv := make([]bool, c.Frames)
		for n := 1; n <= c.Frames; n++ {
			t := float64(n-1) / float64(a.FPS)
			active[n-1] = hasHits && inSpans(m.hits, t)
			inv[n-1] = inSpans(m.iframes, t)
		}
		fd := &spritesheet.ClipFrameData{Windows: [][2]int{}, Invulnerable: [][2]int{}}
		for _, w := range runs(active) {
			fd.Windows = append(fd.Windows, [2]int{w.First + 1, w.Last + 1})
		}
		for _, w := range runs(inv) {
			fd.Invulnerable = append(fd.Invulnerable, [2]int{w.First + 1, w.Last + 1})
		}
		if len(fd.Windows) > 0 {
			fd.Startup = fd.Windows[0][0] - 1
			fd.Recovery = c.Frames - fd.Windows[len(fd.Windows)-1][1]
			for _, on := range active {
				if on {
					fd.Active++
				}
			}
		}
		c.FrameData = fd
		for i := range a.Frames {
			f := &a.Frames[i]
			if f.Clip != c.Name || f.Frame < 1 || f.Frame > c.Frames {
				continue
			}
			f.Phase, f.Invulnerable = "", inv[f.Frame-1]
			if len(fd.Windows) > 0 {
				switch {
				case active[f.Frame-1]:
					f.Phase = PhaseActive
				case f.Frame <= fd.Startup:
					f.Phase = PhaseStartup
				default:
					// After the last hit, or between two hits of a multi-hit move.
					f.Phase = PhaseRecovery
				}
			}
		}
		done = append(done, c.Name)
	}
	if len(done) == 0 {
		var names, clips []string
		for _, c := range a.Clips {
			names = append(names, c.Name)
		}
		for _, m := range rep.Moves {
			clips = append(clips, m.Clip)
		}
		slices.Sort(names)
		return nil, fmt.Errorf("sprite atlas: none of its clips (%s) is a move of the model (%s)", strings.Join(names, ", "), strings.Join(clips, ", "))
	}
	return done, nil
}
