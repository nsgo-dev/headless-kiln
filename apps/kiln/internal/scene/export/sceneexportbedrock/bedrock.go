// Package sceneexportbedrock reads a built scene into the bones, triangles and sampled clips formats/bedrock writes as a Minecraft Bedrock entity model.
package sceneexportbedrock

import (
	"fmt"
	"image"
	"image/draw"
	"math"
	"slices"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/bedrock"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Model reads b as it stands: a bone for every node that draws or deforms something, and its ancestors up to the scene's layers, each visible triangle on the node that moves it (for a skinned triangle, the joint its corners weigh most), and, with clips, every glTF clip of b's models sampled at its keys.
func Model(b *scenemodel.Built, clips bool) (*bedrock.Model, error) {
	b = sceneuvsets.OneSet(b, false)
	layers := map[*scene3d.Node]bool{}
	var root *scene3d.Node
	for _, l := range b.Layers {
		layers[l] = true
		root = l.Parent()
	}
	needed := map[*scene3d.Node]bool{}
	mark := func(n *scene3d.Node) {
		for cur := n; cur != nil && !layers[cur] && cur != root && !needed[cur]; cur = cur.Parent() {
			needed[cur] = true
		}
	}
	var drawables []*scenemodel.Drawable
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		drawables = append(drawables, d)
		mark(d.Node)
		if d.Skin != nil {
			for _, j := range d.Skin.Joints {
				mark(j)
			}
		}
	}

	// Bones in depth-first order of the scene, so parents come first and the order follows the document.
	m := &bedrock.Model{}
	index := map[*scene3d.Node]int{}
	var nodes []*scene3d.Node
	names := map[string]int{}
	var walk func(n *scene3d.Node, parent int)
	walk = func(n *scene3d.Node, parent int) {
		if needed[n] {
			name := n.Name
			if name == "" {
				name = "bone"
			}
			if names[name]++; names[name] > 1 {
				name += "_" + strconv.Itoa(names[name])
			}
			wt := n.WorldTransform()
			index[n] = len(m.Bones)
			nodes = append(nodes, n)
			m.Bones = append(m.Bones, bedrock.Bone{Name: name, Parent: parent, Origin: vec(wt.Pos), Rot: quat(wt.Rot)})
			parent = index[n]
		}
		for _, c := range n.Children() {
			walk(c, parent)
		}
	}
	var tops []*scene3d.Node
	if root != nil {
		tops = root.Children()
	} else {
		ids := make([]string, 0, len(b.Layers))
		for id := range b.Layers {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		for _, id := range ids {
			tops = append(tops, b.Layers[id])
		}
	}
	for _, t := range tops {
		if layers[t] {
			for _, c := range t.Children() {
				walk(c, -1)
			}
		} else {
			walk(t, -1)
		}
	}

	textures := map[image.Image]int{}
	for _, d := range drawables {
		for pi := range d.Parts {
			addPart(m, d, pi, index, textures)
		}
	}
	if clips {
		if err := sampleClips(b, m, nodes); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func addPart(m *bedrock.Model, d *scenemodel.Drawable, pi int, index map[*scene3d.Node]int, textures map[image.Image]int) {
	p := &d.Parts[pi]
	posed, toWorld := d.PosedMesh(pi)
	n := len(posed.Positions)
	if n < 3 {
		return
	}
	world := make([]bedrock.Vec3, n)
	for i, v := range posed.Positions {
		world[i] = vec(toWorld.TransformPoint(v))
	}
	base := p.Material.BaseColor
	if base == (math3d.Vec4{}) {
		base = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	}
	colors := make([][4]float64, n)
	for i := range n {
		c := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
		switch {
		case len(p.VertexColors) == n:
			c = p.VertexColors[i]
		case len(p.Mesh.LinearColors) == n:
			c = p.Mesh.LinearColors[i]
		}
		colors[i] = [4]float64{float64(base.X * c.X), float64(base.Y * c.Y), float64(base.Z * c.Z), float64(base.W * c.W)}
	}
	tex := -1
	hasUV := len(p.Mesh.UVs) == n
	if t := p.Material.BaseColorTexture; t != nil && t.Image != nil && hasUV {
		ti, ok := textures[t.Image]
		if !ok {
			ti = len(m.Textures)
			textures[t.Image] = ti
			img := image.NewNRGBA(t.Image.Bounds())
			draw.Draw(img, img.Rect, t.Image, img.Rect.Min, draw.Src)
			m.Textures = append(m.Textures, img)
		}
		tex = ti
	}
	skinned := d.Skin != nil && p.Skin != nil && len(p.Skin.Joints) == n && len(p.Skin.Weights) == n
	rigid, ok := index[d.Node]
	if !ok {
		return
	}
	corner := func(t int) int {
		if len(posed.Indices) > 0 {
			return int(posed.Indices[t])
		}
		return t
	}
	count := n
	if len(posed.Indices) > 0 {
		count = len(posed.Indices)
	}
	for t := 0; t+2 < count; t += 3 {
		c := [3]int{corner(t), corner(t + 1), corner(t + 2)}
		if c[0] >= n || c[1] >= n || c[2] >= n {
			continue
		}
		bone := rigid
		if skinned {
			bone = heaviestJoint(d, p.Skin, c, index, rigid)
		}
		bb := &m.Bones[bone]
		inv := qconj(bb.Rot)
		tri := bedrock.Tri{Tex: tex}
		for k, v := range c {
			tri.P[k] = qrot(inv, sub(world[v], bb.Origin))
			tri.Color[k] = colors[v]
			if hasUV {
				tri.UV[k] = [2]float64{float64(p.Mesh.UVs[v].X), float64(p.Mesh.UVs[v].Y)}
			}
		}
		bb.Tris = append(bb.Tris, tri)
	}
}

// heaviestJoint is the bone of the joint the triangle's corners weigh most, the lowest joint on a tie, or fallback when that joint is not a bone.
func heaviestJoint(d *scenemodel.Drawable, s *scenemodel.PartSkin, corners [3]int, index map[*scene3d.Node]int, fallback int) int {
	weight := map[uint16]float64{}
	for _, v := range corners {
		w := s.Weights[v]
		for k, ws := range [4]float32{w.X, w.Y, w.Z, w.W} {
			if ws > 0 {
				weight[s.Joints[v][k]] += float64(ws)
			}
		}
	}
	best, bw := -1, 0.0
	for j, w := range weight {
		if w > bw || w == bw && int(j) < best {
			best, bw = int(j), w
		}
	}
	if best < 0 || best >= len(d.Skin.Joints) {
		return fallback
	}
	if bi, ok := index[d.Skin.Joints[best]]; ok {
		return bi
	}
	return fallback
}

// sampleClips poses b at every key of every clip its models carry and records the bones' world placement.
func sampleClips(b *scenemodel.Built, m *bedrock.Model, nodes []*scene3d.Node) error {
	rest := make([]math3d.Vec3, len(nodes))
	for i, n := range nodes {
		rest[i] = n.Local.Scale
	}
	for _, name := range sceneclothproxy.ClipNames(b) {
		poser, err := sceneclothproxy.NewClipPoser(b, name)
		if err != nil {
			return err
		}
		if poser == nil {
			continue
		}
		times := poser.KeyTimes()
		if len(times) == 0 || times[0] > 0 {
			times = append([]float64{0}, times...)
		}
		if last := times[len(times)-1]; last < poser.Duration {
			times = append(times, poser.Duration)
		}
		clip := bedrock.Clip{Name: name, Times: times}
		for _, t := range times {
			poser.Pose(t)
			pose := make([]bedrock.Pose, len(nodes))
			for i, n := range nodes {
				wt := n.WorldTransform()
				s := n.Local.Scale
				pose[i] = bedrock.Pose{Origin: vec(wt.Pos), Rot: quat(wt.Rot), Scale: bedrock.Vec3{ratio(s.X, rest[i].X), ratio(s.Y, rest[i].Y), ratio(s.Z, rest[i].Z)}}
			}
			clip.Poses = append(clip.Poses, pose)
		}
		poser.Restore()
		m.Clips = append(m.Clips, clip)
	}
	return nil
}

func ratio(s, rest float32) float64 {
	if rest == 0 {
		return 1
	}
	return float64(s / rest)
}

// Pack lays sprites out on one atlas with Kiln's sprite atlas packer, untrimmed and without gutters since every UV addresses whole texels, sharing identical sprites.
func Pack(sprites []*image.NRGBA) (*image.NRGBA, []image.Point, error) {
	in := make([]mediasprite.SpriteAtlasInput, len(sprites))
	for i, s := range sprites {
		in[i] = mediasprite.SpriteAtlasInput{Name: fmt.Sprintf("%08d", i), Image: s}
	}
	res, err := mediasprite.PackSpriteAtlas(in, mediasprite.SpriteAtlasOptions{MaxSize: mediasprite.MaxSpriteAtlasMaxSize, Pow2: true, Alias: true})
	if err != nil {
		return nil, nil, err
	}
	at := map[string]image.Point{}
	for _, e := range res.Entries {
		at[e.Name] = image.Point{X: e.Frame.X, Y: e.Frame.Y}
	}
	pos := make([]image.Point, len(sprites))
	for i := range sprites {
		p, ok := at[in[i].Name]
		if !ok {
			return nil, nil, fmt.Errorf("sprite %d was not packed", i)
		}
		pos[i] = p
	}
	return res.Image, pos, nil
}

func vec(v math3d.Vec3) bedrock.Vec3 { return bedrock.Vec3{float64(v.X), float64(v.Y), float64(v.Z)} }

func quat(q math3d.Quat) bedrock.Quat {
	return bedrock.Quat{float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)}
}

func sub(a, b bedrock.Vec3) bedrock.Vec3 { return bedrock.Vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func qconj(q bedrock.Quat) bedrock.Quat { return bedrock.Quat{-q[0], -q[1], -q[2], q[3]} }

func qrot(q bedrock.Quat, v bedrock.Vec3) bedrock.Vec3 {
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if n == 0 {
		return v
	}
	x, y, z, w := q[0]/n, q[1]/n, q[2]/n, q[3]/n
	tx, ty, tz := 2*(y*v[2]-z*v[1]), 2*(z*v[0]-x*v[2]), 2*(x*v[1]-y*v[0])
	return bedrock.Vec3{v[0] + w*tx + y*tz - z*ty, v[1] + w*ty + z*tx - x*tz, v[2] + w*tz + x*ty - y*tx}
}
