package bedrock

import (
	"bytes"
	"encoding/json"
	"strconv"
)

// object is a JSON object that keeps its keys in the order they were added, as Bedrock's files list them.
type object []member

type member struct {
	key string
	val any
}

func (o object) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, m := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(m.key)
		b.Write(k)
		b.WriteByte(':')
		v, err := json.Marshal(m.val)
		if err != nil {
			return nil, err
		}
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func encode(v any) []byte {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		// Every value written is built here from numbers, strings and objects, which always marshal.
		panic(err)
	}
	return append(inlineLeafArrays(data), '\n')
}

// inlineLeafArrays puts each array of scalars, such as a point or a UV, on one line, as Bedrock's files are written.
func inlineLeafArrays(data []byte) []byte {
	out := make([]byte, 0, len(data))
	for i := 0; i < len(data); i++ {
		c := data[i]
		if c == '"' {
			j := skipString(data, i)
			out = append(out, data[i:j]...)
			i = j - 1
			continue
		}
		if c != '[' {
			out = append(out, c)
			continue
		}
		// Find the closing bracket; give up on inlining at a nested array or object.
		var items [][]byte
		var item []byte
		j, leaf := i+1, true
		for ; j < len(data) && data[j] != ']'; j++ {
			switch data[j] {
			case '[', '{':
				leaf = false
			case '"':
				k := skipString(data, j)
				item = append(item, data[j:k]...)
				j = k - 1
				continue
			case ',':
				items, item = append(items, item), nil
				continue
			case ' ', '\n', '\t':
				continue
			}
			if !leaf {
				break
			}
			item = append(item, data[j])
		}
		if !leaf || j >= len(data) {
			out = append(out, c)
			continue
		}
		if len(item) > 0 {
			items = append(items, item)
		}
		out = append(out, '[')
		out = append(out, bytes.Join(items, []byte(", "))...)
		out = append(out, ']')
		i = j
	}
	return out
}

// skipString returns the index just past the JSON string starting at data[i].
func skipString(data []byte, i int) int {
	for j := i + 1; j < len(data); j++ {
		switch data[j] {
		case '\\':
			j++
		case '"':
			return j + 1
		}
	}
	return len(data)
}

// Geometry format versions: 1.12.0 is the first with bone and cube rotation as written here, 1.16.0 adds poly meshes.
const (
	GeometryFormat     = "1.12.0"
	PolyGeometryFormat = "1.16.0"
	AnimationFormat    = "1.8.0"
)

// encodeGeometry writes g as a Bedrock geometry file: every point mirrored in X, cubes from their lowest corner.
func (g *geo) encodeGeometry() []byte {
	w, h, off := g.visibleBounds()
	desc := object{
		{"identifier", g.id},
		{"texture_width", g.report.Texture[0]},
		{"texture_height", g.report.Texture[1]},
		{"visible_bounds_width", w},
		{"visible_bounds_height", h},
		{"visible_bounds_offset", off},
	}
	format := GeometryFormat
	var bones []object
	for _, b := range g.bones {
		bo := object{{"name", b.name}}
		if b.parent >= 0 {
			bo = append(bo, member{"parent", g.bones[b.parent].name})
		}
		bo = append(bo, member{"pivot", round4v(mirror(b.pivot))})
		if r := round4v(mirrorRot(b.rot)); r != (Vec3{}) {
			bo = append(bo, member{"rotation", r})
		}
		if len(b.cubes) > 0 {
			var cubes []object
			for _, c := range b.cubes {
				size := round4v(sub(c.to, c.from))
				co := object{{"origin", round4v(Vec3{-c.to[0], c.from[1], c.from[2]})}, {"size", size}}
				if c.inflate != 0 {
					co = append(co, member{"inflate", round4(c.inflate)})
				}
				if g.report.BoxUV {
					co = append(co, member{"uv", c.boxUV})
				} else {
					uv := object{}
					for f, r := range c.faces {
						if r != nil {
							uv = append(uv, member{faceNames[f], object{{"uv", [2]float64{r.x, r.y}}, {"uv_size", [2]float64{r.w, r.h}}}})
						}
					}
					co = append(co, member{"uv", uv})
				}
				cubes = append(cubes, co)
			}
			bo = append(bo, member{"cubes", cubes})
		}
		if p := b.poly; p != nil {
			format = PolyGeometryFormat
			pos := make([]Vec3, len(p.pos))
			for i, v := range p.pos {
				pos[i] = round4v(mirror(v))
			}
			norm := make([]Vec3, len(p.norm))
			for i, v := range p.norm {
				norm[i] = round4v(mirror(v))
			}
			uvs := make([][2]float64, len(p.uv))
			for i, v := range p.uv {
				uvs[i] = [2]float64{round4(v[0] / float64(g.report.Texture[0])), round4(1 - v[1]/float64(g.report.Texture[1]))}
			}
			polys := make([][3][3]int, len(p.tris))
			for i, t := range p.tris {
				for k := range 3 {
					polys[i][k] = [3]int{t[k], i, 3*i + k}
				}
			}
			bo = append(bo, member{"poly_mesh", object{{"normalized_uvs", true}, {"positions", pos}, {"normals", norm}, {"uvs", uvs}, {"polys", polys}}})
		}
		bones = append(bones, bo)
	}
	return encode(object{
		{"format_version", format},
		{"minecraft:geometry", []object{{{"description", desc}, {"bones", bones}}}},
	})
}

// encodeAnimations writes the clips as a Bedrock animation file, with linear keys at the clips' own key times.
func (g *geo) encodeAnimations(clips []clipKeys) ([]byte, []ClipReport) {
	anims := object{}
	var reps []ClipReport
	used := map[string]bool{}
	for _, c := range clips {
		bones := object{}
		keys := 0
		for _, bk := range c.bones {
			ch := object{}
			for _, track := range []struct {
				name string
				vals []Vec3
			}{{"rotation", bk.rot}, {"position", bk.pos}, {"scale", bk.scl}} {
				if track.vals == nil {
					continue
				}
				frames := object{}
				for k, t := range c.times {
					frames = append(frames, member{timeKey(t), track.vals[k]})
				}
				keys += len(frames)
				ch = append(ch, member{track.name, frames})
			}
			bones = append(bones, member{g.bones[bk.bone].name, ch})
		}
		name := animName(g.id, c.name)
		for n := 2; used[name]; n++ {
			name = animName(g.id, c.name) + "_" + strconv.Itoa(n)
		}
		used[name] = true
		a := object{}
		if c.loop {
			a = append(a, member{"loop", true})
		}
		a = append(a, member{"animation_length", c.length}, member{"bones", bones})
		anims = append(anims, member{name, a})
		reps = append(reps, ClipReport{Name: name, Length: c.length, Loop: c.loop, Bones: len(c.bones), Keys: keys})
	}
	return encode(object{{"format_version", AnimationFormat}, {"animations", anims}}), reps
}
