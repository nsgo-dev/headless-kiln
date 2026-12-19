package gltfvalidate

import (
	"fmt"
	"io"
	"strings"
)

// Info summarizes the asset, as the Khronos validator's report does.
type Info struct {
	Version            string     `json:"version,omitempty"`
	MinVersion         string     `json:"minVersion,omitempty"`
	Generator          string     `json:"generator,omitempty"`
	ExtensionsUsed     []string   `json:"extensionsUsed,omitempty"`
	ExtensionsRequired []string   `json:"extensionsRequired,omitempty"`
	Resources          []Resource `json:"resources,omitempty"`
	AnimationCount     int        `json:"animationCount"`
	MaterialCount      int        `json:"materialCount"`
	HasMorphTargets    bool       `json:"hasMorphTargets"`
	HasSkins           bool       `json:"hasSkins"`
	HasTextures        bool       `json:"hasTextures"`
	HasDefaultScene    bool       `json:"hasDefaultScene"`
	DrawCallCount      int        `json:"drawCallCount"`
	TotalVertexCount   int64      `json:"totalVertexCount"`
	TotalTriangleCount int64      `json:"totalTriangleCount"`
	MaxUVs             int        `json:"maxUVs"`
	MaxInfluences      int        `json:"maxInfluences"`
	MaxAttributes      int        `json:"maxAttributes"`
}

// Resource is one buffer or image and where its bytes are stored: glb, data-uri, external or buffer-view.
type Resource struct {
	Pointer    string     `json:"pointer"`
	MimeType   string     `json:"mimeType,omitempty"`
	Storage    string     `json:"storage,omitempty"`
	URI        string     `json:"uri,omitempty"`
	ByteLength int64      `json:"byteLength,omitempty"`
	Image      *ImageInfo `json:"image,omitempty"`
}

// ImageInfo is an image's size as its header gives it.
type ImageInfo struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

func (c *checker) info() *Info {
	d := c.doc
	in := &Info{
		Version:            d.version,
		MinVersion:         d.minVersion,
		Generator:          d.generator,
		ExtensionsUsed:     d.extUsed,
		ExtensionsRequired: d.extRequired,
		AnimationCount:     len(d.animations),
		MaterialCount:      len(d.materials),
		HasTextures:        len(d.textures) > 0,
		HasDefaultScene:    d.scene >= 0,
	}
	for i, b := range d.buffers {
		if b == nil {
			continue
		}
		r := Resource{Pointer: b.ptr, MimeType: "application/gltf-buffer", ByteLength: max(b.byteLength, 0)}
		switch {
		case b.hasURI && strings.HasPrefix(b.uri, "data:"):
			r.Storage = "data-uri"
		case b.hasURI:
			r.Storage, r.URI = "external", b.uri
		case c.isGLB && i == 0:
			r.Storage = "glb"
		}
		in.Resources = append(in.Resources, r)
	}
	for i, im := range d.images {
		if im == nil {
			continue
		}
		info := c.images[i]
		r := Resource{Pointer: im.ptr}
		if info != nil {
			r.MimeType, r.Storage, r.URI, r.ByteLength = info.mime, info.storage, info.uri, int64(info.byteLength)
			if info.width > 0 && info.height > 0 {
				r.Image = &ImageInfo{Width: info.width, Height: info.height}
			}
		}
		in.Resources = append(in.Resources, r)
	}
	for _, s := range d.skins {
		in.HasSkins = in.HasSkins || s != nil
	}
	for _, m := range d.meshes {
		if m != nil && m.numTargets > 0 {
			in.HasMorphTargets = true
		}
	}
	// Draw calls and totals count every primitive of every mesh a node in a scene instances.
	seen := map[int]bool{}
	for _, s := range d.scenes {
		if s == nil {
			continue
		}
		for _, n := range s.nodes {
			c.countDraws(n, seen, in)
		}
	}
	return in
}

func (c *checker) countDraws(i int, seen map[int]bool, in *Info) {
	d := c.doc
	if i < 0 || i >= len(d.nodes) || d.nodes[i] == nil || seen[i] {
		return
	}
	seen[i] = true
	n := d.nodes[i]
	if n.mesh >= 0 && d.meshes[n.mesh] != nil {
		for _, p := range d.meshes[n.mesh].primitives {
			if p == nil {
				continue
			}
			in.DrawCallCount++
			in.MaxAttributes = max(in.MaxAttributes, len(p.attributes))
			in.MaxUVs = max(in.MaxUVs, countSemantic(p.attributes, "TEXCOORD"))
			in.MaxInfluences = max(in.MaxInfluences, 4*countSemantic(p.attributes, "JOINTS"))
			verts := c.accessorCount(p.attr("POSITION"))
			in.TotalVertexCount += max(verts, 0)
			count := verts
			if p.indices >= 0 {
				count = c.accessorCount(p.indices)
			}
			switch {
			case count <= 0:
			case p.mode == 4:
				in.TotalTriangleCount += count / 3
			case p.mode == 5 || p.mode == 6:
				in.TotalTriangleCount += max(count-2, 0)
			}
		}
	}
	for _, ch := range n.children {
		c.countDraws(ch, seen, in)
	}
}

func (c *checker) accessorCount(i int) int64 {
	if i < 0 || i >= len(c.doc.accessors) || c.doc.accessors[i] == nil {
		return -1
	}
	return c.doc.accessors[i].count
}

// WriteText writes a report for people: a summary line and then one line per message.
func WriteText(w io.Writer, r Report) {
	is := r.Issues
	fmt.Fprintf(w, "%s: %s, %s, %s, %s\n", r.URI, plural(is.NumErrors, "error"), plural(is.NumWarnings, "warning"), plural(is.NumInfos, "info"), plural(is.NumHints, "hint"))
	for _, m := range is.Messages {
		where := m.Pointer
		if m.Offset != nil {
			where = fmt.Sprintf("@%d", *m.Offset)
		}
		if where == "" {
			where = "/"
		}
		fmt.Fprintf(w, "  %-7s %s %s: %s\n", m.Severity, m.Code, where, m.Message)
	}
	if is.Truncated {
		fmt.Fprintln(w, "  (more issues not shown)")
	}
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
