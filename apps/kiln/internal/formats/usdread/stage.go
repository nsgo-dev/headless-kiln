package usdread

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
)

// ErrCrate is returned, wrapped, for a binary USD (usdc crate) layer.
var ErrCrate = errors.New("binary USD (.usdc crate) layers are not supported yet; save the stage as .usda text, as usdcat -o <file>.usda or Blender's USD export with ASCII on does")

// Warning is one feature of a stage the reader left out or approximated.
type Warning struct {
	// Kind names the feature, such as variant, inherits, skeleton or subdivision.
	Kind string `json:"kind"`
	// Target names the prim or layer it was found on.
	Target string `json:"target,omitempty"`
	// Detail says what was done instead.
	Detail string `json:"detail,omitempty"`
}

// Stage is a composed stage: its root layer's metadata and the prims composed from every layer it reaches.
type Stage struct {
	// Root holds the composed root prims as its children.
	Root *Prim
	Meta map[string]Value
	// Layers lists every layer read, the root layer first.
	Layers   []string
	Warnings []Warning
}

// maxArcs bounds the references, payloads and sublayers one stage may follow, maxLayerDepth how deeply layers may reach one another, and maxPrims how many prims the arcs may copy in, so that references fanning out over one another cannot grow the stage without bound.
const (
	maxArcs       = 10000
	maxLayerDepth = 64
	maxPrims      = 1 << 20
)

type composer struct {
	fsys     fs.FS
	parsed   map[string]*Layer
	composed map[string]*Prim
	loading  map[string]bool
	st       *Stage
	arcs     int
	prims    int
	warned   map[string]bool
}

// Open reads the layer name from fsys and composes the stage it roots: its sublayers, and the references and payloads of its prims to prims in other text layers of fsys (or in itself), each layer's asset paths resolved against its own directory, and the variant each variant set selects. Inherits and specializes arcs, and variant sets without a selection, are reported as warnings and left out.
func Open(fsys fs.FS, name string) (*Stage, error) {
	c := &composer{fsys: fsys, parsed: map[string]*Layer{}, composed: map[string]*Prim{}, loading: map[string]bool{}, warned: map[string]bool{}}
	c.st = &Stage{}
	root, l, err := c.compose(path.Clean(name), 0)
	if err != nil {
		return nil, err
	}
	c.st.Root = root
	c.st.Meta = l.Meta
	return c.st, nil
}

// OpenUSDZ composes the stage of a .usdz package: the zip's first file is its root layer, which must be a text layer, and the package is the file system its asset paths resolve in, returned for reading the textures.
func OpenUSDZ(data []byte) (*Stage, fs.FS, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, fmt.Errorf("usdz: %w", err)
	}
	if len(zr.File) == 0 {
		return nil, nil, errors.New("usdz: the package holds no files")
	}
	first := zr.File[0].Name
	switch strings.ToLower(path.Ext(first)) {
	case ".usdc":
		return nil, nil, fmt.Errorf("usdz: its root layer %s: %w", first, ErrCrate)
	case ".usda", ".usd":
	default:
		return nil, nil, fmt.Errorf("usdz: its first file %s is not a USD layer", first)
	}
	st, err := Open(zr, first)
	if err != nil {
		return nil, nil, fmt.Errorf("usdz: %w", err)
	}
	return st, zr, nil
}

func (c *composer) warn(kind, target, detail string) {
	key := kind + "\x00" + target + "\x00" + detail
	if c.warned[key] {
		return
	}
	c.warned[key] = true
	c.st.Warnings = append(c.st.Warnings, Warning{Kind: kind, Target: target, Detail: detail})
}

func (c *composer) parse(name string) (*Layer, error) {
	if l, ok := c.parsed[name]; ok {
		return l, nil
	}
	if !fs.ValidPath(name) {
		return nil, fmt.Errorf("layer %s lies outside the directory the stage is read from", name)
	}
	data, err := fs.ReadFile(c.fsys, name)
	if err != nil {
		return nil, err
	}
	l, err := Parse(data, name)
	if err != nil {
		return nil, err
	}
	c.parsed[name] = l
	c.st.Layers = append(c.st.Layers, name)
	return l, nil
}

// compose returns the pseudo-root of layer name composed with its sublayers and arcs, and the layer.
func (c *composer) compose(name string, depth int) (*Prim, *Layer, error) {
	if c.loading[name] {
		return nil, nil, fmt.Errorf("layer %s reaches itself through its sublayers, references or payloads", name)
	}
	if depth > maxLayerDepth {
		return nil, nil, fmt.Errorf("layers reach more than %d deep at %s", maxLayerDepth, name)
	}
	l, err := c.parse(name)
	if err != nil {
		return nil, nil, err
	}
	if root, ok := c.composed[name]; ok {
		return root, l, nil
	}
	c.loading[name] = true
	defer delete(c.loading, name)
	root := &Prim{Specifier: "def", Meta: map[string]Value{}, Attrs: map[string]*Attr{}}
	for _, p := range l.Prims {
		root.Children = append(root.Children, clonePrim(p))
	}
	for _, s := range l.SubLayers {
		if err := c.count(); err != nil {
			return nil, nil, err
		}
		sub, _, err := c.compose(s, depth+1)
		if err != nil {
			if errors.Is(err, ErrCrate) || !errors.Is(err, fs.ErrNotExist) {
				return nil, nil, fmt.Errorf("sublayer of %s: %w", name, err)
			}
			c.warn("sublayer", name, fmt.Sprintf("sublayer %s is missing and left out", s))
			continue
		}
		mergeInto(root, clonePrim(sub))
	}
	for _, p := range root.Children {
		if err := c.resolve(p, "/"+p.Name, depth, nil); err != nil {
			return nil, nil, err
		}
	}
	c.composed[name] = root
	return root, l, nil
}

func (c *composer) count() error {
	c.arcs++
	if c.arcs > maxArcs {
		return fmt.Errorf("the stage follows more than %d composition arcs", maxArcs)
	}
	return nil
}

// resolve composes the variants and arcs of p, at primPath, and of its descendants into them, weaker than p's own opinions. active holds the internal references being composed on the way down to p: one met again would copy its target into itself without end, so it is reported and left out.
func (c *composer) resolve(p *Prim, primPath string, depth int, active map[string]bool) error {
	applied := map[string]bool{}
	for done := 0; ; {
		changed := false
		for _, set := range slices.Clone(p.VariantOrder) {
			if applied[set] {
				continue
			}
			applied[set] = true
			changed = true
			sel := ""
			if v, ok := p.Meta["variants"]; ok && v.Kind == KindDict {
				d := v.Dict[set]
				sel = d.Text()
			}
			variant := p.Variants[set][sel]
			if variant == nil {
				c.warn("variant", primPath, fmt.Sprintf("variant set %s selects no variant it holds; none is applied", set))
				continue
			}
			if len(p.Variants[set]) > 1 {
				c.warn("variant", primPath, fmt.Sprintf("variant set %s: %s is applied, the other variants are left out", set, sel))
			}
			mergeInto(p, clonePrim(variant))
		}
		for ; done < len(p.Refs); done++ {
			changed = true
			if err := c.count(); err != nil {
				return err
			}
			r := p.Refs[done]
			if r.Asset == "" {
				key := r.Layer + "\x00" + r.Target
				if active[key] {
					c.warn("reference", primPath, fmt.Sprintf("the internal reference %s reaches itself and is left out", r.Target))
					continue
				}
				active = maps.Clone(active)
				if active == nil {
					active = map[string]bool{}
				}
				active[key] = true
			}
			if err := c.reference(p, primPath, r, depth); err != nil {
				return err
			}
		}
		if !changed {
			break
		}
	}
	p.Refs, p.Variants, p.VariantOrder = nil, nil, nil
	for _, a := range p.Arcs {
		c.warn(a, primPath, a+" arcs are not composed; the prim keeps only its own opinions and its references'")
	}
	p.Arcs = nil
	for _, ch := range p.Children {
		if err := c.resolve(ch, primPath+"/"+ch.Name, depth, active); err != nil {
			return err
		}
	}
	return nil
}

// reference merges the prim r targets into p as weaker opinions, its paths moved under primPath.
func (c *composer) reference(p *Prim, primPath string, r Ref, depth int) error {
	kind := "reference"
	if r.Payload {
		kind = "payload"
	}
	var src *Prim
	target := r.Target
	if r.Asset == "" {
		l := c.parsed[r.Layer]
		if l == nil || target == "" {
			c.warn(kind, primPath, "an internal "+kind+" names no prim and is left out")
			return nil
		}
		src = findPrim(&Prim{Children: l.Prims}, target)
	} else {
		root, l, err := c.compose(r.Asset, depth+1)
		if err != nil {
			if errors.Is(err, ErrCrate) || !errors.Is(err, fs.ErrNotExist) && !strings.Contains(err.Error(), "outside the directory") {
				return fmt.Errorf("%s %s of %s: %w", kind, r.Raw, primPath, err)
			}
			c.warn(kind, primPath, fmt.Sprintf("%s %s cannot be read (%v) and is left out", kind, r.Raw, err))
			return nil
		}
		if target == "" {
			dp := l.Meta["defaultPrim"]
			target = "/" + dp.Text()
			if target == "/" && len(root.Children) > 0 {
				target = "/" + root.Children[0].Name
				c.warn(kind, primPath, fmt.Sprintf("%s has no defaultPrim; its first prim %s is referenced", r.Raw, target))
			}
		}
		src = findPrim(root, target)
	}
	if src == nil {
		c.warn(kind, primPath, fmt.Sprintf("%s %s%s names no prim there and is left out", kind, r.Raw, target))
		return nil
	}
	c.prims += countPrims(src)
	if c.prims > maxPrims {
		return fmt.Errorf("the stage's composition arcs copy in more than %d prims", maxPrims)
	}
	cl := clonePrim(src)
	cl.Name = p.Name
	remapPrim(cl, target, primPath)
	mergeInto(p, cl)
	return nil
}

// findPrim returns the prim at the absolute path p under root, nil when there is none.
func findPrim(root *Prim, p string) *Prim {
	segs := strings.Split(strings.Trim(p, "/"), "/")
	cur := root
	for _, s := range segs {
		if s == "" {
			return nil
		}
		cur = cur.Child(s)
		if cur == nil {
			return nil
		}
	}
	return cur
}

// countPrims returns how many prims p holds, itself, its descendants and its variants included.
func countPrims(p *Prim) int {
	n := 1
	for _, ch := range p.Children {
		n += countPrims(ch)
	}
	for _, vs := range p.Variants {
		for _, v := range vs {
			n += countPrims(v)
		}
	}
	return n
}

func clonePrim(p *Prim) *Prim {
	out := &Prim{Specifier: p.Specifier, Type: p.Type, Name: p.Name, Meta: make(map[string]Value, len(p.Meta)), Attrs: make(map[string]*Attr, len(p.Attrs)), AttrOrder: slices.Clone(p.AttrOrder), Refs: slices.Clone(p.Refs), VariantOrder: slices.Clone(p.VariantOrder), Arcs: slices.Clone(p.Arcs)}
	for k, v := range p.Meta {
		out.Meta[k] = v
	}
	for k, a := range p.Attrs {
		ca := *a
		ca.Connect, ca.Targets = slices.Clone(a.Connect), slices.Clone(a.Targets)
		out.Attrs[k] = &ca
	}
	for _, ch := range p.Children {
		out.Children = append(out.Children, clonePrim(ch))
	}
	if p.Variants != nil {
		out.Variants = map[string]map[string]*Prim{}
		for set, vs := range p.Variants {
			out.Variants[set] = map[string]*Prim{}
			for n, v := range vs {
				out.Variants[set][n] = clonePrim(v)
			}
		}
	}
	return out
}

// remapPrim moves every path in p's connections and relationship targets from under from to under to, as a reference does with the paths of the prim it brings in.
func remapPrim(p *Prim, from, to string) {
	remap := func(ps []string) {
		for i, s := range ps {
			if s == from || strings.HasPrefix(s, from+"/") || strings.HasPrefix(s, from+".") {
				ps[i] = to + s[len(from):]
			}
		}
	}
	for _, a := range p.Attrs {
		remap(a.Connect)
		remap(a.Targets)
	}
	for _, ch := range p.Children {
		remapPrim(ch, from, to)
	}
	for _, vs := range p.Variants {
		for _, v := range vs {
			remapPrim(v, from, to)
		}
	}
}

// mergeInto composes weak into strong: strong's opinions win, weak fills what strong does not author.
func mergeInto(strong, weak *Prim) {
	if strong.Type == "" {
		strong.Type = weak.Type
	}
	if strong.Specifier == "over" && weak.Specifier != "over" {
		strong.Specifier = weak.Specifier
	}
	for k, v := range weak.Meta {
		if _, ok := strong.Meta[k]; !ok {
			strong.Meta[k] = v
		}
	}
	for _, name := range weak.AttrOrder {
		wa := weak.Attrs[name]
		if sa := strong.Attrs[name]; sa != nil {
			mergeAttr(sa, wa)
			continue
		}
		strong.Attrs[name] = wa
		strong.AttrOrder = append(strong.AttrOrder, name)
	}
	for _, wc := range weak.Children {
		if sc := strong.Child(wc.Name); sc != nil {
			mergeInto(sc, wc)
			continue
		}
		strong.Children = append(strong.Children, wc)
	}
	strong.Refs = append(strong.Refs, weak.Refs...)
	strong.Arcs = append(strong.Arcs, weak.Arcs...)
	for _, set := range weak.VariantOrder {
		if strong.Variants == nil {
			strong.Variants = map[string]map[string]*Prim{}
		}
		if _, ok := strong.Variants[set]; !ok {
			strong.Variants[set] = weak.Variants[set]
			strong.VariantOrder = append(strong.VariantOrder, set)
		}
	}
}

// mergeAttr fills the fields of strong that weak authors and strong does not.
func mergeAttr(strong, weak *Attr) {
	if strong.Type == "" {
		strong.Type, strong.Array = weak.Type, weak.Array
	}
	strong.Uniform = strong.Uniform || weak.Uniform
	if strong.Default == nil {
		strong.Default = weak.Default
	}
	if strong.Samples == nil {
		strong.Samples = weak.Samples
	}
	if len(strong.Connect) == 0 {
		strong.Connect = weak.Connect
	}
	if len(strong.Targets) == 0 {
		strong.Targets = weak.Targets
	}
	if strong.Meta == nil {
		strong.Meta = weak.Meta
	} else {
		for k, v := range weak.Meta {
			if _, ok := strong.Meta[k]; !ok {
				strong.Meta[k] = v
			}
		}
	}
}
