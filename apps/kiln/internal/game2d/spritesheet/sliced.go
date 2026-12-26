package spritesheet

import (
	"image"
	"strings"
)

// SlicedFrame is a frame found on a sheet drawn elsewhere (kiln spriteslice): its rectangle on the sheet, its anchor in pixel-edge coordinates of the sheet, and the index of its clip in SlicedOptions.Clips, -1 for a frame of no clip.
type SlicedFrame struct {
	Rect             image.Rectangle
	AnchorX, AnchorY int
	Clip             int
}

// SlicedOptions describes the atlas of a sliced sheet.
type SlicedOptions struct {
	// Image is the sheet's path the atlas refers to, relative to the atlas.
	Image string
	// Name prefixes the names of frames of no clip.
	Name          string
	Width, Height int
	FPS           int
	Clips         []ClipInfo
}

// Sliced returns the atlas of frames sliced from a sheet in place: every frame is trimmed, its rectangle the one it has on the sheet, and placed in one cell shared by all frames so that every anchor falls on the same pixel of the cell, which is every frame's pivot. Frames of a clip are named <clip>_<NNNN> and tagged with the clip, played for 1/FPS each; the others are named <Name>_<NNNN>.
func Sliced(frames []SlicedFrame, o SlicedOptions) *Atlas {
	var left, right, up, down int
	for _, f := range frames {
		left = max(left, f.AnchorX-f.Rect.Min.X)
		right = max(right, f.Rect.Max.X-f.AnchorX)
		up = max(up, f.AnchorY-f.Rect.Min.Y)
		down = max(down, f.Rect.Max.Y-f.AnchorY)
	}
	cellW, cellH := max(1, left+right), max(1, up+down)
	at := &Atlas{
		Version:    1,
		Image:      o.Image,
		Width:      o.Width,
		Height:     o.Height,
		CellWidth:  cellW,
		CellHeight: cellH,
		Directions: 1,
		FPS:        o.FPS,
		Trimmed:    true,
		Clips:      append([]ClipInfo(nil), o.Clips...),
	}
	counts := make([]int, len(o.Clips))
	static := 0
	for _, f := range frames {
		n, name, tag, loop := 0, "", "", false
		if f.Clip >= 0 {
			c := o.Clips[f.Clip]
			counts[f.Clip]++
			n, tag, loop = counts[f.Clip], frameName(0, c.Name), c.Loop
			name = frameName(n, c.Name)
		} else {
			static++
			n, name = static, frameName(static, o.Name)
		}
		r := f.Rect
		at.Frames = append(at.Frames, Frame{
			Name:      name,
			Clip:      tagClip(f.Clip, o.Clips),
			Direction: DirectionName(0, 1),
			Frame:     n,
			X:         r.Min.X,
			Y:         r.Min.Y,
			W:         r.Dx(),
			H:         r.Dy(),
			PivotX:    round4(float64(left) / float64(cellW)),
			PivotY:    round4(float64(up) / float64(cellH)),
			Trim:      []int{left - (f.AnchorX - r.Min.X), up - (f.AnchorY - r.Min.Y), r.Dx(), r.Dy()},
			source:    -1,
			tag:       tag,
			loop:      loop,
		})
	}
	for i, n := range counts {
		at.FramesPerDir = max(at.FramesPerDir, n)
		at.Clips[i].Frames = n
	}
	if len(o.Clips) == 0 {
		at.FramesPerDir = len(frames)
	}
	return at
}

// ClipNameValid reports whether s can name a clip: letters, digits and -, starting with a letter or digit.
func ClipNameValid(s string) bool { return clipName.MatchString(s) }

// tagClip is the name of clip i of clips, "" for -1.
func tagClip(i int, clips []ClipInfo) string {
	if i < 0 {
		return ""
	}
	return clips[i].Name
}

// ClipNameOf returns name as a clip name frames and tags can hold, with a - for every run of other characters, or "" when nothing is left of it.
func ClipNameOf(name string) string {
	return strings.Trim(notClipName.ReplaceAllString(name, "-"), "-")
}
