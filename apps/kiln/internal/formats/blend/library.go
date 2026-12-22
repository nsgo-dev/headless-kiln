// Data linked from other .blend files. A file stores each ID it links from a library as a placeholder block (code ID) holding only the ID's name and a pointer to the Library data-block, whose path names the library file, // standing for the linking file's directory. This file was written from the Blender manual (Linking and Appending, Library Overrides) and from files Blender saved, read through their SDNA catalogue, without reference to Blender's source code.
package blend

import (
	"path"
	"strings"
)

// link makes f, read from the directory base, find the IDs it links in their libraries as r reads them.
func (r *reader) link(f *File, base string) {
	f.base = base
	f.linked = func(b *Block) *Block { return r.linked(f, b) }
}

// linked returns the block linked ID placeholder b of file f stands for in its library: the ID of the same name there, followed in turn when the library links it from another file. It returns nil, reporting why, when the library cannot be read or does not hold the ID, and for a placeholder whose libraries link it back to itself.
func (r *reader) linked(f *File, b *Block) *Block {
	if r.linking[b] {
		return nil
	}
	r.linking[b] = true
	defer delete(r.linking, b)
	id := f.View(b)
	name := id.String("name")
	lf, lib := r.library(f, f.ResolveID(id.Ptr("lib")))
	if lf == nil {
		return nil
	}
	if r.libIDs[lf] == nil {
		ids := map[string]*Block{}
		for _, c := range lf.Blocks {
			if !c.IsID() {
				continue
			}
			v := lf.View(c)
			if c.Code != placeholderCode {
				v = v.Sub("id")
			}
			// A library's own ID wins over a placeholder of the same name.
			if n := v.String("name"); n != "" && (ids[n] == nil || ids[n].Code == placeholderCode) {
				ids[n] = c
			}
		}
		r.libIDs[lf] = ids
	}
	c := r.libIDs[lf][name]
	if c != nil && c.Code == placeholderCode {
		c = lf.follow(c)
		if c.Code == placeholderCode {
			c = nil
		}
	}
	if c == nil {
		r.warn("linked_library", name[min(2, len(name)):], "the data-block linked from %s is not there and is left out%s", lib, keepGLTF)
	}
	return c
}

// library reads the library file Library block lb of file f names, once however many IDs link from it, and returns it with its path as Options.Open takes it; nil when it cannot be read, which is reported once.
func (r *reader) library(f *File, lb *Block) (*File, string) {
	if lb == nil {
		return nil, ""
	}
	lv := f.View(lb)
	p := f.mainPath(lv.String("filepath", "name"))
	if lf, ok := r.libs[p]; ok {
		return lf, p
	}
	r.libs[p] = nil
	var data []byte
	if pf := lv.Get("packedfile"); pf.Valid() {
		if d := pf.Deref("data"); d != nil {
			data = d.Data[:min(len(d.Data), max(0, int(pf.Int("size"))))]
		}
	}
	var err error
	switch {
	case data != nil:
	case r.open == nil:
		r.warn("linked_library", lv.IDName(), "the library %s is not packed and no directory was given to read it from; the data linked from it is left out%s", p, keepGLTF)
		return nil, p
	default:
		if data, err = r.open(p); err != nil {
			r.warn("linked_library", lv.IDName(), "the library %s could not be read (%v); the data linked from it is left out%s", p, err, keepGLTF)
			return nil, p
		}
	}
	lf, err := Parse(data)
	if err != nil {
		r.warn("linked_library", lv.IDName(), "the library %s could not be parsed (%v); the data linked from it is left out%s", p, err, keepGLTF)
		return nil, p
	}
	dir := path.Dir(p)
	if rel, ok := strings.CutPrefix(p, "//"); ok {
		dir = "//" + path.Dir(rel)
	}
	r.link(lf, dir)
	r.libs[p] = lf
	return lf, p
}

// mainPath turns path p, as file f names it, // standing for f's directory, into a path as Options.Open takes it, // standing for the directory of the file read.
func (f *File) mainPath(p string) string {
	if f == nil || f.base == "" {
		return p
	}
	rel, ok := strings.CutPrefix(strings.ReplaceAll(p, "\\", "/"), "//")
	if !ok {
		return p
	}
	if base, ok := strings.CutPrefix(f.base, "//"); ok {
		return "//" + path.Join(base, rel)
	}
	return path.Join(f.base, rel)
}

// within makes the file block b was read from the one r reads, for data linked from a library, and returns what puts r's file back.
func (r *reader) within(b *Block) func() {
	f := r.f
	r.f = f.of(b)
	return func() { r.f = f }
}
