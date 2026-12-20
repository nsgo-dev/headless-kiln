// Package mediastoryboard holds kiln storyboard's engine: it splits a timeline cutscene into shots at its camera cuts, or into even beats when one camera holds the whole cutscene, and lays the rendered panels out as a captioned storyboard sheet and an animatic that holds each panel for its shot.
package mediastoryboard

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// How the panels of a storyboard were chosen, as Shots reports it.
const (
	// SplitCuts is one panel per shot, the cutscene's camera cuts.
	SplitCuts = "cuts"
	// SplitEvery is one panel per -every frames of a cutscene with a single shot.
	SplitEvery = "every"
	// SplitBeats is -beats evenly spaced panels of a cutscene with a single shot.
	SplitBeats = "beats"
)

// DefaultBeats is how many panels a cutscene with a single shot is split into when no -every is given.
const DefaultBeats = 6

// Shot is one panel of a storyboard: a run of frames held by one camera.
type Shot struct {
	// Index is the shot's 1-based number.
	Index int `json:"index"`
	// Start and End are its first and last frame, 1-based and inclusive.
	Start int `json:"start"`
	End   int `json:"end"`
	// Frame is the frame the panel shows, the middle of the shot.
	Frame int `json:"frame"`
	// StartSeconds is the time of Start and EndSeconds the time the next shot starts (the cutscene's length for the last), so Seconds is how long the shot holds the screen.
	StartSeconds float64 `json:"startSeconds"`
	EndSeconds   float64 `json:"endSeconds"`
	Seconds      float64 `json:"seconds"`
	// Camera names the camera holding the view: the target of a useCamera clip, else the clip's label, else its camera track's id or name; the scene's camera before any camera clip starts.
	Camera string `json:"camera"`
	// Track is the camera track holding the view; empty while the scene's camera does.
	Track string `json:"track,omitempty"`
}

// Timing is how a cutscene's frames map to time: frame n (1-based, up to Frames) is posed at Time(n), and the cutscene lasts Length.
type Timing struct {
	Frames int
	FPS    int
	Length time.Duration
	Time   func(n int) time.Duration
}

// holder is what holds the view at one time: the camera track (-1 for the scene's camera) and the clip of it that started the shot.
type holder struct {
	track, anchor int
}

// Cuts splits cs into shots at its camera cuts. The camera track holding the view at a frame is decided as NSGo Game's timeline player decides it (animimport.Clip.Camera): camera tracks in file order, each clip from its start on, so the last track with a started clip wins. A cut is a frame where another track takes the view, or where a clip that places the camera outright (shot, useCamera or hold) starts; move, orbit, dolly, shake, pan and follow clips continue the shot before them. sceneCamera names the scene's camera for the frames before any camera clip starts.
func Cuts(cs cutscene.Cutscene, tm Timing, sceneCamera string) []Shot {
	var shots []Shot
	prev := holder{track: -2}
	for n := 1; n <= tm.Frames; n++ {
		h := holding(cs, tm.Time(n))
		if h == prev {
			shots[len(shots)-1].End = n
			continue
		}
		prev = h
		name, track := sceneCamera, ""
		if h.track >= 0 {
			tr := cs.Tracks[h.track]
			track = trackLabel(tr, h.track)
			name = cameraName(tr.Clips[h.anchor], track)
		}
		shots = append(shots, Shot{Start: n, End: n, Camera: name, Track: track})
	}
	return finish(shots, tm)
}

// holding returns what holds the view at t.
func holding(cs cutscene.Cutscene, t time.Duration) holder {
	h := holder{track: -1}
	for i, tr := range cs.Tracks {
		if tr.Kind != cutscene.TrackCamera {
			continue
		}
		anchor := -1
		for j, cl := range tr.Clips {
			if t < time.Duration(cl.Start) {
				break
			}
			if anchor < 0 || placesCamera(cl.Action) {
				anchor = j
			}
		}
		if anchor >= 0 {
			h = holder{track: i, anchor: anchor}
		}
	}
	return h
}

// placesCamera reports whether a camera clip with action a puts the camera somewhere of its own, so its start is a cut, rather than moving on from where the clip before left it.
func placesCamera(a cutscene.Action) bool {
	switch a {
	case cutscene.ActionShot, cutscene.ActionUseCamera, cutscene.ActionHold:
		return true
	}
	return false
}

// cameraName is the name a shot started by cl on a track labelled track goes by.
func cameraName(cl cutscene.Clip, track string) string {
	switch {
	case cl.Action == cutscene.ActionUseCamera && cl.Target != "":
		return cl.Target
	case cl.Label != "":
		return cl.Label
	}
	return track
}

// trackLabel is how reports name track i: its id, else its name, else its path in the file.
func trackLabel(tr cutscene.Track, i int) string {
	switch {
	case tr.ID != "":
		return tr.ID
	case tr.Name != "":
		return tr.Name
	}
	return loaderr.Path("tracks", i)
}

// Split divides the single shot of a cutscene into panels: one per every frames when every is positive, else beats evenly spaced ones (at most one per frame). Each panel keeps the shot's camera.
func Split(shot Shot, tm Timing, every, beats int) []Shot {
	frames := shot.End - shot.Start + 1
	var bounds []int // the first frame of each panel, relative to shot.Start
	if every > 0 {
		for s := 0; s < frames; s += every {
			bounds = append(bounds, s)
		}
	} else {
		beats = max(1, min(beats, frames))
		for k := range beats {
			bounds = append(bounds, k*frames/beats)
		}
	}
	shots := make([]Shot, len(bounds))
	for k, s := range bounds {
		end := frames
		if k+1 < len(bounds) {
			end = bounds[k+1]
		}
		shots[k] = Shot{Start: shot.Start + s, End: shot.Start + end - 1, Camera: shot.Camera, Track: shot.Track}
	}
	return finish(shots, tm)
}

// finish numbers shots and fills in their key frames and times.
func finish(shots []Shot, tm Timing) []Shot {
	for i := range shots {
		s := &shots[i]
		s.Index = i + 1
		s.Frame = s.Start + (s.End-s.Start)/2
		start, end := tm.Time(s.Start), tm.Length
		if s.End < tm.Frames {
			end = tm.Time(s.End + 1)
		}
		s.StartSeconds, s.EndSeconds, s.Seconds = seconds(start), seconds(end), seconds(end-start)
	}
	return shots
}

// seconds is d in seconds, rounded to the microsecond so the JSON stays short.
func seconds(d time.Duration) float64 { return round6(d.Seconds()) }

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

// Delays returns how long the animatic holds each shot's panel, in hundredths of a second: each shot's frames at fps, rounded on the running total so the animatic keeps the cutscene's length.
func Delays(shots []Shot, fps int) []int {
	out := make([]int, len(shots))
	at := func(frames int) int { return (frames*100 + fps/2) / fps }
	for i, s := range shots {
		out[i] = at(s.End) - at(s.Start-1)
	}
	return out
}
