package layersprite

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
)

// -groups values: what a group becomes.
const (
	// GroupsParts merges each top-level group into one sprite, a part.
	GroupsParts = "parts"
	// GroupsSkins makes each top-level group a skin whose layers are sprites named <skin>/<layer>.
	GroupsSkins = "skins"
	// GroupsFlatten makes every layer its own sprite, groups only hiding and fading their layers.
	GroupsFlatten = "flatten"
)

// -hidden values.
const (
	HiddenSkip = "skip"
	HiddenKeep = "keep"
)

// Tags are the layer-name tags Map reads, as Spine's PhotoshopToSpine writes them: [ignore] leaves a layer or group out, [merge] flattens a group into one sprite and [skin] makes a group a skin whatever -groups says. Map strips every bracketed tag from names and warns about the others.
var Tags = []string{"ignore", "merge", "skin"}

// Options choose how Map turns layers into sprites.
type Options struct {
	// Groups is GroupsParts, GroupsSkins or GroupsFlatten.
	Groups string
	// Hidden is HiddenSkip or HiddenKeep.
	Hidden string
	// Name names the one sprite of a document without layers, made from its composite.
	Name string
}

// DefaultOptions merges groups into parts and skips hidden layers.
func DefaultOptions() Options { return Options{Groups: GroupsParts, Hidden: HiddenSkip} }

// Define adds -groups and -hidden to fs; prefix starts their help, such as "-in .psd/.ora: ".
func (o *Options) Define(fs *flag.FlagSet, prefix string) {
	fs.StringVar(&o.Groups, "groups", o.Groups, prefix+"what each top-level layer group becomes, a `mode`: parts (one sprite merged from its layers), skins (a skin whose layers are sprites named <skin>/<layer>) or flatten (every layer its own sprite)")
	fs.StringVar(&o.Hidden, "hidden", o.Hidden, prefix+"what to do with hidden layers and groups, a `mode`: skip them, or keep them as if they were shown")
}

// Validate checks Groups and Hidden.
func (o Options) Validate() error {
	if !slices.Contains([]string{GroupsParts, GroupsSkins, GroupsFlatten}, o.Groups) {
		return fmt.Errorf("-groups takes parts, skins or flatten, got %q", o.Groups)
	}
	if o.Hidden != HiddenSkip && o.Hidden != HiddenKeep {
		return fmt.Errorf("-hidden takes skip or keep, got %q", o.Hidden)
	}
	return nil
}

// Sprite is one sprite: its pixels trimmed to the opaque ones and their place on the canvas.
type Sprite struct {
	// Name is unique: Part, or <skin>/<part> in a skin.
	Name string `json:"name"`
	// Part is the sprite's name within its skin, which kiln rig2d names its part.
	Part string `json:"part"`
	Skin string `json:"skin,omitempty"`
	// Layer is the source layer or group, its path from the top-level with tags stripped, joined by /.
	Layer string `json:"layer"`
	// Merged counts the layers merged into a group's sprite.
	Merged int `json:"merged,omitempty"`
	// X, Y, W and H are the trimmed pixels' rectangle on the canvas, from its top left.
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
	// Image holds the trimmed pixels, non-premultiplied, with Bounds at (X, Y).
	Image *image.NRGBA `json:"-"`
}

// Skipped is a layer or group Map left out.
type Skipped struct {
	Layer  string `json:"layer"`
	Reason string `json:"reason"`
}

// Result is a document's sprites.
type Result struct {
	Width, Height int
	// Sprites run in draw order, bottom to top.
	Sprites []Sprite
	Skipped []Skipped
	// Warnings say what was read past or not applied, naming the layer.
	Warnings []string
	// Layers counts the layers and groups read.
	Layers int
}

type mapper struct {
	o      Options
	doc    *Document
	res    *Result
	canvas image.Rectangle
	names  map[string]bool
}

// Map turns doc's layers into sprites: each shown pixel layer, or each group the options or a [merge] tag merge, becomes a sprite trimmed to its opaque pixels within the canvas, its opacity and its groups' multiplied into its alpha. A document without layers gives one sprite of its composite.
func Map(doc *Document, o Options) (*Result, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	m := &mapper{o: o, doc: doc, res: &Result{Width: doc.Width, Height: doc.Height, Warnings: append([]string(nil), doc.Warnings...)}, canvas: image.Rect(0, 0, doc.Width, doc.Height), names: map[string]bool{}}
	if len(doc.Layers) == 0 {
		if doc.Composite == nil {
			return nil, errors.New("the document has no layers and no composite")
		}
		name := o.Name
		if name == "" {
			name = "composite"
		}
		m.add(name, "", name, nil, doc.Composite, 255, 0)
	} else {
		m.walk(doc.Layers, nil, "", 255, false)
	}
	if len(m.res.Sprites) == 0 {
		return m.res, errors.New("no layer has pixels to import; see the skipped layers")
	}
	return m.res, nil
}

// tagged strips bracketed tags from a layer name, returning the name and its supported tags, and warns about the others. An empty name becomes "layer <n>".
func (m *mapper) tagged(raw string) (string, map[string]bool) {
	tags := map[string]bool{}
	var b strings.Builder
	rest := raw
	for {
		i := strings.IndexByte(rest, '[')
		if i < 0 {
			break
		}
		j := strings.IndexByte(rest[i:], ']')
		if j < 0 {
			break
		}
		b.WriteString(rest[:i])
		tag := strings.ToLower(strings.TrimSpace(rest[i+1 : i+j]))
		if k := strings.IndexByte(tag, ':'); k >= 0 {
			tag = tag[:k]
		}
		if slices.Contains(Tags, tag) {
			tags[tag] = true
		} else {
			m.res.Warnings = append(m.res.Warnings, fmt.Sprintf("layer %q: tag [%s] is not supported; ignored", raw, rest[i+1:i+j]))
		}
		rest = rest[i+j+1:]
	}
	b.WriteString(rest)
	name := strings.Join(strings.Fields(b.String()), " ")
	if name == "" {
		name = "layer " + strconv.Itoa(m.res.Layers)
	}
	return name, tags
}

func join(path []string) string { return strings.Join(path, "/") }

// walk maps nodes, bottom to top, under the groups path with their multiplied opacity; skin is the skin they belong to.
func (m *mapper) walk(nodes []*Node, path []string, skin string, opacity int, hidden bool) {
	for _, n := range nodes {
		m.res.Layers++
		name, tags := m.tagged(n.Name)
		p := append(slices.Clone(path), name)
		at := join(p)
		if tags["ignore"] {
			m.skip(at, "[ignore]")
			continue
		}
		hid := hidden || n.Hidden
		if hid && m.o.Hidden == HiddenSkip {
			m.skip(at, "hidden")
			continue
		}
		op := (opacity*int(n.Opacity) + 127) / 255
		if !n.Group {
			m.layer(n, at, name, skin, p, op)
			continue
		}
		m.groupBlend(n, at)
		switch {
		case tags["merge"]:
			m.merge(n, at, name, skin, p, op, hid)
		case skin == "" && (tags["skin"] || m.o.Groups == GroupsSkins):
			m.walk(n.Children, p, name, op, hid)
		case m.o.Groups == GroupsParts:
			m.merge(n, at, name, skin, p, op, hid)
		default:
			if tags["skin"] {
				m.res.Warnings = append(m.res.Warnings, fmt.Sprintf("group %q: a skin inside skin %q is read as a folder", at, skin))
			}
			m.walk(n.Children, p, skin, op, hid)
		}
	}
}

func (m *mapper) skip(layer, reason string) {
	m.res.Skipped = append(m.res.Skipped, Skipped{Layer: layer, Reason: reason})
}

func (m *mapper) groupBlend(n *Node, at string) {
	if n.Blend != "normal" && n.Blend != "pass_through" {
		m.res.Warnings = append(m.res.Warnings, fmt.Sprintf("group %q: blend mode %s is not applied; its layers are composited as normal", at, n.Blend))
	}
}

// usable reports whether a layer's pixels are imported, recording why not and its notes.
func (m *mapper) usable(n *Node, at string) bool {
	if n.Skip != "" {
		m.skip(at, n.Skip)
		m.res.Warnings = append(m.res.Warnings, fmt.Sprintf("layer %q: skipped, an %s", at, n.Skip))
		return false
	}
	for _, note := range n.Notes {
		m.res.Warnings = append(m.res.Warnings, fmt.Sprintf("layer %q: %s", at, note))
	}
	if n.Blend != "normal" && n.Blend != "pass_through" {
		m.res.Warnings = append(m.res.Warnings, fmt.Sprintf("layer %q: blend mode %s is not applied; imported as normal", at, n.Blend))
	}
	if n.Image == nil || n.Image.Rect.Empty() {
		m.skip(at, "empty")
		return false
	}
	if !n.Image.Rect.In(m.canvas) && hasAlpha(n.Image, n.Image.Rect, m.canvas) {
		m.res.Warnings = append(m.res.Warnings, fmt.Sprintf("layer %q: pixels outside the %dx%d canvas are cropped", at, m.canvas.Dx(), m.canvas.Dy()))
	}
	return true
}

func (m *mapper) layer(n *Node, at, name, skin string, path []string, op int) {
	if !m.usable(n, at) {
		return
	}
	m.add(name, skin, at, path, n.Image, op, 0)
}

// merge flattens a group into one sprite.
func (m *mapper) merge(n *Node, at, name, skin string, path []string, op int, hidden bool) {
	dst := image.NewNRGBA(m.canvas)
	count := m.compose(dst, n.Children, path, 255, hidden)
	if count == 0 {
		m.skip(at, "empty")
		return
	}
	m.add(name, skin, at, path, dst, op, count)
}

// compose draws nodes, bottom to top, over dst at opacity, and returns how many layers it drew.
func (m *mapper) compose(dst *image.NRGBA, nodes []*Node, path []string, opacity int, hidden bool) int {
	count := 0
	for _, n := range nodes {
		m.res.Layers++
		name, tags := m.tagged(n.Name)
		p := append(slices.Clone(path), name)
		at := join(p)
		if tags["ignore"] {
			m.skip(at, "[ignore]")
			continue
		}
		hid := hidden || n.Hidden
		if hid && m.o.Hidden == HiddenSkip {
			m.skip(at, "hidden")
			continue
		}
		op := (opacity*int(n.Opacity) + 127) / 255
		if n.Group {
			m.groupBlend(n, at)
			count += m.compose(dst, n.Children, p, op, hid)
			continue
		}
		if !m.usable(n, at) {
			continue
		}
		over(dst, n.Image, op)
		count++
	}
	return count
}

// add adds a sprite of img's pixels within the canvas at opacity op, trimmed, under a unique name: name, else its group path joined by _, else that with a number.
func (m *mapper) add(name, skin, at string, path []string, img *image.NRGBA, op, merged int) {
	r := img.Rect.Intersect(m.canvas)
	alpha := func(x, y int) int { return (int(img.Pix[img.PixOffset(x, y)+3])*op + 127) / 255 }
	trim := image.Rectangle{}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if alpha(x, y) > 0 {
				trim = trim.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if trim.Empty() {
		m.skip(at, "empty")
		return
	}
	pix := image.NewNRGBA(trim)
	for y := trim.Min.Y; y < trim.Max.Y; y++ {
		for x := trim.Min.X; x < trim.Max.X; x++ {
			if a := alpha(x, y); a > 0 {
				s, d := img.PixOffset(x, y), pix.PixOffset(x, y)
				copy(pix.Pix[d:d+3], img.Pix[s:s+3])
				pix.Pix[d+3] = uint8(a)
			}
		}
	}
	full := func(part string) string {
		if skin != "" {
			return skin + "/" + part
		}
		return part
	}
	part := name
	if m.names[full(part)] {
		in := path
		if skin != "" && len(in) > 0 {
			in = in[1:]
		}
		part = strings.Join(in, "_")
		for i := 2; m.names[full(part)]; i++ {
			part = strings.Join(in, "_") + "_" + strconv.Itoa(i)
		}
		m.res.Warnings = append(m.res.Warnings, fmt.Sprintf("layer %q: named %q, as %q is taken", at, full(part), full(name)))
	}
	m.names[full(part)] = true
	m.res.Sprites = append(m.res.Sprites, Sprite{Name: full(part), Part: part, Skin: skin, Layer: at, Merged: merged, X: trim.Min.X, Y: trim.Min.Y, W: trim.Dx(), H: trim.Dy(), Image: pix})
}

// hasAlpha reports whether img has a visible pixel in r outside the canvas.
func hasAlpha(img *image.NRGBA, r, canvas image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if !(image.Point{x, y}).In(canvas) && img.Pix[img.PixOffset(x, y)+3] != 0 {
				return true
			}
		}
	}
	return false
}

// over composites src at opacity (0-255) onto dst with source-over on non-premultiplied pixels, in integers so every platform gets the same bytes.
func over(dst, src *image.NRGBA, opacity int) {
	r := src.Rect.Intersect(dst.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			s, d := src.PixOffset(x, y), dst.PixOffset(x, y)
			sa := (int(src.Pix[s+3])*opacity + 127) / 255
			if sa == 0 {
				continue
			}
			da := int(dst.Pix[d+3])
			if sa == 255 || da == 0 {
				copy(dst.Pix[d:d+3], src.Pix[s:s+3])
				dst.Pix[d+3] = uint8(sa)
				continue
			}
			// Alpha in 255*255 units keeps the division exact until the end.
			oa := sa*255 + da*(255-sa)
			for c := range 3 {
				dst.Pix[d+c] = uint8((int(src.Pix[s+c])*sa*255 + int(dst.Pix[d+c])*da*(255-sa) + oa/2) / oa)
			}
			dst.Pix[d+3] = uint8((oa + 127) / 255)
		}
	}
}
