package rig2d

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// SpineVersion is the Spine editor version the skeleton JSON declares; Spine 4.x runtimes read it.
const SpineVersion = "4.2.0"

// atlasPadding is the gap in pixels between parts on the atlas page.
const atlasPadding = 2

// Page is the atlas page every part's texture is packed onto, and where each mesh's texture sits on it.
type Page struct {
	Image   *image.NRGBA
	Regions [][4]int
}

// Pack packs the meshes' textures onto one page in shelves, tallest first, each region its texture's size with a gap around it.
func (r *Rig) Pack() Page {
	order := make([]int, len(r.Meshes))
	area, widest := 0, 0
	for i, m := range r.Meshes {
		order[i] = i
		area += (m.Rect[2] + atlasPadding) * (m.Rect[3] + atlasPadding)
		widest = max(widest, m.Rect[2]+2*atlasPadding)
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(r.Meshes[b].Rect[3], r.Meshes[a].Rect[3]) })
	limit := max(widest, int(math.Ceil(math.Sqrt(float64(area))*1.25)))
	regions := make([][4]int, len(r.Meshes))
	x, y, shelf, w, h := atlasPadding, atlasPadding, 0, 0, 0
	for _, i := range order {
		mw, mh := r.Meshes[i].Rect[2], r.Meshes[i].Rect[3]
		if x+mw+atlasPadding > limit && x > atlasPadding {
			x, y, shelf = atlasPadding, y+shelf+atlasPadding, 0
		}
		regions[i] = [4]int{x, y, mw, mh}
		x += mw + atlasPadding
		shelf = max(shelf, mh)
		w, h = max(w, x), max(h, y+mh+atlasPadding)
	}
	page := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i, m := range r.Meshes {
		g := regions[i]
		draw.Draw(page, image.Rect(g[0], g[1], g[0]+g[2], g[1]+g[3]), m.Image, image.Point{}, draw.Src)
	}
	return Page{Image: page, Regions: regions}
}

// SpineAtlas returns the libGDX text atlas Spine 4 runtimes read, naming each part's region on the page image.
func (r *Rig) SpineAtlas(p Page, image string) []byte {
	pg := mediasprite.LibGDXAtlasPage{Image: image, Width: p.Image.Bounds().Dx(), Height: p.Image.Bounds().Dy()}
	for i, m := range r.Meshes {
		pg.Regions = append(pg.Regions, mediasprite.LibGDXAtlasRegion{Name: m.Name, Bounds: p.Regions[i]})
	}
	return mediasprite.EncodeLibGDXAtlas([]mediasprite.LibGDXAtlasPage{pg})
}

func round4(v float64) float64 {
	v = math.Round(v*1e4) / 1e4
	if v == 0 {
		return 0 // no negative zero
	}
	return v
}

// frame2D is a bone's setup pose in an engine's axes: world position and angle, and position and angle in its parent's space. Angles are radians.
type frame2D struct{ wx, wy, wa, lx, ly, la float64 }

// frames poses the bones with the root's head at the origin; flip turns y up (Spine) and makes angles counter-clockwise.
func (r *Rig) frames(flip bool) []frame2D { return boneFrames(r.Bones, flip) }

// boneFrames poses bones, parents first, with the root's head at the origin; flip turns y up and makes angles counter-clockwise.
func boneFrames(bones []Bone, flip bool) []frame2D {
	o := bones[0].Head
	out := make([]frame2D, len(bones))
	for i, b := range bones {
		f := frame2D{wx: b.Head[0] - o[0], wy: b.Head[1] - o[1], wa: b.Angle()}
		if flip {
			f.wy, f.wa = -f.wy, -f.wa
		}
		f.lx, f.ly, f.la = f.wx, f.wy, f.wa
		if b.Parent >= 0 {
			p := out[b.Parent]
			f.lx, f.ly = rotate(f.wx-p.wx, f.wy-p.wy, -p.wa)
			f.la = wrapRad(f.wa - p.wa)
		}
		out[i] = f
	}
	return out
}

func rotate(x, y, a float64) (float64, float64) {
	s, c := math.Sincos(a)
	return x*c - y*s, x*s + y*c
}

// wrapRad wraps a into (-pi, pi].
func wrapRad(a float64) float64 {
	a = math.Mod(a, 2*math.Pi)
	switch {
	case a > math.Pi:
		a -= 2 * math.Pi
	case a <= -math.Pi:
		a += 2 * math.Pi
	}
	return a
}

func deg(rad float64) float64 { return round4(rad * 180 / math.Pi) }

// SpineJSON returns the Spine 4 skeleton as Esoteric's JSON format describes it: the bones in setup pose, y up with the root's head at the origin, one slot per part back to front, each part as a weighted mesh attachment whose vertices list, per vertex, its bone count and each bone's index, the vertex's position in that bone's space and its weight, and the rig's Animations with a key per frame on every channel that moves.
//
// A Spine mesh has one hull, its first vertices, and a slot shows one attachment at a time, so a part's second and later regions each get a slot of their own right after the part's (RegionSlots names them) on the same bone, their attachment textured from the part's atlas region through its path.
func (r *Rig) SpineJSON() ([]byte, error) {
	type bone struct {
		Name     string  `json:"name"`
		Parent   string  `json:"parent,omitempty"`
		Length   float64 `json:"length,omitempty"`
		Rotation float64 `json:"rotation,omitempty"`
		X        float64 `json:"x,omitempty"`
		Y        float64 `json:"y,omitempty"`
	}
	type slot struct {
		Name       string `json:"name"`
		Bone       string `json:"bone"`
		Attachment string `json:"attachment"`
	}
	type mesh struct {
		Type      string    `json:"type"`
		Path      string    `json:"path,omitempty"`
		UVs       []float64 `json:"uvs"`
		Triangles []int     `json:"triangles"`
		Vertices  []float64 `json:"vertices"`
		Hull      int       `json:"hull"`
		Width     int       `json:"width"`
		Height    int       `json:"height"`
	}
	type skin struct {
		Name        string                     `json:"name"`
		Attachments map[string]map[string]mesh `json:"attachments"`
	}
	type skeleton struct {
		Hash   string  `json:"hash"`
		Spine  string  `json:"spine"`
		X      float64 `json:"x"`
		Y      float64 `json:"y"`
		Width  float64 `json:"width"`
		Height float64 `json:"height"`
		Images string  `json:"images"`
	}
	type doc struct {
		Skeleton   skeleton                  `json:"skeleton"`
		Bones      []bone                    `json:"bones"`
		Slots      []slot                    `json:"slots"`
		Skins      []skin                    `json:"skins"`
		Events     map[string]struct{}       `json:"events,omitempty"`
		Animations map[string]spineAnimation `json:"animations,omitempty"`
	}
	fr := r.frames(true)
	o := r.Origin()
	d := doc{Skeleton: skeleton{Spine: SpineVersion, Images: "./"}, Skins: []skin{{Name: "default", Attachments: map[string]map[string]mesh{}}}}
	d.Animations, d.Events = r.spineAnimations()
	for i, b := range r.Bones {
		d.Bones = append(d.Bones, bone{Name: b.Name, Parent: b.ParentName, Length: round4(b.Length()), Rotation: deg(fr[i].la), X: round4(fr[i].lx), Y: round4(fr[i].ly)})
	}
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	slotNames := r.RegionSlots()
	for mi, m := range r.Meshes {
		for ri, rg := range m.Regions {
			name := slotNames[mi][ri]
			d.Slots = append(d.Slots, slot{Name: name, Bone: r.Bones[m.Bone].Name, Attachment: name})
			at := mesh{Type: "mesh", Hull: rg.Hull, Width: m.Rect[2], Height: m.Rect[3]}
			if name != m.Name {
				at.Path = m.Name
			}
			for vi := rg.First; vi < rg.End; vi++ {
				v := m.Vertices[vi]
				at.UVs = append(at.UVs, round4((v[0]-float64(m.Rect[0]))/float64(m.Rect[2])), round4((v[1]-float64(m.Rect[1]))/float64(m.Rect[3])))
				sx, sy := v[0]-o[0], o[1]-v[1]
				x0, y0, x1, y1 = min(x0, sx), min(y0, sy), max(x1, sx), max(y1, sy)
				at.Vertices = append(at.Vertices, float64(len(m.Weights[vi])))
				for _, w := range m.Weights[vi] {
					f := fr[w.Bone]
					bx, by := rotate(sx-f.wx, sy-f.wy, -f.wa)
					at.Vertices = append(at.Vertices, float64(w.Bone), round4(bx), round4(by), w.Weight)
				}
			}
			for _, t := range m.Triangles[rg.TriFirst:rg.TriEnd] {
				at.Triangles = append(at.Triangles, t[0]-rg.First, t[1]-rg.First, t[2]-rg.First)
			}
			d.Skins[0].Attachments[name] = map[string]mesh{name: at}
		}
	}
	d.Skeleton.X, d.Skeleton.Y, d.Skeleton.Width, d.Skeleton.Height = round4(x0), round4(y0), round4(x1-x0), round4(y1-y0)
	body, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	// The hash identifies the skeleton's content, as the Spine editor's does.
	d.Skeleton.Hash = fmt.Sprintf("%016x", fnv64(body))
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// RegionSlots names the Spine slot of each mesh's regions: the part's own name for its first region and <part>-<n> for the n-th after it, suffixed further while another part or slot has the name.
func (r *Rig) RegionSlots() [][]string {
	taken := map[string]bool{}
	for _, m := range r.Meshes {
		taken[m.Name] = true
	}
	out := make([][]string, len(r.Meshes))
	for mi, m := range r.Meshes {
		out[mi] = []string{m.Name}
		for ri := 2; ri <= len(m.Regions); ri++ {
			name := fmt.Sprintf("%s-%d", m.Name, ri)
			for taken[name] {
				name += "-" + strconv.Itoa(ri)
			}
			taken[name] = true
			out[mi] = append(out[mi], name)
		}
	}
	return out
}

func fnv64(b []byte) uint64 {
	h := uint64(14695981039346656037)
	for _, c := range b {
		h ^= uint64(c)
		h *= 1099511628211
	}
	return h
}

func fmtFloat(v float64) string { return strconv.FormatFloat(round4(v), 'f', -1, 64) }

// godotName makes a name a Godot node name, which may not hold . : @ / " or %.
func godotName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`.:@/"%`, r) || r < ' ' {
			return '_'
		}
		return r
	}, s)
	if s == "" {
		return "part"
	}
	return s
}

// GodotScene returns a Godot 4 scene: a Node2D named root holding a Skeleton2D of Bone2D nodes in setup pose, their rests set to it, and one Polygon2D per part back to front, textured from the page image (its path relative to the scene), with its triangles, the first region's outline first and every other vertex counted as internal, and each bone's weights. Positions are pixels from the root bone's head, y down.
//
// One Polygon2D holds every region: when polygons is set Godot draws each of its entries and skins them from bones, and the outline before the internal vertices only shapes the editor's outline and click selection (scene/2d/polygon_2d.cpp), which can hold one loop.
func (r *Rig) GodotScene(p Page, root, pageImage string) []byte {
	fr := r.frames(false)
	o := r.Origin()
	var b strings.Builder
	b.WriteString("[gd_scene load_steps=2 format=3]\n\n")
	fmt.Fprintf(&b, "[ext_resource type=\"Texture2D\" path=%q id=\"1_page\"]\n\n", pageImage)
	fmt.Fprintf(&b, "[node name=%q type=\"Node2D\"]\n\n", godotName(root))
	b.WriteString("[node name=\"Skeleton2D\" type=\"Skeleton2D\" parent=\".\"]\n")
	paths := make([]string, len(r.Bones))
	for i, bn := range r.Bones {
		name := godotName(bn.Name)
		parent := "Skeleton2D"
		paths[i] = name
		if bn.Parent >= 0 {
			parent += "/" + paths[bn.Parent]
			paths[i] = paths[bn.Parent] + "/" + name
		}
		f := fr[i]
		s, c := math.Sincos(f.la)
		fmt.Fprintf(&b, "\n[node name=%q type=\"Bone2D\" parent=%q]\n", name, parent)
		fmt.Fprintf(&b, "position = Vector2(%s, %s)\n", fmtFloat(f.lx), fmtFloat(f.ly))
		if f.la != 0 {
			fmt.Fprintf(&b, "rotation = %s\n", strconv.FormatFloat(math.Round(f.la*1e6)/1e6, 'f', -1, 64))
		}
		fmt.Fprintf(&b, "rest = Transform2D(%s, %s, %s, %s, %s, %s)\n", fmtFloat(c), fmtFloat(s), fmtFloat(-s), fmtFloat(c), fmtFloat(f.lx), fmtFloat(f.ly))
		b.WriteString("auto_calculate_length_and_angle = false\n")
		fmt.Fprintf(&b, "length = %s\n", fmtFloat(bn.Length()))
		b.WriteString("bone_angle = 0.0\n")
	}
	used := map[string]int{"Skeleton2D": 1}
	for mi, m := range r.Meshes {
		name := godotName(m.Name)
		if n := used[name]; n > 0 {
			name = fmt.Sprintf("%s_%d", name, n+1)
		}
		used[name]++
		reg := p.Regions[mi]
		var poly, uv []string
		for _, v := range m.Vertices {
			poly = append(poly, fmt.Sprintf("%s, %s", fmtFloat(v[0]-o[0]), fmtFloat(v[1]-o[1])))
			uv = append(uv, fmt.Sprintf("%s, %s", fmtFloat(v[0]-float64(m.Rect[0])+float64(reg[0])), fmtFloat(v[1]-float64(m.Rect[1])+float64(reg[1]))))
		}
		var tris []string
		for _, t := range m.Triangles {
			tris = append(tris, fmt.Sprintf("PackedInt32Array(%d, %d, %d)", t[0], t[1], t[2]))
		}
		var bones []string
		for bi := range r.Bones {
			ws := make([]string, len(m.Vertices))
			for vi, inf := range m.Weights {
				w := 0.0
				for _, x := range inf {
					if x.Bone == bi {
						w = x.Weight
					}
				}
				ws[vi] = fmtFloat(w)
			}
			bones = append(bones, fmt.Sprintf("NodePath(%q), PackedFloat32Array(%s)", paths[bi], strings.Join(ws, ", ")))
		}
		fmt.Fprintf(&b, "\n[node name=%q type=\"Polygon2D\" parent=\".\"]\n", name)
		b.WriteString("texture = ExtResource(\"1_page\")\n")
		b.WriteString("skeleton = NodePath(\"../Skeleton2D\")\n")
		fmt.Fprintf(&b, "polygon = PackedVector2Array(%s)\n", strings.Join(poly, ", "))
		fmt.Fprintf(&b, "uv = PackedVector2Array(%s)\n", strings.Join(uv, ", "))
		fmt.Fprintf(&b, "polygons = [%s]\n", strings.Join(tris, ", "))
		fmt.Fprintf(&b, "bones = [%s]\n", strings.Join(bones, ", "))
		fmt.Fprintf(&b, "internal_vertex_count = %d\n", len(m.Vertices)-m.Hull)
	}
	return []byte(b.String())
}
