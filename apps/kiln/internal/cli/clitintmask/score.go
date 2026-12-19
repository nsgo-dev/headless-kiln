package clitintmask

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/faceart"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"golang.org/x/image/draw"
)

// The face score's thresholds, the parts design's M1 acceptance.
const (
	ScoreCloseUp       = 1200  // px, the face close-up's side
	ScoreIrisEdge      = 0.9   // of the concept's iris edge energy
	ScoreBlinkOutside  = 0.005 // of the close-up's pixels outside the eyes
	scorePositionShare = 0.01  // of the concept's head height
	scoreChanged       = 8     // of 255 on any channel, a pixel the blink changed
)

// faceScore is score.json: each measure with the threshold it passes or fails.
type FaceScore struct {
	// FaceDecals is whether the model still draws its face with decals, which a face built from parts replaces.
	FaceDecals bool `json:"faceDecals"`
	FaceParts  bool `json:"faceParts"`
	// IrisEdge compares the irises' edges' gradient energy, measured on the 1200 px close-up brought down to the concept's scale, since the concept is never enlarged.
	IrisEdge *IrisEdgeScore `json:"irisEdge,omitempty"`
	Blink    *BlinkScore    `json:"blink,omitempty"`
	Presets  presetScore    `json:"presets"`
	// Positions are the eyes' and mouth's distances from the concept's, in the concept's head heights, the model's head laid over the concept's.
	Positions *positionScore `json:"positions,omitempty"`
	// Errors are the measures that could not be taken.
	Errors []string `json:"errors,omitempty"`
	Pass   bool     `json:"pass"`
}

type IrisEdgeScore struct {
	Model   float64 `json:"model"`
	Concept float64 `json:"concept"`
	Ratio   float64 `json:"ratio"`
	Pass    bool    `json:"pass"`
}

type BlinkScore struct {
	// IrisPixels are the close-up's pixels the irises show in at full blink; Method says how they were told apart: recolour, by drawing the face parts' iris material black, or colour, by the iris's blue where the eyes are, for a face without one.
	IrisPixels int    `json:"irisPixels"`
	Method     string `json:"method"`
	// Outside is the share of the close-up's pixels outside the eyes that the blink changed.
	Outside float64 `json:"outside"`
	Pass    bool    `json:"pass"`
}

type presetScore struct {
	Source  string   `json:"source"`
	Bound   int      `json:"bound"`
	Missing []string `json:"missing,omitempty"`
	Pass    bool     `json:"pass"`
}

type positionScore struct {
	EyeRight float64 `json:"eyeRight"`
	EyeLeft  float64 `json:"eyeLeft"`
	Mouth    float64 `json:"mouth"`
	// HeadIoU is how well the heads' silhouettes overlap once laid over each other.
	HeadIoU float64 `json:"headIoU"`
	Pass    bool    `json:"pass"`
}

type ScoreResult struct {
	clicore.JSONResult
	Model   string     `json:"model"`
	Concept string     `json:"concept"`
	File    string     `json:"file,omitempty"`
	Score   *FaceScore `json:"score,omitempty"`
}

// scoreLine is the score in one line.
func ScoreLine(s *FaceScore) string {
	var b strings.Builder
	verdict := map[bool]string{true: "pass", false: "fail"}
	fmt.Fprintf(&b, "%s: decals %v", verdict[s.Pass], s.FaceDecals)
	if s.IrisEdge != nil {
		fmt.Fprintf(&b, ", iris edge %.2f of the concept's", s.IrisEdge.Ratio)
	}
	if s.Blink != nil {
		fmt.Fprintf(&b, ", blink %d iris px and %.2f%% outside the eyes", s.Blink.IrisPixels, 100*s.Blink.Outside)
	}
	fmt.Fprintf(&b, ", %d/%d presets", s.Presets.Bound, len(scenelod.VRMPresetExpressions))
	if p := s.Positions; p != nil {
		fmt.Fprintf(&b, ", eyes %.2f%% and %.2f%% and mouth %.2f%% of the head off", 100*p.EyeRight, 100*p.EyeLeft, 100*p.Mouth)
	}
	for _, e := range s.Errors {
		fmt.Fprintf(&b, "; %s", e)
	}
	return b.String()
}

func (sc *FaceScore) Finish() {
	sc.Pass = !sc.FaceDecals && sc.Presets.Pass && len(sc.Errors) == 0 &&
		sc.IrisEdge != nil && sc.IrisEdge.Pass && sc.Blink != nil && sc.Blink.Pass && sc.Positions != nil && sc.Positions.Pass
}

// presetsBound counts the VRM presets bound: in vrm, the .vrm's expressions, or else by the model's shapes of the same names.
func PresetsBound(targets map[string]bool, vrm []byte) presetScore {
	ps := presetScore{Source: "shapes"}
	bound := func(name string) bool { return targets[name] }
	if vrm != nil {
		ps.Source = "vrm"
		doc, err := GlbDoc(vrm)
		presets := map[string]any{}
		if err == nil {
			ext, _ := doc["extensions"].(map[string]any)
			v, _ := ext["VRMC_vrm"].(map[string]any)
			ex, _ := v["expressions"].(map[string]any)
			presets, _ = ex["preset"].(map[string]any)
		}
		bound = func(name string) bool {
			e, _ := presets[name].(map[string]any)
			for _, k := range []string{"morphTargetBinds", "materialColorBinds", "textureTransformBinds"} {
				if l, _ := e[k].([]any); len(l) > 0 {
					return true
				}
			}
			return false
		}
	}
	for _, name := range scenelod.VRMPresetExpressions {
		if bound(name) {
			ps.Bound++
		} else {
			ps.Missing = append(ps.Missing, name)
		}
	}
	ps.Pass = len(ps.Missing) == 0
	return ps
}

// positions measures the model's eyes and mouth, mf in its front view model, against the concept's, cf: the model's face, its skin from the top of the hair to below the chin, laid over the concept's where they overlap most. The skin rather than the whole head, whose hair a model is free to draw fuller.
func Positions(concept, model image.Image, cf, mf *faceart.Face) *positionScore {
	cm, mm := skinMask(concept), skinMask(model)
	hh := cf.HeadHeight()
	band := image.Rect(cf.Figure.Min.X, cf.Figure.Min.Y, cf.Figure.Max.X, int(float64(cf.Figure.Min.Y)+1.4*hh)).Intersect(cm.Rect)
	// Model point p lies over concept point s*p + t.
	iou := func(s, tx, ty float64, stride int) float64 {
		inter, union := 0, 0
		for y := band.Min.Y; y < band.Max.Y; y += stride {
			for x := band.Min.X; x < band.Max.X; x += stride {
				c := cm.at(x, y)
				m := mm.at(int(math.Floor((float64(x)+0.5-tx)/s)), int(math.Floor((float64(y)+0.5-ty)/s)))
				if c && m {
					inter++
				}
				if c || m {
					union++
				}
			}
		}
		return float64(inter) / float64(max(union, 1))
	}
	// Start from the figures' heights and their tops' centres.
	s0 := float64(cf.Figure.Dy()) / float64(mf.Figure.Dy())
	cx := func(f *faceart.Face) float64 { return MidPt(f.Eyes[0].Center(), f.Eyes[1].Center()).X }
	best, bs, btx, bty := -1.0, 0.0, 0.0, 0.0
	try := func(s, tx, ty float64, stride int) {
		if v := iou(s, tx, ty, stride); v > best {
			best, bs, btx, bty = v, s, tx, ty
		}
	}
	for f := 0.8; f <= 1.2001; f += 0.01 {
		s := s0 * f
		tx0, ty0 := cx(cf)-s*cx(mf), float64(cf.Figure.Min.Y)-s*float64(mf.Figure.Min.Y)
		for dy := -12.0; dy <= 12; dy += 3 {
			for dx := -12.0; dx <= 12; dx += 3 {
				try(s, tx0+dx, ty0+dy, 2)
			}
		}
	}
	s1, tx1, ty1 := bs, btx, bty
	best = -1
	for f := -0.012; f <= 0.0121; f += 0.002 {
		for dy := -2.0; dy <= 2; dy++ {
			for dx := -2.0; dx <= 2; dx++ {
				try(s1*(1+f), tx1+dx, ty1+dy, 1)
			}
		}
	}
	off := func(c, m faceart.Pt) float64 {
		return clispatial.R6(math.Hypot(bs*m.X+btx-c.X, bs*m.Y+bty-c.Y) / hh)
	}
	ps := &positionScore{
		EyeRight: off(cf.Eyes[0].Center(), mf.Eyes[0].Center()),
		EyeLeft:  off(cf.Eyes[1].Center(), mf.Eyes[1].Center()),
		Mouth:    off(cf.Mouth.Center, mf.Mouth.Center),
		HeadIoU:  R4(best),
	}
	ps.Pass = max(ps.EyeRight, ps.EyeLeft, ps.Mouth) <= scorePositionShare
	return ps
}

// skinMask is where img shows skin: light, warm pixels.
func skinMask(img image.Image) *scoreMask {
	b := img.Bounds()
	m := &scoreMask{Mask: mediacore.NewMask(b.Dx(), b.Dy()), Rect: b}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bb, _ := img.At(x, y).RGBA()
			fr, fg, fb := float64(r)/65535, float64(g)/65535, float64(bb)/65535
			m.Bits[(y-b.Min.Y)*m.W+x-b.Min.X] = fr-fb > 0.08 && fr >= fg && fg >= fb && 0.299*fr+0.587*fg+0.114*fb > 0.55
		}
	}
	return m
}

// scoreMask is a figure's mask over its image's pixels.
type scoreMask struct {
	mediacore.Mask
	Rect image.Rectangle
}

func (m *scoreMask) at(x, y int) bool {
	x, y = x-m.Rect.Min.X, y-m.Rect.Min.Y
	return x >= 0 && y >= 0 && x < m.W && y < m.H && m.Bits[y*m.W+x]
}

// figureMask is the subject's mask in img, its background keyed out as faceart.Detect keys it.
func figureMask(img image.Image) *scoreMask {
	m, _ := mediacore.KeyMask(img, img.Bounds(), mediacore.KeyAuto, nil, mediacore.ReferenceBackgroundTolerance)
	mediacore.DropSmallParts(m, 0.05)
	return &scoreMask{Mask: m, Rect: img.Bounds()}
}

// eyeBox is an eye's box in the close-up, its fissure and lashes with a margin of a third of its width, through toClose from the front view, k times smaller.
func EyeBox(e faceart.Eye, toClose func(faceart.Pt) faceart.Pt, k float64) image.Rectangle {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range slices.Concat(e.Upper, e.Lower, []faceart.Pt{e.Wing, e.Inner, e.Outer}) {
		q := toClose(p)
		x0, y0, x1, y1 = min(x0, q.X), min(y0, q.Y), max(x1, q.X), max(y1, q.Y)
	}
	m := e.Width() * k / 3
	return image.Rect(int(x0-m), int(y0-m), int(math.Ceil(x1+m)), int(math.Ceil(y1+m)))
}

// closeIris finds an iris in img's box: the widest run of iris blue gives its width and bottom, and its height is aspect times its width.
func CloseIris(img image.Image, box image.Rectangle, aspect float64) (faceart.Ellipse, bool) {
	box = box.Intersect(img.Bounds())
	// How many of the iris's rows are blue in each column: the iris is the run of columns around the bluest, where its rows stack up; blue hair at the box's edge, beyond the white, is a run of its own.
	cols := make([]int, box.Dx())
	y1 := -1
	for y := box.Min.Y; y < box.Max.Y; y++ {
		n := 0
		for x := box.Min.X; x < box.Max.X; x++ {
			if IrisBlue(img.At(x, y)) {
				n++
			}
		}
		// Rows with a few stray blue pixels are not the iris.
		if n < box.Dx()/12 {
			continue
		}
		for x := box.Min.X; x < box.Max.X; x++ {
			if IrisBlue(img.At(x, y)) {
				cols[x-box.Min.X]++
			}
		}
	}
	peak := 0
	for i, c := range cols {
		if c > cols[peak] {
			peak = i
		}
	}
	if cols[peak] == 0 {
		return faceart.Ellipse{}, false
	}
	floor := max(cols[peak]/5, 1)
	i0, i1 := peak, peak
	for i0 > 0 && cols[i0-1] >= floor {
		i0--
	}
	for i1 < len(cols)-1 && cols[i1+1] >= floor {
		i1++
	}
	x0, x1 := box.Min.X+i0, box.Min.X+i1
	// The iris's bottom: the lowest row blue within its columns.
	for y := box.Min.Y; y < box.Max.Y; y++ {
		n := 0
		for x := x0; x <= x1; x++ {
			if IrisBlue(img.At(x, y)) {
				n++
			}
		}
		if n >= (x1-x0+1)/12+1 {
			y1 = y
		}
	}
	if y1 < 0 {
		return faceart.Ellipse{}, false
	}
	rx := float64(x1-x0+1) / 2
	ry := rx * aspect
	return faceart.Ellipse{C: faceart.Pt{X: float64(x0+x1+1) / 2, Y: float64(y1+1) - ry}, RX: rx, RY: ry}, true
}

// ringEnergy is the mean squared luma gradient on the band from 0.8 to 1.2 of iris's radius, where its edge lies.
func RingEnergy(img image.Image, iris faceart.Ellipse) float64 {
	b := img.Bounds()
	luma := func(x, y int) float64 {
		x, y = min(max(x, b.Min.X), b.Max.X-1), min(max(y, b.Min.Y), b.Max.Y-1)
		r, g, bb, _ := img.At(x, y).RGBA()
		return (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(bb)) / 65535
	}
	rr := max(iris.RX, iris.RY) * 1.3
	var sum float64
	n := 0
	for y := int(iris.C.Y - rr); y <= int(iris.C.Y+rr); y++ {
		for x := int(iris.C.X - rr); x <= int(iris.C.X+rr); x++ {
			dx, dy := float64(x)+0.5-iris.C.X, float64(y)+0.5-iris.C.Y
			u, v := dx/iris.RX, dy/iris.RY
			if d := math.Hypot(u, v); d < 0.8 || d > 1.2 {
				continue
			}
			gx := (luma(x+1, y) - luma(x-1, y)) / 2
			gy := (luma(x, y+1) - luma(x, y-1)) / 2
			sum += gx*gx + gy*gy
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

// scaleImage scales img by f, which is below 1: the score never enlarges an image.
func ScaleImage(img image.Image, f float64) image.Image {
	b := img.Bounds()
	w, h := max(int(math.Round(float64(b.Dx())*f)), 1), max(int(math.Round(float64(b.Dy())*f)), 1)
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(out, out.Bounds(), img, b, draw.Src, nil)
	return out
}

// differs reports whether two pixels differ by more than scoreChanged on any channel.
func Differs(a, b color.Color) bool {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	d := func(x, y uint32) bool { return math.Abs(float64(x)-float64(y))/257 > scoreChanged }
	return d(ar, br) || d(ag, bg) || d(ab, bb)
}

// irisBlue reports whether a pixel has an anime iris's blue: well bluer than it is red.
func IrisBlue(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	fr, fg, fb := float64(r)/65535, float64(g)/65535, float64(b)/65535
	return fb-fr > 0.18 && fb > 0.3 && fb-fg > 0.05
}

func MidPt(a, b faceart.Pt) faceart.Pt { return faceart.Pt{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2} }

func R4(v float64) float64 { return math.Round(v*1e4) / 1e4 }

// glbDoc decodes a GLB's JSON chunk.
func GlbDoc(glb []byte) (map[string]any, error) {
	if len(glb) < 20 || string(glb[:4]) != "glTF" || string(glb[16:20]) != "JSON" {
		return nil, errors.New("not a binary glTF")
	}
	n := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+n > len(glb) {
		return nil, errors.New("the binary glTF's JSON chunk runs past its end")
	}
	var doc map[string]any
	if err := json.Unmarshal(glb[20:20+n], &doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// editGLB returns glb with its JSON chunk changed by edit.
func EditGLB(glb []byte, edit func(map[string]any) error) ([]byte, error) {
	doc, err := GlbDoc(glb)
	if err != nil {
		return nil, err
	}
	if err := edit(doc); err != nil {
		return nil, err
	}
	js, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	rest := glb[20+int(binary.LittleEndian.Uint32(glb[12:16])):]
	var b bytes.Buffer
	b.Write(glb[:4])
	binary.Write(&b, binary.LittleEndian, binary.LittleEndian.Uint32(glb[4:8]))
	binary.Write(&b, binary.LittleEndian, uint32(20+len(js)+len(rest)))
	binary.Write(&b, binary.LittleEndian, uint32(len(js)))
	b.WriteString("JSON")
	b.Write(js)
	b.Write(rest)
	return b.Bytes(), nil
}

// setWeights sets every mesh's and its nodes' morph weights by target name, the rest to 0.
func SetWeights(doc map[string]any, weights map[string]float64) error {
	hit := map[string]bool{}
	meshes := ListOf(doc["meshes"])
	for mi, m := range meshes {
		ex, _ := m["extras"].(map[string]any)
		names, _ := ex["targetNames"].([]any)
		if len(names) == 0 {
			continue
		}
		w := make([]any, len(names))
		for i, n := range names {
			w[i] = 0.0
			if s, _ := n.(string); s != "" {
				if v, ok := weights[s]; ok {
					w[i], hit[s] = v, true
				}
			}
		}
		m["weights"] = w
		for _, n := range ListOf(doc["nodes"]) {
			if idx, ok := n["mesh"].(float64); ok && int(idx) == mi {
				n["weights"] = w
			}
		}
	}
	for name := range weights {
		if !hit[name] {
			return fmt.Errorf("the model has no %s shape", name)
		}
	}
	return nil
}

// finestLevel takes the meshes off the nodes of a model's coarser levels, named <name>_LOD<n> as kiln mesh -lods writes them, so every render draws the finest, which a close-up shows. Drawn with every level, the close-up, a region of a frame many times the concept's size, keeps the level the whole frame picks, a coarser one whose decimated eyes differ from the finest's, and the front view at the concept's size another again, so the eyes were found in one level and measured in another, differently on each device.
func FinestLevel(doc map[string]any) {
	for _, n := range ListOf(doc["nodes"]) {
		name, _ := n["name"].(string)
		if _, level, ok := gltf.ParseLODNodeName(name); ok && level > 0 {
			delete(n, "mesh")
			delete(n, "skin")
			delete(n, "weights")
		}
	}
}

// blacken draws the materials named black: their base colour factor set to black, their emission off.
func Blacken(doc map[string]any, names []string) error {
	for _, name := range names {
		found := false
		for _, m := range ListOf(doc["materials"]) {
			if n, _ := m["name"].(string); n != name {
				continue
			}
			found = true
			pbr, _ := m["pbrMetallicRoughness"].(map[string]any)
			if pbr == nil {
				pbr = map[string]any{}
				m["pbrMetallicRoughness"] = pbr
			}
			pbr["baseColorFactor"] = []any{0.0, 0.0, 0.0, 1.0}
			delete(m, "emissiveFactor")
			if ext, _ := m["extensions"].(map[string]any); ext != nil {
				if mt, _ := ext["VRMC_materials_mtoon"].(map[string]any); mt != nil {
					mt["shadeColorFactor"] = []any{0.0, 0.0, 0.0}
				}
			}
		}
		if !found {
			return fmt.Errorf("the model has no %s material", name)
		}
	}
	return nil
}

// listOf is a JSON array of objects.
func ListOf(v any) []map[string]any {
	l, _ := v.([]any)
	out := make([]map[string]any, 0, len(l))
	for _, e := range l {
		if m, ok := e.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// eyeSpacing is the distance between f's eyes' centres.
func EyeSpacing(f *faceart.Face) float64 {
	a, b := f.Eyes[0].Center(), f.Eyes[1].Center()
	return math.Hypot(b.X-a.X, b.Y-a.Y)
}
