package cursorset

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/format"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// Fixed file names in the output directory.
const (
	FileSidecar = "cursors.json"
	FileGo      = "cursors.go"
)

// PNGName is the file of frame i of cursor name at scale k: name.png at 1x and name@<k>x.png above, with -<i> before the scale for frames after the first.
func PNGName(name string, i, k int) string {
	if i > 0 {
		name = fmt.Sprintf("%s-%d", name, i)
	}
	if k == 1 {
		return name + ".png"
	}
	return fmt.Sprintf("%s@%dx.png", name, k)
}

// Point is a hotspot in the sidecar.
type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// SidecarImage is one scale of a cursor in the sidecar.
type SidecarImage struct {
	Scale   int    `json:"scale"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Hotspot Point  `json:"hotspot"`
	PNG     string `json:"png"`
	// Frames are every frame's PNG, the first being PNG, for animated cursors.
	Frames []string `json:"frames,omitempty"`
}

// SidecarCursor is one cursor in the sidecar.
type SidecarCursor struct {
	Name string `json:"name"`
	// Fallback is the NSGo cursor shown when the image cannot load, by its CSS name.
	Fallback string         `json:"fallback"`
	Hotspot  Point          `json:"hotspot"`
	Images   []SidecarImage `json:"images"`
	Cur      string         `json:"cur"`
	Ani      string         `json:"ani,omitempty"`
	Frames   int            `json:"frames,omitempty"`
	// Rate is each frame's time in jiffies (1/60 s) and FrameMillis the same in milliseconds.
	Rate        int     `json:"rate,omitempty"`
	FrameMillis float64 `json:"frameMillis,omitempty"`
}

// Sidecar is cursors.json.
type Sidecar struct {
	Version int             `json:"version"`
	Source  string          `json:"source"`
	Style   string          `json:"style,omitempty"`
	Size    int             `json:"size"`
	Scales  []int           `json:"scales"`
	Go      string          `json:"go"`
	Cursors []SidecarCursor `json:"cursors"`
}

// cssNames are NSGo's Cursor constants by their CSS names, as core.Cursor.Name gives them.
var cssNames = map[string]string{
	"CursorDefault": "default", "CursorPointer": "pointer", "CursorText": "text", "CursorWait": "wait",
	"CursorCrosshair": "crosshair", "CursorMove": "move", "CursorGrab": "grab", "CursorGrabbing": "grabbing",
	"CursorNotAllowed": "not-allowed", "CursorColResize": "col-resize", "CursorRowResize": "row-resize",
	"CursorNwseResize": "nwse-resize", "CursorNeswResize": "nesw-resize",
}

// WriteOptions name what Write records about the set.
type WriteOptions struct {
	// Source is builtin, image or model.
	Source string
	// GoPackage names the Go file's package.
	GoPackage string
}

// Write writes every PNG, .cur and .ani of s into dir with the sidecar and the NSGo Go file, returning the sidecar.
func (s *Set) Write(dir string, o WriteOptions) (*Sidecar, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	sc := &Sidecar{Version: 1, Source: o.Source, Style: s.Style, Size: s.Size, Scales: s.Scales, Go: FileGo}
	for _, c := range s.Cursors {
		hot := Point{c.Hotspot.X, c.Hotspot.Y}
		out := SidecarCursor{Name: c.Name, Fallback: cssNames[c.Fallback], Hotspot: hot, Cur: c.Name + ".cur"}
		for j, k := range s.Scales {
			img := c.Frames[0][j]
			h := c.HotspotAt(k)
			si := SidecarImage{Scale: k, Width: img.Rect.Dx(), Height: img.Rect.Dy(), Hotspot: Point{h.X, h.Y}, PNG: PNGName(c.Name, 0, k)}
			for i, row := range c.Frames {
				name := PNGName(c.Name, i, k)
				if err := mediaexr.WritePNG(filepath.Join(dir, name), row[j]); err != nil {
					return nil, err
				}
				if c.Animated() {
					si.Frames = append(si.Frames, name)
				}
			}
			out.Images = append(out.Images, si)
		}
		curs := make([][]byte, len(c.Frames))
		for i, row := range c.Frames {
			hots := make([]image.Point, len(s.Scales))
			for j, k := range s.Scales {
				hots[j] = c.HotspotAt(k)
			}
			data, err := CUR(row, hots)
			if err != nil {
				return nil, err
			}
			curs[i] = data
		}
		if err := mediaexr.WriteFile(filepath.Join(dir, out.Cur), curs[0]); err != nil {
			return nil, err
		}
		if c.Animated() {
			out.Ani, out.Frames, out.Rate = c.Name+".ani", len(c.Frames), c.Rate
			out.FrameMillis = float64(c.Rate) * 1000 / 60
			if err := mediaexr.WriteFile(filepath.Join(dir, out.Ani), ANI(curs, c.Rate)); err != nil {
				return nil, err
			}
		}
		sc.Cursors = append(sc.Cursors, out)
	}
	src, err := s.GoFile(o.GoPackage)
	if err != nil {
		return nil, err
	}
	if err := mediaexr.WriteFile(filepath.Join(dir, FileGo), src); err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(sc, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := mediaexr.WriteFile(filepath.Join(dir, FileSidecar), append(data, '\n')); err != nil {
		return nil, err
	}
	return sc, nil
}

// GoIdent is a cursor name as an exported Go identifier: resize-ew is ResizeEW.
func GoIdent(name string) string {
	var b strings.Builder
	for part := range strings.FieldsFuncSeq(name, func(r rune) bool { return r == '-' || r == '_' }) {
		switch part {
		case "ew", "ns", "nwse", "nesw":
			b.WriteString(strings.ToUpper(part))
		default:
			b.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}
	return b.String()
}

// GoPackageName turns a directory name into a Go package name, cursors when nothing usable is left.
func GoPackageName(dir string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(filepath.Base(dir)) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' && b.Len() > 0 {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 || slices.Contains([]string{"break", "case", "chan", "const", "continue", "default", "defer", "else", "fallthrough", "for", "func", "go", "goto", "if", "import", "interface", "map", "package", "range", "return", "select", "struct", "switch", "type", "var", "main"}, b.String()) {
		return "cursors"
	}
	return b.String()
}

// GoFile is a Go source file for package pkg, living beside the PNGs, that embeds them and declares each cursor as an NSGo *core.CustomCursor with its 1x and 2x images, hotspot and fallback. It does not use NSGo's 3x images and animated cursors yet (#3756), so an animated cursor also gets a slice of its frames and the time each shows, for the app to swap on a timer.
func (s *Set) GoFile(pkg string) ([]byte, error) {
	var b bytes.Buffer
	animated := slices.ContainsFunc(s.Cursors, func(c Cursor) bool { return c.Animated() })
	fmt.Fprintf(&b, "// Code generated by kiln cursor. DO NOT EDIT.\n\n// Package %s holds a cursor set from kiln cursor, embedded with its images, for core.Style's CursorImage.\npackage %s\n\nimport (\n\t_ \"embed\"\n", pkg, pkg)
	if animated {
		b.WriteString("\t\"time\"\n")
	}
	b.WriteString("\n\t\"github.com/nsgo-dev/nsgo/core\"\n)\n")
	has2x := slices.Contains(s.Scales, 2)
	for _, c := range s.Cursors {
		id := GoIdent(c.Name)
		lit := func(i int) string {
			v := fmt.Sprintf("img%sF%dX", id, i)
			fields := fmt.Sprintf("Image: core.ImageSource{Data: %s1}", v)
			if has2x {
				fields += fmt.Sprintf(", Image2x: core.ImageSource{Data: %s2}", v)
			}
			return fmt.Sprintf("{%s, Hotspot: core.Point{X: %d, Y: %d}, Fallback: core.%s}", fields, c.Hotspot.X, c.Hotspot.Y, c.Fallback)
		}
		for i := range c.Frames {
			for _, k := range []int{1, 2} {
				if k == 1 || has2x {
					fmt.Fprintf(&b, "\n//go:embed %s\nvar img%sF%dX%d []byte\n", PNGName(c.Name, i, k), id, i, k)
				}
			}
		}
		fmt.Fprintf(&b, "\n// %s is the %s cursor, %d points square with its hotspot at %d,%d.\nvar %s = &core.CustomCursor%s\n", id, c.Name, s.Size, c.Hotspot.X, c.Hotspot.Y, id, lit(0))
		if c.Animated() {
			fmt.Fprintf(&b, "\n// %sFrames are the %s cursor's %d frames, the first being %s; show each for %sFrameTime.\nvar %sFrames = []*core.CustomCursor{\n\t%s,\n", id, c.Name, len(c.Frames), id, id, id, id)
			for i := 1; i < len(c.Frames); i++ {
				fmt.Fprintf(&b, "\t%s,\n", lit(i))
			}
			fmt.Fprintf(&b, "}\n\n// %sFrameTime is how long each of %sFrames shows.\nconst %sFrameTime = %d * time.Second / 60\n", id, id, id, c.Rate)
		}
	}
	return format.Source(b.Bytes())
}
