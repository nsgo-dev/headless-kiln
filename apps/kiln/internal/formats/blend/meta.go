package blend

import (
	"errors"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendmeta"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

func init() {
	objectReaders["metaball"] = func(r *reader, o *Object, data Value) {
		if data.Valid() {
			r.metaballs = append(r.metaballs, o)
		}
	}
}

// Metaball element flags (MetaElem.flag).
const (
	meNegative = 1 << 1
	meHide     = 1 << 3
)

// polygonizeMetaballs sets the mesh of each metaball family's base object, once every object's world transform is known. A family is the metaball objects whose names match but for a numeric suffix (Blob, Blob.001, Blob.002); its base, the one whose name sorts first, holds the surface all their elements make, in its own space at its own resolution and threshold, and the others are left empty, as Blender evaluates them.
func (r *reader) polygonizeMetaballs() {
	families := map[string][]*Object{}
	var keys []string
	for _, o := range r.metaballs {
		k := metaFamily(o.Name)
		if families[k] == nil {
			keys = append(keys, k)
		}
		families[k] = append(families[k], o)
	}
	for _, k := range keys {
		fam := families[k]
		base := slices.MinFunc(fam, func(a, b *Object) int { return strings.Compare(a.Name, b.Name) })
		r.metaball(base, fam)
	}
}

// metaFamily is the family name of a metaball object: its name without a numeric suffix.
func metaFamily(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i < 0 || i == len(name)-1 || strings.Trim(name[i+1:], "0123456789") != "" {
		return name
	}
	return name[:i]
}

// metaball sets base.Mesh to the surface the elements of the family's objects make, and its material slots.
func (r *reader) metaball(base *Object, fam []*Object) {
	data := base.Value.Get("data")
	toBase, ok := base.World.Inverse()
	if !ok {
		r.warn("metaball", base.Name, "the object is scaled to nothing and is left out%s", keepGLTF)
		return
	}
	var elems []blendmeta.Element
	for _, o := range fam {
		m := polymesh.Identity()
		if o != base {
			m = toBase.Mul(o.World)
		}
		for _, e := range o.Value.Get("data").List("elems") {
			flag := e.Int("flag")
			if flag&meHide != 0 {
				continue
			}
			q := e.Floats("quat")
			el := blendmeta.Element{
				Kind:      blendmeta.Kind(e.Int("type")),
				Matrix:    m.Mul(compose([3]float64{e.Float("x"), e.Float("y"), e.Float("z")}, quatRot(q), [3]float64{1, 1, 1})),
				Radius:    e.Float("rad"),
				Stiffness: e.Float("s"),
				Size:      [3]float64{e.Float("expx"), e.Float("expy"), e.Float("expz")},
				Negative:  flag&meNegative != 0,
			}
			elems = append(elems, el)
		}
	}
	size := data.Float("wiresize")
	if r.render() {
		size = data.Float("rendersize")
	}
	mm, err := blendmeta.Polygonize(elems, size, data.Float("thresh"))
	if err != nil {
		if errors.Is(err, blendmeta.ErrTooFine) {
			r.warn("metaball", base.Name, "the resolution is too fine to polygonize and the metaball is left out%s", keepGLTF)
		} else {
			r.warn("metaball", base.Name, "the metaball is left out: %v%s", err, keepGLTF)
		}
		return
	}
	if mm == nil {
		return
	}
	m := &Mesh{Name: data.IDName(), Value: data, FaceOffsets: mm.FaceOffsets, CornerVerts: mm.CornerVerts}
	m.Positions = make([][3]float32, len(mm.Positions))
	for i, p := range mm.Positions {
		m.Positions[i] = [3]float32{float32(p[0]), float32(p[1]), float32(p[2])}
	}
	m.Materials = r.dataMaterials(data)
	base.Mesh = m
	base.Materials = r.slots(base.Value, m.Materials)
}
