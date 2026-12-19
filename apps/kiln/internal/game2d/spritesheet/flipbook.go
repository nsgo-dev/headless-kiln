package spritesheet

import (
	"image"
	"path/filepath"
	"runtime"
	"strings"
)

// MotionAtlasPath is the companion motion-vector PNG written beside the sheet at png.
func MotionAtlasPath(png string) string {
	return strings.TrimSuffix(png, filepath.Ext(png)) + "_motion.png"
}

// FlipbookOptions describes a sheet of already rendered frames that play as one clip, such as a simulation baked frame by frame.
type FlipbookOptions struct {
	// Name names the clip and prefixes every frame's name.
	Name string
	// Image is the sheet's file name the atlas refers to; the companion atlases are named after it.
	Image string
	// Cols is the number of columns the frames fill row by row from the top left.
	Cols int
	FPS  int
	Loop bool
	// PivotX and PivotY are each frame's anchor as a fraction of the cell from its top left.
	PivotX, PivotY float64
	// MotionRange is the range the motion frames are encoded with, recorded in the atlas.
	MotionRange float64
}

// Flipbook packs frames, all of one size, into a grid sheet of o.Cols columns with an atlas listing them as one clip, the layout and atlas kiln sprite writes for an animated sprite of one direction. normals and motion, when not nil, hold a companion frame for every frame, packed the same way into NormalSheet and MotionSheet.
func Flipbook(frames, normals, motion []*image.RGBA, o FlipbookOptions) *Result {
	w, h := frames[0].Rect.Dx(), frames[0].Rect.Dy()
	cols := max(1, min(o.Cols, len(frames)))
	at := &Atlas{
		Version:      1,
		Image:        o.Image,
		CellWidth:    w,
		CellHeight:   h,
		Directions:   1,
		FramesPerDir: len(frames),
		FPS:          o.FPS,
		Loop:         o.Loop,
		Ortho:        true,
		Clips:        []ClipInfo{{Name: o.Name, Frames: len(frames), Loop: o.Loop}},
		Renderer:     Renderer{Device: "cpu", GOARCH: runtime.GOARCH},
	}
	tag := frameName(0, o.Name)
	for i := range frames {
		at.Frames = append(at.Frames, Frame{
			Name:      frameName(i+1, o.Name),
			Clip:      o.Name,
			Direction: DirectionName(0, 1),
			Frame:     i + 1,
			X:         i % cols * w,
			Y:         i / cols * h,
			W:         w,
			H:         h,
			PivotX:    round4(o.PivotX),
			PivotY:    round4(o.PivotY),
			source:    -1,
			tag:       tag,
			loop:      o.Loop,
		})
	}
	res := &Result{Sheet: FlipbookGrid(frames, cols), NormalSheet: FlipbookGrid(normals, cols), MotionSheet: FlipbookGrid(motion, cols), Atlas: at, Workers: 1}
	res.Sheet = Layout(res.Sheet, at, false, false)
	if res.NormalSheet != nil {
		at.NormalAtlas = NormalAtlasPath(o.Image)
	}
	if res.MotionSheet != nil {
		at.MotionAtlas, at.MotionRange = MotionAtlasPath(o.Image), o.MotionRange
	}
	return res
}

// FlipbookGrid packs cells, all of one size, row by row from the top left into a grid of cols columns (fewer when there are fewer cells), Flipbook's layout for a companion sheet it does not write itself; nil cells give nil.
func FlipbookGrid(cells []*image.RGBA, cols int) *image.RGBA {
	if cells == nil {
		return nil
	}
	w, h := cells[0].Rect.Dx(), cells[0].Rect.Dy()
	cols = max(1, min(cols, len(cells)))
	rows := (len(cells) + cols - 1) / cols
	out := image.NewRGBA(image.Rect(0, 0, cols*w, rows*h))
	for i, c := range cells {
		x, y := i%cols*w, i/cols*h
		for row := range h {
			s := c.PixOffset(c.Rect.Min.X, c.Rect.Min.Y+row)
			d := out.PixOffset(x, y+row)
			copy(out.Pix[d:d+4*w], c.Pix[s:s+4*w])
		}
	}
	return out
}
