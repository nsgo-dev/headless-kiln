package rig2d

import (
	"github.com/nsgo-dev/nsgo-game/pkg/skeletal"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// NSGoSkel returns the NSGo Game skeletal rig (.skel.yaml) in its canonical form: the bones in setup pose in NSGo's screen convention (y down, radians clockwise, the root's head at the origin), one slot per part back to front on its slot bone, and each part as one weighted mesh attachment holding every region, its vertices in the slot bone's space and UVs on the part's frame of the TexturePackerJSON atlas, and the rig's Animations. NSGo Game's meshes have no hull, so nothing is lost by keeping the regions together.
func (r *Rig) NSGoSkel() ([]byte, error) {
	fr := r.frames(false)
	o := r.Origin()
	sd := &skeletal.SkeletonData{Version: skeletal.FormatVersion, Skins: map[string]skeletal.Skin{"default": {}}}
	for i, b := range r.Bones {
		f := fr[i]
		sd.Bones = append(sd.Bones, skeletal.BoneData{Name: b.Name, Parent: b.ParentName, X: float32(round4(f.lx)), Y: float32(round4(f.ly)), Rotation: float32(f.la), ScaleX: 1, ScaleY: 1, Length: float32(round4(b.Length()))})
	}
	for _, m := range r.Meshes {
		bone := r.Bones[m.Bone].Name
		sd.Slots = append(sd.Slots, skeletal.SlotData{Name: m.Name, Bone: bone, Alpha: 1})
		f := fr[m.Bone]
		mesh := &skeletal.MeshAttachment{}
		for vi, v := range m.Vertices {
			mesh.UVs = append(mesh.UVs, float32(round4((v[0]-float64(m.Rect[0]))/float64(m.Rect[2]))), float32(round4((v[1]-float64(m.Rect[1]))/float64(m.Rect[3]))))
			x, y := rotate(v[0]-o[0]-f.wx, v[1]-o[1]-f.wy, -f.wa)
			mesh.Vertices = append(mesh.Vertices, float32(round4(x)), float32(round4(y)))
			ws := make([]skeletal.MeshWeight, len(m.Weights[vi]))
			for k, w := range m.Weights[vi] {
				ws[k] = skeletal.MeshWeight{Bone: r.Bones[w.Bone].Name, Weight: float32(w.Weight)}
			}
			mesh.Weights = append(mesh.Weights, ws)
		}
		for _, t := range m.Triangles {
			mesh.Triangles = append(mesh.Triangles, uint16(t[0]), uint16(t[1]), uint16(t[2]))
		}
		sd.Skins["default"][m.Name] = skeletal.Attachment{Frame: m.Name, ScaleX: 1, ScaleY: 1, Mesh: mesh}
	}
	sd.Animations = r.nsgoAnimations()
	return skeletal.Encode(sd)
}

// TexturePackerJSON returns the atlas page as a TexturePacker JSON Hash, which NSGo Game's sprite.LoadAtlas reads: one untrimmed frame per part, named after it.
func (r *Rig) TexturePackerJSON(p Page, image string) ([]byte, error) {
	res := &mediasprite.SpriteAtlasResult{Width: p.Image.Bounds().Dx(), Height: p.Image.Bounds().Dy()}
	for i, m := range r.Meshes {
		g := p.Regions[i]
		res.Entries = append(res.Entries, mediasprite.SpriteAtlasEntry{Name: m.Name, Frame: mediasprite.SpriteRect{X: g[0], Y: g[1], W: g[2], H: g[3]}, SpriteSourceSize: mediasprite.SpriteRect{W: g[2], H: g[3]}, SourceSize: mediasprite.SpriteSize{W: g[2], H: g[3]}})
	}
	data, _, err := mediasprite.EncodeSpriteAtlasMetadata(res, mediasprite.SpriteAtlasFormatPhaser, image)
	return data, err
}
