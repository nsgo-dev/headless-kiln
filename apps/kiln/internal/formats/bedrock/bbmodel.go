package bedrock

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
)

// BBModelFormat is the version of Blockbench's project format written.
const BBModelFormat = "4.10"

// uuid is a stable name-based UUID (version 5 layout) for one thing in the model, so the same model always writes the same project.
func uuid(id, kind string, n int) string {
	sum := sha1.Sum([]byte(fmt.Sprintf("%s/%s/%d", id, kind, n)))
	sum[6] = sum[6]&0x0f | 0x50
	sum[8] = sum[8]&0x3f | 0x80
	h := hex.EncodeToString(sum[:16])
	return strings.Join([]string{h[0:8], h[8:12], h[12:16], h[16:20], h[20:32]}, "-")
}

// BBModel writes the model as a Blockbench project in its Bedrock entity format, with texture (the atlas as PNG, named textureName) embedded, so it opens in Blockbench as it is. The project is in Blockbench's frame, so nothing is mirrored but the keys, which projects of format before 5.0 hold as Bedrock writes them (js/formats/bbmodel.js converts them on load).
func (r *Result) BBModel(name, textureName string, texture []byte) []byte {
	g := r.geo
	w, h, off := g.visibleBounds()
	tw, th := g.report.Texture[0], g.report.Texture[1]
	var elements []object
	groups := make([]object, len(g.bones))
	children := make([][]any, len(g.bones))
	cubeN, meshN := 0, 0
	for bi, b := range g.bones {
		for _, c := range b.cubes {
			faces := object{}
			for f := range 6 {
				var rect *uvRect
				if g.report.BoxUV {
					x, y, fw, fh := boxRegion(f, sub(c.to, c.from))
					rect = &uvRect{x: c.boxUV[0] + x, y: c.boxUV[1] + y, w: fw, h: fh}
				} else {
					rect = c.faces[f]
				}
				if rect == nil {
					faces = append(faces, member{faceNames[f], object{{"uv", [4]float64{}}, {"texture", nil}}})
					continue
				}
				faces = append(faces, member{faceNames[f], object{{"uv", [4]float64{round4(rect.x), round4(rect.y), round4(rect.x + rect.w), round4(rect.y + rect.h)}}, {"texture", 0}}})
			}
			id := uuid(g.id, "cube", cubeN)
			cubeN++
			el := object{
				{"name", b.name},
				{"box_uv", g.report.BoxUV},
				{"from", round4v(c.from)},
				{"to", round4v(c.to)},
				{"inflate", round4(c.inflate)},
				{"origin", round4v(b.pivot)},
			}
			if g.report.BoxUV {
				el = append(el, member{"uv_offset", c.boxUV})
			}
			el = append(el, member{"faces", faces}, member{"type", "cube"}, member{"uuid", id})
			elements = append(elements, el)
			children[bi] = append(children[bi], id)
		}
		if p := b.poly; p != nil {
			verts := object{}
			for i, v := range p.pos {
				verts = append(verts, member{fmt.Sprintf("v%d", i), round4v(sub(v, b.pivot))})
			}
			faces := object{}
			for i, t := range p.tris {
				uv := object{}
				var vs []string
				for k := range 3 {
					key := fmt.Sprintf("v%d", t[k])
					vs = append(vs, key)
					uv = append(uv, member{key, [2]float64{round4(p.uv[3*i+k][0]), round4(p.uv[3*i+k][1])}})
				}
				faces = append(faces, member{fmt.Sprintf("f%d", i), object{{"uv", uv}, {"vertices", vs}, {"texture", 0}}})
			}
			id := uuid(g.id, "mesh", meshN)
			meshN++
			elements = append(elements, object{
				{"name", b.name},
				{"origin", round4v(b.pivot)},
				{"rotation", Vec3{}},
				{"vertices", verts},
				{"faces", faces},
				{"type", "mesh"},
				{"uuid", id},
			})
			children[bi] = append(children[bi], id)
		}
	}
	// Groups nest bottom up: a bone's group is complete once its children, listed after it, have been added.
	for bi := len(g.bones) - 1; bi >= 0; bi-- {
		b := g.bones[bi]
		groups[bi] = object{
			{"name", b.name},
			{"origin", round4v(b.pivot)},
			{"rotation", round4v(b.rot)},
			{"uuid", uuid(g.id, "bone", bi)},
			{"export", true},
			{"isOpen", true},
			{"visibility", true},
			{"children", append([]any{}, children[bi]...)},
		}
		if b.parent >= 0 {
			children[b.parent] = append([]any{groups[bi]}, children[b.parent]...)
		}
	}
	var outliner []any
	for bi, b := range g.bones {
		if b.parent < 0 {
			outliner = append(outliner, groups[bi])
		}
	}
	var anims []object
	for ci, c := range r.Report.Clips {
		ck := g.clips[ci]
		animators := object{}
		for _, bk := range ck.bones {
			var kfs []object
			n := 0
			for _, track := range []struct {
				name string
				vals []Vec3
			}{{"rotation", bk.rot}, {"position", bk.pos}, {"scale", bk.scl}} {
				for k, t := range ck.times {
					if track.vals == nil {
						break
					}
					v := track.vals[k]
					kfs = append(kfs, object{
						{"channel", track.name},
						{"data_points", []object{{{"x", v[0]}, {"y", v[1]}, {"z", v[2]}}}},
						{"uuid", uuid(g.id, fmt.Sprintf("key/%d/%d", ci, bk.bone), n)},
						{"time", t},
						{"interpolation", "linear"},
					})
					n++
				}
			}
			animators = append(animators, member{uuid(g.id, "bone", bk.bone), object{{"name", g.bones[bk.bone].name}, {"type", "bone"}, {"keyframes", kfs}}})
		}
		loop := "once"
		if c.Loop {
			loop = "loop"
		}
		anims = append(anims, object{
			{"uuid", uuid(g.id, "animation", ci)},
			{"name", c.Name},
			{"loop", loop},
			{"length", c.Length},
			{"snapping", 24},
			{"animators", animators},
		})
	}
	doc := object{
		{"meta", object{{"format_version", BBModelFormat}, {"model_format", "bedrock"}, {"box_uv", g.report.BoxUV}}},
		{"name", name},
		{"model_identifier", strings.TrimPrefix(g.id, "geometry.")},
		{"visible_box", [3]float64{w, h, off[1]}},
		{"resolution", object{{"width", tw}, {"height", th}}},
		{"elements", elements},
		{"outliner", outliner},
		{"textures", []object{{
			{"name", textureName},
			{"id", "0"},
			{"width", tw},
			{"height", th},
			{"uv_width", tw},
			{"uv_height", th},
			{"render_mode", "default"},
			{"uuid", uuid(g.id, "texture", 0)},
			{"relative_path", textureName},
			{"source", "data:image/png;base64," + base64.StdEncoding.EncodeToString(texture)},
		}}},
	}
	if len(anims) > 0 {
		doc = append(doc, member{"animations", anims})
	}
	return encode(doc)
}
