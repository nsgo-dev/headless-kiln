package scene

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/sceneformat"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// PointerChannel is a KHR_animation_pointer channel of a model's clip, which Kiln sets aside before NSGo Game loads the model: gltf.Load refuses any channel whose target path is "pointer" (https://github.com/nsgo-dev/nsgo-game/issues/4033). Drop this, pointerFS and PointerPlayer once NSGo Game loads and plays these channels itself.
type PointerChannel struct {
	// Clip is the name of the glTF animation the channel belongs to, and Anim its index.
	Clip string
	Anim int
	// Pointer is the JSON pointer the channel animates, such as /materials/0/emissiveFactor.
	Pointer string
	// Interpolation is LINEAR, STEP or CUBICSPLINE.
	Interpolation string
	// Times are the key times in seconds.
	Times []float32
	// Values holds Width floats per key, three times that for CUBICSPLINE (in-tangent, value, out-tangent).
	Values []float32
	Width  int
}

// pointerRef is a stripped channel as the JSON names it: its clip and the accessors of its sampler, read from the loaded document.
type pointerRef struct {
	clip          string
	anim          int
	pointer       string
	interpolation string
	input, output int
}

// pointerFS serves .glb and .gltf files without their KHR_animation_pointer channels, so NSGo Game loads them, and remembers what it took out of each file. Every other file, and a model without such channels, is served as it is.
type pointerFS struct {
	fs.FS
	mu       sync.Mutex
	stripped map[string][]pointerRef // by the slash-separated path read
}

func newPointerFS(fsys fs.FS) *pointerFS { return &pointerFS{FS: fsys} }

func isGLTFName(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".glb" || ext == ".gltf"
}

func (p *pointerFS) ReadFile(name string) ([]byte, error) {
	data, err := fs.ReadFile(p.FS, name)
	if err != nil || !isGLTFName(name) {
		return data, err
	}
	return p.strip(name, data), nil
}

func (p *pointerFS) Open(name string) (fs.File, error) {
	f, err := p.FS.Open(name)
	if err != nil || !isGLTFName(name) {
		return f, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return p.FS.Open(name)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	data = p.strip(name, data)
	return &memFile{Reader: bytes.NewReader(data), info: sizedInfo{info, int64(len(data))}}, nil
}

func (p *pointerFS) Stat(name string) (fs.FileInfo, error) { return fs.Stat(p.FS, name) }

func (p *pointerFS) ReadDir(name string) ([]fs.DirEntry, error) { return fs.ReadDir(p.FS, name) }

// strip returns data without its pointer channels, recording them under name, or data itself.
func (p *pointerFS) strip(name string, data []byte) []byte {
	out, refs := splitPointerChannels(data, strings.EqualFold(path.Ext(name), ".glb"))
	if len(refs) == 0 {
		return data
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stripped == nil {
		p.stripped = map[string][]pointerRef{}
	}
	p.stripped[path.Clean(name)] = refs
	return out
}

// files returns the paths with stripped channels, sorted.
func (p *pointerFS) files() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	names := make([]string, 0, len(p.stripped))
	for n := range p.stripped {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

func (p *pointerFS) refs(name string) []pointerRef {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stripped[path.Clean(name)]
}

type memFile struct {
	*bytes.Reader
	info fs.FileInfo
}

func (f *memFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *memFile) Close() error               { return nil }

type sizedInfo struct {
	fs.FileInfo
	size int64
}

func (i sizedInfo) Size() int64 { return i.size }

// splitPointerChannels removes the channels whose target path is "pointer" from a glTF JSON document or GLB, keeping their samplers and accessors so the indices of everything else stay put. It returns data unchanged and no refs when there are none or the file does not decode, which leaves the error to gltf.Load.
func splitPointerChannels(data []byte, glb bool) ([]byte, []pointerRef) {
	js := data
	var bin []byte
	if glb {
		if len(data) < 20 || binary.LittleEndian.Uint32(data[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(data[16:20]) != 0x4E4F534A {
			return data, nil
		}
		n := int(binary.LittleEndian.Uint32(data[12:16]))
		if 20+n > len(data) {
			return data, nil
		}
		js, bin = data[20:20+n], data[20+n:]
	}
	if !bytes.Contains(js, []byte(`"pointer"`)) {
		return data, nil
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(js, &doc) != nil {
		return data, nil
	}
	var anims []map[string]json.RawMessage
	if json.Unmarshal(doc["animations"], &anims) != nil {
		return data, nil
	}
	var refs []pointerRef
	for ai, a := range anims {
		var channels []map[string]json.RawMessage
		if json.Unmarshal(a["channels"], &channels) != nil {
			continue
		}
		var samplers []struct {
			Input         *int   `json:"input"`
			Output        *int   `json:"output"`
			Interpolation string `json:"interpolation"`
		}
		_ = json.Unmarshal(a["samplers"], &samplers)
		var name string
		_ = json.Unmarshal(a["name"], &name)
		kept := channels[:0]
		for _, ch := range channels {
			var target struct {
				Path       string `json:"path"`
				Extensions struct {
					Pointer struct {
						Pointer string `json:"pointer"`
					} `json:"KHR_animation_pointer"`
				} `json:"extensions"`
			}
			if json.Unmarshal(ch["target"], &target) != nil || target.Path != "pointer" {
				kept = append(kept, ch)
				continue
			}
			var si int
			if json.Unmarshal(ch["sampler"], &si) == nil && si >= 0 && si < len(samplers) && samplers[si].Input != nil && samplers[si].Output != nil {
				interp := samplers[si].Interpolation
				if interp == "" {
					interp = "LINEAR"
				}
				if name == "" {
					name = fmt.Sprintf("#%d", ai)
				}
				refs = append(refs, pointerRef{clip: name, anim: ai, pointer: target.Extensions.Pointer.Pointer, interpolation: interp, input: *samplers[si].Input, output: *samplers[si].Output})
			}
		}
		if len(kept) == len(channels) {
			continue
		}
		raw, err := json.Marshal(kept)
		if err != nil {
			return data, nil
		}
		a["channels"] = raw
	}
	if len(refs) == 0 {
		return data, nil
	}
	raw, err := json.Marshal(anims)
	if err != nil {
		return data, nil
	}
	doc["animations"] = raw
	out, err := json.Marshal(doc)
	if err != nil {
		return data, nil
	}
	if !glb {
		return out, refs
	}
	var binChunk []byte
	if len(bin) >= 8 {
		n := int(binary.LittleEndian.Uint32(bin[0:4]))
		if 8+n <= len(bin) && binary.LittleEndian.Uint32(bin[4:8]) == 0x004E4942 {
			binChunk = bin[8 : 8+n]
		}
	}
	return packGLB(out, binChunk), refs
}

// loadPointerChannels reads the keys of the channels stripped from the model at file out of its loaded document. A channel whose accessors do not decode is left out.
func loadPointerChannels(doc *gltf.Document, refs []pointerRef) []PointerChannel {
	var out []PointerChannel
	for _, r := range refs {
		if r.output < 0 || r.output >= len(doc.Accessors) {
			continue
		}
		times, err := doc.ReadScalar(r.input)
		if err != nil || len(times) == 0 {
			continue
		}
		width := doc.Accessors[r.output].Type.Components()
		values, err := readAccessorFloats(doc, r.output, width)
		if err != nil {
			continue
		}
		keyWidth := width
		if r.interpolation == "CUBICSPLINE" {
			keyWidth *= 3
		}
		if len(values) != len(times)*keyWidth {
			continue
		}
		out = append(out, PointerChannel{Clip: r.clip, Anim: r.anim, Pointer: r.pointer, Interpolation: r.interpolation, Times: times, Values: values, Width: width})
	}
	return out
}

func readAccessorFloats(doc *gltf.Document, acc, width int) ([]float32, error) {
	switch width {
	case 1:
		return doc.ReadScalar(acc)
	case 2:
		vs, err := doc.ReadVec2(acc)
		out := make([]float32, 0, 2*len(vs))
		for _, v := range vs {
			out = append(out, v.X, v.Y)
		}
		return out, err
	case 3:
		vs, err := doc.ReadVec3(acc)
		out := make([]float32, 0, 3*len(vs))
		for _, v := range vs {
			out = append(out, v.X, v.Y, v.Z)
		}
		return out, err
	case 4:
		vs, err := doc.ReadVec4(acc)
		out := make([]float32, 0, 4*len(vs))
		for _, v := range vs {
			out = append(out, v.X, v.Y, v.Z, v.W)
		}
		return out, err
	}
	return nil, fmt.Errorf("accessor %d has %d components", acc, width)
}

// Duration is the time of the channel's last key.
func (c PointerChannel) Duration() time.Duration {
	if len(c.Times) == 0 {
		return 0
	}
	return time.Duration(float64(c.Times[len(c.Times)-1]) * float64(time.Second))
}

// PointerChannels returns the KHR_animation_pointer channels set aside from the model of the object id, in file order, or nil.
func (s *Scene) PointerChannels(id string) []PointerChannel {
	if s == nil || s.pointerChannels == nil {
		return nil
	}
	return s.pointerChannels[id]
}

// PointerObjects lists the model objects with set-aside KHR_animation_pointer channels, in document order.
func (s *Scene) PointerObjects() []string {
	if s == nil {
		return nil
	}
	var ids []string
	for _, id := range s.Order {
		if len(s.pointerChannels[id]) > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

// collectPointerChannels reads the set-aside channels of every model object, binds them for PointerPlayer, and notes once per file that NSGo Game could not load them.
func (s *Scene) collectPointerChannels() []diag.Diagnostic {
	if s.pointerFS == nil || s.Doc == nil || s.Built == nil {
		return nil
	}
	files := s.pointerFS.files()
	if len(files) == 0 {
		return nil
	}
	noted := map[string]bool{}
	var ds []diag.Diagnostic
	walkDoc(s.Doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		if o.Model == "" || s.Built.Models[o.ID] == nil {
			return
		}
		file := path.Clean(o.Model)
		refs := s.pointerFS.refs(file)
		if len(refs) == 0 {
			return
		}
		doc, err := s.Assets.Model(o.Model)
		if err != nil || doc == nil {
			return
		}
		chans := loadPointerChannels(doc, refs)
		if s.pointerChannels == nil {
			s.pointerChannels = map[string][]PointerChannel{}
		}
		s.pointerChannels[o.ID] = chans
		played := s.pointerPlayer().bind(s, o, chans)
		if noted[file] {
			return
		}
		noted[file] = true
		d := diag.Diagnostic{
			Severity: diag.Info,
			Code:     diag.CodeModelDroppedContent,
			Stage:    diag.StageBuild,
			File:     s.Path,
			Object:   o.ID,
			Message:  pointerMessage(o.Model, len(refs), played),
		}
		d.Field, d.Line, d.Column = s.Locate(o.ID, "model")
		ds = append(ds, d)
	})
	for _, f := range files {
		if !noted[f] {
			ds = append(ds, diag.Diagnostic{Severity: diag.Info, Code: diag.CodeModelDroppedContent, Stage: diag.StageBuild, File: s.Path, Message: pointerMessage(f, len(s.pointerFS.refs(f)), 0)})
		}
	}
	return ds
}

func pointerMessage(model string, n, played int) string {
	msg := fmt.Sprintf("model %q has %s NSGo Game cannot load (nsgo-game#4033), so it is loaded without them", model, plural(n, "KHR_animation_pointer channel", "KHR_animation_pointer channels"))
	switch {
	case played == n:
		return msg + "; kiln plays them itself when a cutscene plays their clip"
	case played > 0:
		return msg + fmt.Sprintf("; kiln plays %d of them when a cutscene plays their clip (material factors, the base color texture's offset and scale, light intensity and color and camera yfov)", played)
	}
	return msg + "; kiln plays only material factors, the base color texture's offset and scale, light intensity and color and camera yfov, which a cutscene playing their clip on the model's object would animate"
}
