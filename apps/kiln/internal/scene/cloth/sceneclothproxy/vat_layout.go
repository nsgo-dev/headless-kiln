package sceneclothproxy

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
)

// vatGrid holds raw RGBA texel values, row-major and top-down, before they are encoded as PNG or EXR.
type vatGrid struct {
	w, h int
	pix  [][4]float64
}

func newVATGrid(w, h int, fill [4]float64) *vatGrid {
	g := &vatGrid{w: w, h: h, pix: make([][4]float64, w*h)}
	for i := range g.pix {
		g.pix[i] = fill
	}
	return g
}

func (g *vatGrid) Set(x, y int, v [4]float64) { g.pix[y*g.w+x] = v }

func (g *vatGrid) Linear() *mediaexr.LinearImage {
	img := mediaexr.NewLinearImage(g.w, g.h)
	for i, v := range g.pix {
		img.Pix[4*i], img.Pix[4*i+1], img.Pix[4*i+2], img.Pix[4*i+3] = float32(v[0]), float32(v[1]), float32(v[2]), float32(v[3])
	}
	return img
}

// png encodes the grid at bitDepth after enc maps each texel into 0..1 per channel.
func (g *vatGrid) png(bitDepth int, enc func([4]float64) [4]float64) image.Image {
	rect := image.Rect(0, 0, g.w, g.h)
	if bitDepth == 8 {
		img := image.NewNRGBA(rect)
		for i, v := range g.pix {
			e := enc(v)
			img.SetNRGBA(i%g.w, i/g.w, color.NRGBA{
				R: uint8(math.Round(e[0] * 255)), G: uint8(math.Round(e[1] * 255)),
				B: uint8(math.Round(e[2] * 255)), A: uint8(math.Round(e[3] * 255)),
			})
		}
		return img
	}
	img := image.NewNRGBA64(rect)
	for i, v := range g.pix {
		e := enc(v)
		img.SetNRGBA64(i%g.w, i/g.w, color.NRGBA64{
			R: uint16(math.Round(e[0] * 65535)), G: uint16(math.Round(e[1] * 65535)),
			B: uint16(math.Round(e[2] * 65535)), A: uint16(math.Round(e[3] * 65535)),
		})
	}
	return img
}

// vatDecodeDoc writes the decoding contract of a bundle baked in mode and format into vat.json, so a shader author needs nothing else.
func vatDecodeDoc(mode, format string, delta bool) VATDecode {
	png := strings.HasPrefix(format, "png")
	d := VATDecode{
		Frame: "clip = clips[i]; frame = floor(time * clip.fps), wrapped modulo clip.frameCount when clip.loop and clamped to clip.frameCount - 1 otherwise; frameRow = clip.startRow + frame * rowsPerFrame",
		Texel: "sample with point filtering and no sRGB decoding: u = (column + 0.5) / texWidth, v = (frameRow + row + 0.5) / texHeight, with v = 0 at the top row of the image",
	}
	if mode == VATModeBones {
		d.Mesh = "POSITION and NORMAL are in bind space; JOINTS_0 holds up to four indices into bones (the texture's bone order) and WEIGHTS_0 their weights, summing to 1; mesh.glb binds them to a skin of identity joints so importers keep both attributes; no lookup UVs"
		d.Bone = "bonesPerRow = texWidth / 3; bone b's matrix rows r = 0, 1, 2 sit at column = 3 * (b % bonesPerRow) + r and row = floor(b / bonesPerRow); each texel's rgba is one row of the bone's 3x4 world-space skinning matrix (joint world matrix times inverse bind matrix), its alpha the translation"
		d.Position = "p = (POSITION, 1); position = sum over k of WEIGHTS_0[k] * (dot(r0, p), dot(r1, p), dot(r2, p)), with r0, r1, r2 the rows of bone JOINTS_0[k]; the result is in world space"
		d.Normal = "normal = normalize(sum over k of WEIGHTS_0[k] * (dot(r0.xyz, NORMAL), dot(r1.xyz, NORMAL), dot(r2.xyz, NORMAL))), the linear blend skinning NSGo Game draws with"
		return d
	}
	if mode == VATModeRigid {
		d.Mesh = "TEXCOORD_1 (UV2) = (pieceIndex, pivot.x) and TEXCOORD_2 (UV3) = (pivot.y, pivot.z); pivot is the piece's rest-pose pivot in the same space as POSITION; column = pieceIndex % texWidth, row = floor(pieceIndex / texWidth)"
		if png {
			d.Position = "pivotPos = boundsMin + rgb * (boundsMax - boundsMin): where the piece's pivot is in this frame"
			d.Rotation = "q = normalize(rgba * 2 - 1), a unit quaternion (x, y, z, w) rotating the piece from its rest pose; neighbouring frames share a hemisphere, so nlerp between them is safe"
		} else {
			d.Position = "pivotPos = rgb: where the piece's pivot is in this frame"
			d.Rotation = "q = normalize(rgba), a unit quaternion (x, y, z, w) rotating the piece from its rest pose; neighbouring frames share a hemisphere, so nlerp between them is safe"
		}
		d.Vertex = "rotate(q, v) = v + 2 * cross(q.xyz, cross(q.xyz, v) + q.w * v); position = pivotPos + rotate(q, POSITION - pivot)"
		d.Normal = "normal = rotate(q, NORMAL)"
		return d
	}
	d.Mesh = "TEXCOORD_1 (UV2) = ((column + 0.5) / texWidth, (row + 0.5) / texHeight) of the vertex, with column = vertexIndex % texWidth and row = floor(vertexIndex / texWidth); add frameRow / texHeight to its v"
	value := "rgb"
	if png {
		value = "boundsMin + rgb * (boundsMax - boundsMin)"
	}
	if delta {
		d.Position = "position = POSITION + " + value
	} else {
		d.Position = "position = " + value
	}
	if png {
		d.Normal = "normal = normalize(rgb * 2 - 1)"
	} else {
		d.Normal = "normal = normalize(rgb)"
	}
	return d
}

// addVATPivotUV3 writes TEXCOORD_2 = (pivot.y, pivot.z) into every primitive of a rigid VAT mesh, looking each vertex's piece up from TEXCOORD_1.x. NSGo Game's scenemodel export writes only TEXCOORD_0 and TEXCOORD_1, so the third set is added to the exported file (https://github.com/nsgo-dev/nsgo-game/issues/4075).
func addVATPivotUV3(glb []byte, pivots [][3]float64) ([]byte, error) {
	ed, err := scenecore8.NewGLBEditor(glb)
	if err != nil {
		return nil, err
	}
	for mi, mesh := range ed.Meshes {
		var prims []map[string]json.RawMessage
		if err := json.Unmarshal(mesh["primitives"], &prims); err != nil {
			return nil, fmt.Errorf("mesh %d: primitives: %w", mi, err)
		}
		for pi, prim := range prims {
			var attrs map[string]int
			if err := json.Unmarshal(prim["attributes"], &attrs); err != nil {
				return nil, fmt.Errorf("mesh %d primitive %d: attributes: %w", mi, pi, err)
			}
			acc, ok := attrs["TEXCOORD_1"]
			if !ok {
				return nil, fmt.Errorf("mesh %d primitive %d: no TEXCOORD_1", mi, pi)
			}
			uv2, err := ed.ReadVec2FloatAccessor(acc)
			if err != nil {
				return nil, fmt.Errorf("mesh %d primitive %d: TEXCOORD_1: %w", mi, pi, err)
			}
			buf := make([]byte, 0, 8*len(uv2))
			for _, uv := range uv2 {
				idx := int(math.Round(float64(uv[0])))
				if idx < 0 || idx >= len(pivots) {
					return nil, fmt.Errorf("mesh %d primitive %d: piece index %d out of range", mi, pi, idx)
				}
				buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(float32(pivots[idx][1])))
				buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(float32(pivots[idx][2])))
			}
			attrs["TEXCOORD_2"] = ed.InternalAppendAccessorBytes(buf, 5126, "VEC2", len(uv2))
			prim["attributes"], _ = json.Marshal(attrs)
		}
		mesh["primitives"], _ = json.Marshal(prims)
	}
	return ed.Pack()
}
