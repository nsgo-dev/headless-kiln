package assetgraph

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/draw"
	"net/url"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/nsgo-game/pkg/tooling/refs"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// imageExts are the image files Build decodes to compare by pixels.
var imageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true}

// TextureGroup is one image stored more than once: files and embedded glTF images with the same encoding, size and pixels.
type TextureGroup struct {
	// Hash is the SHA-256 of the encoding, size and pixels.
	Hash   string `json:"hash"`
	Format string `json:"format"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// RedundantBytes are the encoded bytes of every copy but the first.
	RedundantBytes int64         `json:"redundantBytes"`
	Items          []TextureItem `json:"items"`
}

// TextureItem is one copy of an image: a file, or image Image of a .glb.
type TextureItem struct {
	File  string `json:"file"`
	Image *int   `json:"image,omitempty"`
	Name  string `json:"name,omitempty"`
	Bytes int64  `json:"bytes"`
}

// MaterialGroup is one set of material parameters written more than once: glTF materials, compared as kiln mataudit does with their textures compared by pixels, or NSGo Game material files.
type MaterialGroup struct {
	// Hash is the SHA-256 of the parameters' canonical JSON.
	Hash  string         `json:"hash"`
	Items []MaterialItem `json:"items"`
}

// MaterialItem is one copy of a material: a material file, or material Material of a .glb or .gltf.
type MaterialItem struct {
	File     string `json:"file"`
	Material *int   `json:"material,omitempty"`
	Name     string `json:"name,omitempty"`
}

// pixelHash is the hash a TextureGroup compares images by.
func pixelHash(format string, img image.Image) string {
	b := img.Bounds()
	nrgba, ok := img.(*image.NRGBA)
	if !ok || nrgba.Rect.Min != (image.Point{}) || nrgba.Stride != 4*b.Dx() {
		nrgba = image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(nrgba, nrgba.Rect, img, b.Min, draw.Src)
	}
	h := sha256.New()
	h.Write([]byte(format))
	var size [8]byte
	binary.LittleEndian.PutUint32(size[:4], uint32(b.Dx()))
	binary.LittleEndian.PutUint32(size[4:], uint32(b.Dy()))
	h.Write(size[:])
	h.Write(nrgba.Pix)
	return hex.EncodeToString(h.Sum(nil))
}

type textureCopy struct {
	hash, format  string
	width, height int
	item          TextureItem
}

// duplicates finds the textures and materials stored more than once.
func (g *graph) duplicates() ([]TextureGroup, []MaterialGroup) {
	var copies []textureCopy
	fileHash := map[string]string{}
	for _, p := range g.paths {
		if _, pointer := g.pointers[p]; pointer || !imageExts[strings.ToLower(path.Ext(p))] {
			continue
		}
		data, err := os.ReadFile(g.osPath(p))
		if err != nil {
			g.warn(p, diag.CodeParse, err.Error())
			continue
		}
		img, format, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			g.warn(p, diag.CodeParse, p+": "+err.Error())
			continue
		}
		h := pixelHash(format, img)
		fileHash[p] = h
		copies = append(copies, textureCopy{h, format, img.Bounds().Dx(), img.Bounds().Dy(), TextureItem{File: p, Bytes: int64(len(data))}})
	}
	var mats []materialCopy
	for _, p := range sortedKeys(g.glbs) {
		doc := g.glbs[p]
		embedded := map[int]string{}
		for _, i := range sortedKeys(doc.embedded) {
			im := doc.embedded[i]
			h := pixelHash(im.Format, im.Image)
			embedded[i] = h
			idx := i
			copies = append(copies, textureCopy{h, im.Format, im.Image.Bounds().Dx(), im.Image.Bounds().Dy(), TextureItem{File: p, Image: &idx, Name: im.Name, Bytes: im.Bytes}})
		}
		mats = append(mats, g.gltfMaterials(p, doc, embedded, fileHash)...)
	}
	mats = append(mats, g.materialFiles(fileHash)...)

	byHash := map[string][]textureCopy{}
	for _, c := range copies {
		byHash[c.hash] = append(byHash[c.hash], c)
	}
	textures := []TextureGroup{}
	for _, h := range sortedKeys(byHash) {
		cs := byHash[h]
		if len(cs) < 2 {
			continue
		}
		slices.SortFunc(cs, func(a, b textureCopy) int {
			return cmp.Or(cmp.Compare(a.item.File, b.item.File), cmp.Compare(imageIndex(a.item.Image), imageIndex(b.item.Image)))
		})
		grp := TextureGroup{Hash: h, Format: cs[0].format, Width: cs[0].width, Height: cs[0].height}
		for i, c := range cs {
			grp.Items = append(grp.Items, c.item)
			if i > 0 {
				grp.RedundantBytes += c.item.Bytes
			}
		}
		textures = append(textures, grp)
	}

	matsByHash := map[string][]MaterialItem{}
	for _, m := range mats {
		matsByHash[m.hash] = append(matsByHash[m.hash], m.item)
	}
	materials := []MaterialGroup{}
	for _, h := range sortedKeys(matsByHash) {
		if items := matsByHash[h]; len(items) > 1 {
			materials = append(materials, MaterialGroup{Hash: h, Items: items})
		}
	}
	return textures, materials
}

// imageIndex orders a file before the images a .glb embeds.
func imageIndex(i *int) int {
	if i == nil {
		return -1
	}
	return *i
}

type materialCopy struct {
	hash string
	item MaterialItem
}

// gltfMaterials hashes the materials of the glTF file p, with each texture reference replaced by what its image holds, so materials of different files compare.
func (g *graph) gltfMaterials(p string, doc *gltfDoc, embedded map[int]string, fileHash map[string]string) []materialCopy {
	imageKey := func(i int) string {
		if h, ok := embedded[i]; ok {
			return "pixels:" + h
		}
		if i >= 0 && i < len(doc.Images) && doc.Images[i].URI != "" && !isURI(doc.Images[i].URI) {
			v := doc.Images[i].URI
			if u, err := url.PathUnescape(v); err == nil {
				v = u
			}
			if t := fromFile(p, v); t != "" {
				if h, ok := fileHash[t]; ok {
					return "pixels:" + h
				}
				return "file:" + t
			}
		}
		return "image:" + p + "#" + strconv.Itoa(i)
	}
	textureKey := func(t int) string {
		if t < 0 || t >= len(doc.Textures) {
			return "texture:" + p + "#" + strconv.Itoa(t)
		}
		tex := doc.Textures[t]
		if tex.Source != nil {
			return imageKey(*tex.Source)
		}
		for _, name := range sortedKeys(tex.Extensions) {
			var ext struct {
				Source *int `json:"source"`
			}
			if json.Unmarshal(tex.Extensions[name], &ext) == nil && ext.Source != nil {
				return imageKey(*ext.Source)
			}
		}
		return "texture:" + p + "#" + strconv.Itoa(t)
	}
	var out []materialCopy
	for i, m := range doc.Materials {
		rewritten := make(map[string]json.RawMessage, len(m))
		for k, raw := range m {
			var v any
			if json.Unmarshal(raw, &v) != nil {
				rewritten[k] = raw
				continue
			}
			v = replaceTextureIndices(k, v, textureKey)
			b, err := json.Marshal(v)
			if err != nil {
				continue
			}
			rewritten[k] = b
		}
		var name string
		_ = json.Unmarshal(m["name"], &name)
		idx := i
		sum := sha256.Sum256([]byte("gltf:" + authorbuild.MaterialSignature(rewritten)))
		out = append(out, materialCopy{hex.EncodeToString(sum[:]), MaterialItem{File: p, Material: &idx, Name: name}})
	}
	return out
}

// replaceTextureIndices replaces the index of every texture info (an object under a key ending in Texture) in v, the value of key, with what textureKey says the texture holds.
func replaceTextureIndices(key string, v any, textureKey func(int) string) any {
	switch x := v.(type) {
	case map[string]any:
		if strings.HasSuffix(key, "Texture") {
			if f, ok := x["index"].(float64); ok {
				x["index"] = textureKey(int(f))
			}
		}
		for k, c := range x {
			x[k] = replaceTextureIndices(k, c, textureKey)
		}
	case []any:
		for i, c := range x {
			x[i] = replaceTextureIndices(key, c, textureKey)
		}
	}
	return v
}

// materialFiles hashes the NSGo Game material files without their name and uid, with each file they name replaced by its pixels when it is an image and its path otherwise.
func (g *graph) materialFiles(fileHash map[string]string) []materialCopy {
	targets := map[string]map[string]string{}
	for _, r := range g.proj.Refs {
		if g.read[r.File] != refs.KindResource {
			continue
		}
		t := r.Target
		if !r.FromFile {
			t = g.resolveUp(r.File, r.Value)
		}
		if targets[r.File] == nil {
			targets[r.File] = map[string]string{}
		}
		if h, ok := fileHash[t]; ok {
			targets[r.File][r.Value] = "pixels:" + h
		} else {
			targets[r.File][r.Value] = "file:" + t
		}
	}
	var out []materialCopy
	for _, p := range g.paths {
		if g.read[p] != refs.KindResource {
			continue
		}
		data, err := os.ReadFile(g.osPath(p))
		if err != nil {
			continue
		}
		var doc map[string]any
		if yaml.Unmarshal(data, &doc) != nil || doc["type"] != "material" {
			continue
		}
		name, _ := doc["name"].(string)
		delete(doc, "name")
		delete(doc, "uid")
		b, err := json.Marshal(replacePaths(doc, targets[p]))
		if err != nil {
			continue
		}
		sum := sha256.Sum256(append([]byte("material:"), b...))
		out = append(out, materialCopy{hex.EncodeToString(sum[:]), MaterialItem{File: p, Name: name}})
	}
	return out
}

// replacePaths replaces every string of v that names a file, a key of keys, with its value.
func replacePaths(v any, keys map[string]string) any {
	switch x := v.(type) {
	case string:
		if k, ok := keys[x]; ok {
			return k
		}
	case map[string]any:
		for k, c := range x {
			x[k] = replacePaths(c, keys)
		}
	case []any:
		for i, c := range x {
			x[i] = replacePaths(c, keys)
		}
	}
	return v
}

func sortedKeys[K cmp.Ordered, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
