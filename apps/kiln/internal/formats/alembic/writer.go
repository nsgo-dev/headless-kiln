// Package alembic writes Alembic (.abc) archives in the Ogawa container, the subset Kiln exports: AbcGeom Xform, PolyMesh and Curves objects sampled on one uniform time sampling. It reads them back (reader.go, decode.go), along with the Xform, PolyMesh and SubD caches other tools write.
//
// The byte layout follows the Alembic 1.8 sources (github.com/alembic/alembic, lib/Alembic):
//   - Ogawa/OStream.cpp, OGroup.cpp, OData.cpp: the 16-byte header ("Ogawa", the frozen byte, version 0x0001, the root group's offset), data blocks as a uint64 size and the bytes, groups as a uint64 child count and uint64 child offsets with the top bit marking data, 0 an empty group and 0x8000000000000000 empty data.
//   - AbcCoreOgawa/AwImpl.cpp: the root group's children (file version, library version, top object, archive metadata, time samplings, indexed metadata).
//   - AbcCoreOgawa/OwData.cpp, OwImpl.cpp, CpwData.cpp, CpwImpl.cpp, ApwImpl.cpp, SpwImpl.cpp, WriteUtil.cpp, MetaDataMap.cpp: object and property groups, the packed property and object headers, the sample digests and the hashes beside each object's child headers, sample deduplication and the first and last changed sample indices.
//   - AbcCoreAbstract/ArraySample.cpp, Util/Murmur3.cpp, Util/SpookyV2.cpp, Util/TokenMap.cpp: sample keys and metadata serialization.
//
// Verified: the Murmur3 and SpookyHash ports against Alembic's own code (hash_test.go); every other rule is a reading of those sources, checked by parsing the files back (reader.go) and, where Blender is installed, by importing them. Inferred: the archive metadata leaves out _ai_DateWritten, which Abc::CreateArchiveWithInfo adds, so that the output is deterministic.
package alembic

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strings"
)

// Alembic's PlainOldDataType values (Util/PlainOldDataType.h), as the property headers store them.
const (
	podBool    = 0
	podUint8   = 1
	podInt16   = 4
	podUint32  = 5
	podInt32   = 6
	podFloat32 = 10
	podFloat64 = 11
)

var podSize = map[uint8]int{podBool: 1, podUint8: 1, podInt16: 2, podUint32: 4, podInt32: 4, podFloat32: 4, podFloat64: 8}

var podName = map[uint8]string{podInt16: "int16_t", podInt32: "int32_t", podFloat32: "float32_t", podFloat64: "float64_t"}

const (
	kindCompound = 0
	kindScalar   = 1
	kindArray    = 2
)

const (
	// fileVersion is ALEMBIC_OGAWA_FILE_VERSION (AbcCoreOgawa/Foundation.h); libraryVersion is ALEMBIC_LIBRARY_VERSION of Alembic 1.8.13, the release these files follow.
	fileVersion    = 0
	libraryVersion = 10813
	emptyData      = uint64(0x8000000000000000)
)

// metaData is an Alembic MetaData: TokenMap::get serializes it as key=value pairs joined by ';' in key order, leaving out empty values.
type metaData map[string]string

func (m metaData) serialize() string {
	keys := make([]string, 0, len(m))
	for k, v := range m {
		if v != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(';')
		}
		b.WriteString(k + "=" + m[k])
	}
	return b.String()
}

// property is one property as an Abc writer creates it: a compound of other properties, or a scalar or array property with one raw little-endian sample per time sample.
type property struct {
	name    string
	meta    metaData
	kind    int
	pod     uint8
	extent  int
	ts      uint32
	samples [][]byte
	props   []*property
}

// object is one Alembic object: its properties (the top compound) and its children.
type object struct {
	name     string
	meta     metaData
	props    []*property
	children []*object
}

type timeSampling struct {
	timePerCycle float64
	times        []float64
}

type sampleKey struct {
	numBytes int
	digest   [2]uint64
}

// archiveWriter lays out an archive bottom-up: every data block and group is appended once its children are written, so each group can name their offsets.
type archiveWriter struct {
	buf      []byte
	written  map[sampleKey]uint64
	mdIndex  map[string]uint32
	mdList   []string
	sampling []timeSampling
	maxSamps []uint32
}

func (w *archiveWriter) u64(v uint64) { w.buf = binary.LittleEndian.AppendUint64(w.buf, v) }

// data appends a data block of the concatenated parts and returns its child reference, or the empty-data reference for no bytes (OGroup::createData).
func (w *archiveWriter) data(parts ...[]byte) uint64 {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	if n == 0 {
		return emptyData
	}
	pos := uint64(len(w.buf))
	w.u64(uint64(n))
	for _, p := range parts {
		w.buf = append(w.buf, p...)
	}
	return pos | emptyData
}

// group appends a group of children and returns its offset, or 0, the empty group, for no children (OGroup::freeze).
func (w *archiveWriter) group(children []uint64) uint64 {
	if len(children) == 0 {
		return 0
	}
	pos := uint64(len(w.buf))
	w.u64(uint64(len(children)))
	for _, c := range children {
		w.u64(c)
	}
	return pos
}

// metaIndex is MetaDataMap::getIndex: 0 for no metadata, 1-254 for the table's entries, 255 for metadata the header stores inline.
func (w *archiveWriter) metaIndex(s string) uint32 {
	if s == "" {
		return 0
	}
	if len(s) < 256 {
		if i, ok := w.mdIndex[s]; ok {
			return i + 1
		}
		if len(w.mdIndex) < 254 {
			i := uint32(len(w.mdIndex))
			w.mdIndex[s] = i
			w.mdList = append(w.mdList, s)
			return i + 1
		}
	}
	return 255
}

// pushHint is pushUint32WithHint: 1, 2 or 4 little-endian bytes.
func pushHint(b []byte, v uint32, hint uint32) []byte {
	switch hint {
	case 0:
		return append(b, byte(v))
	case 1:
		return binary.LittleEndian.AppendUint16(b, uint16(v))
	default:
		return binary.LittleEndian.AppendUint32(b, v)
	}
}

// hashPropertyHeader is HashPropertyHeader.
func (w *archiveWriter) hashPropertyHeader(h *spooky, p *property) {
	b := []byte(p.name)
	b = append(b, p.meta.serialize()...)
	if p.kind != kindCompound {
		b = append(b, p.pod, byte(p.extent))
		if p.kind == kindScalar {
			b = append(b, 0)
		}
		ts := w.sampling[p.ts]
		b = binary.LittleEndian.AppendUint64(b, math.Float64bits(ts.timePerCycle))
		b = binary.LittleEndian.AppendUint32(b, uint32(len(ts.times)))
		for _, t := range ts.times {
			b = binary.LittleEndian.AppendUint64(b, math.Float64bits(t))
		}
	}
	if len(b) > 0 {
		h.update(b)
	}
}

// writtenProperty is what a parent compound needs of a written child: its group, its header fields and its hash.
type writtenProperty struct {
	ref                  uint64
	p                    *property
	scalarLike, homog    bool
	numSamples           uint32
	firstChanged, lastCh uint32
	hash                 [2]uint64
}

// writeProperty writes a scalar or array property's group as ApwImpl::setSample and SpwImpl::setSample do: sample 0, then each sample that differs from the one before it, repeating the last written sample over any unchanged run between two changes, each array sample followed by its dimensions (empty for rank-1 non-string data). The running hash folds in each sample's digest.
func (w *archiveWriter) writeProperty(p *property) writtenProperty {
	if p.kind == kindCompound {
		return w.writeCompound(p)
	}
	elem := podSize[p.pod] * p.extent
	var children []uint64
	var first, last uint32
	var prevKey sampleKey
	var prevRef uint64
	var prevPoints int
	scalarLike, homog := true, true
	var hash [2]uint64
	for i, s := range p.samples {
		k := sampleKey{numBytes: len(s), digest: murmur3(s)}
		if len(s) == 0 {
			k.digest = [2]uint64{}
		}
		if i == 0 || k != prevKey {
			if first != 0 {
				for j := last + 1; j < uint32(i); j++ {
					children = append(children, prevRef)
					if p.kind == kindArray {
						children = append(children, emptyData)
					}
				}
			}
			ref, ok := w.written[k]
			if !ok {
				var dig [16]byte
				binary.LittleEndian.PutUint64(dig[:], k.digest[0])
				binary.LittleEndian.PutUint64(dig[8:], k.digest[1])
				ref = w.data(dig[:], s)
				if len(s) == 0 {
					ref = emptyData
				}
				w.written[k] = ref
			}
			children = append(children, ref)
			points := 1
			if p.kind == kindArray {
				children = append(children, emptyData)
				points = len(s) / elem
				if points != 1 {
					scalarLike = false
				}
				// ApwImpl compares the point count with the written sample's pod count, so only extent-1 (or empty) arrays stay homogenous.
				if homog && points != points*p.extent {
					homog = false
				}
			}
			if first == 0 {
				first = uint32(i)
			}
			last = uint32(i)
			prevKey, prevRef, prevPoints = k, ref, points
		}
		d := prevKey.digest
		if p.kind == kindArray {
			d = hashDimensions(uint64(prevPoints), d)
		}
		if i == 0 {
			hash = d
		} else {
			hash[0], hash[1], _, _ = spookyShortEnd(hash[0], hash[1], d[0], d[1])
		}
	}
	n := uint32(len(p.samples))
	stored := n
	if last == 0 && n > 0 {
		stored = 1
	}
	for int(p.ts) >= len(w.maxSamps) {
		w.maxSamps = append(w.maxSamps, 0)
	}
	w.maxSamps[p.ts] = max(w.maxSamps[p.ts], stored)
	h := newSpooky()
	w.hashPropertyHeader(h, p)
	if stored != 0 {
		h.updateWords(hash[:])
	}
	h0, h1 := h.final()
	return writtenProperty{ref: w.group(children), p: p, scalarLike: scalarLike, homog: homog, numSamples: n, firstChanged: first, lastCh: last, hash: [2]uint64{h0, h1}}
}

// hashDimensions is HashDimensions for a rank-1 sample.
func hashDimensions(points uint64, d [2]uint64) [2]uint64 {
	h := newSpooky()
	h.updateWords([]uint64{points})
	h.updateWords(d[:])
	a, b := h.final()
	return [2]uint64{a, b}
}

// propertyHeaders writes the headers of a compound's properties as CpwData::writePropertyHeaders and WritePropertyInfo do.
func (w *archiveWriter) propertyHeaders(ps []writtenProperty) []byte {
	var b []byte
	for _, wp := range ps {
		p := wp.p
		md := p.meta.serialize()
		maxSize := uint32(max(len(md), len(p.name)))
		if p.kind != kindCompound {
			maxSize = max(maxSize, wp.numSamples, p.ts)
		}
		var hint uint32
		switch {
		case maxSize > 255 && maxSize < 65536:
			hint = 1
		case maxSize >= 65536:
			hint = 2
		}
		info := 0x000c & (hint << 2)
		mdi := w.metaIndex(md)
		info |= 0xff00000 & (mdi << 20)
		if p.kind == kindCompound {
			b = pushHint(b, info, 2)
		} else {
			info |= 0x0003 & uint32(p.kind)
			if wp.scalarLike {
				info |= 1
			}
			info |= 0x00f0 & (uint32(p.pod) << 4)
			if p.ts != 0 {
				info |= 0x0100
			}
			needsFirstLast := false
			if wp.firstChanged == 0 && wp.lastCh == 0 {
				info |= 0x800
			} else if wp.firstChanged != 1 || wp.lastCh != wp.numSamples-1 {
				info |= 0x0200
				needsFirstLast = true
			}
			info |= 0xff000 & (uint32(p.extent) << 12)
			if wp.homog {
				info |= 0x400
			}
			b = pushHint(b, info, 2)
			b = pushHint(b, wp.numSamples, hint)
			if needsFirstLast {
				b = pushHint(b, wp.firstChanged, hint)
				b = pushHint(b, wp.lastCh, hint)
			}
			if p.ts != 0 {
				b = pushHint(b, p.ts, hint)
			}
		}
		b = pushHint(b, uint32(len(p.name)), hint)
		b = append(b, p.name...)
		if mdi == 0xff {
			b = pushHint(b, uint32(len(md)), hint)
			b = append(b, md...)
		}
	}
	return b
}

// writeProps writes a compound's property groups and then its headers, returning the compound's children and the hashes of its properties.
func (w *archiveWriter) writeProps(props []*property) ([]uint64, []uint64) {
	var children, hashes []uint64
	written := make([]writtenProperty, len(props))
	for i, p := range props {
		written[i] = w.writeProperty(p)
		children = append(children, written[i].ref)
		hashes = append(hashes, written[i].hash[0], written[i].hash[1])
	}
	if len(written) > 0 {
		children = append(children, w.data(w.propertyHeaders(written)))
	}
	return children, hashes
}

// writeCompound is a compound property's group and hash (CpwImpl's destructor).
func (w *archiveWriter) writeCompound(p *property) writtenProperty {
	children, hashes := w.writeProps(p.props)
	h := newSpooky()
	if len(hashes) > 0 {
		h.updateWords(hashes)
	}
	w.hashPropertyHeader(h, p)
	h0, h1 := h.final()
	return writtenProperty{ref: w.group(children), p: p, hash: [2]uint64{h0, h1}}
}

// writeObject writes an object's group, properties first, then its children and their headers with the data and children hashes (OwData::writeHeaders), and returns the object's hash (OwImpl's destructor).
func (w *archiveWriter) writeObject(o *object) (uint64, [2]uint64) {
	propChildren, propHashes := w.writeProps(o.props)
	propsRef := w.group(propChildren)
	children := []uint64{propsRef}
	var childHashes []uint64
	var headers []byte
	for _, c := range o.children {
		ref, h := w.writeObject(c)
		children = append(children, ref)
		childHashes = append(childHashes, h[0], h[1])
		headers = pushHint(headers, uint32(len(c.name)), 2)
		headers = append(headers, c.name...)
		md := c.meta.serialize()
		mdi := w.metaIndex(md)
		headers = pushHint(headers, mdi, 0)
		if mdi == 0xff {
			headers = pushHint(headers, uint32(len(md)), 2)
			headers = append(headers, md...)
		}
	}
	dh := newSpooky()
	if len(propHashes) > 0 {
		dh.updateWords(propHashes)
	}
	var hashes [4]uint64
	hashes[0], hashes[1] = dh.final()
	io := newSpooky()
	if len(childHashes) > 0 {
		io.updateWords(childHashes)
		hashes[2], hashes[3] = io.final()
	}
	for _, v := range hashes {
		headers = binary.LittleEndian.AppendUint64(headers, v)
	}
	io.updateWords(hashes[:2])
	children = append(children, w.data(headers))
	if md := o.meta.serialize(); md != "" {
		io.update([]byte(md))
	}
	io.update([]byte(o.name))
	h0, h1 := io.final()
	return w.group(children), [2]uint64{h0, h1}
}

// encodeArchive writes top's children as the archive's objects, with sampling[0] the identity sampling every archive starts with.
func encodeArchive(meta metaData, sampling []timeSampling, top []*object) []byte {
	w := &archiveWriter{
		buf:      []byte{'O', 'g', 'a', 'w', 'a', 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0},
		written:  map[sampleKey]uint64{},
		mdIndex:  map[string]uint32{},
		sampling: sampling,
		maxSamps: make([]uint32, len(sampling)),
	}
	var root []uint64
	root = append(root, w.data(binary.LittleEndian.AppendUint32(nil, fileVersion)))
	root = append(root, w.data(binary.LittleEndian.AppendUint32(nil, libraryVersion)))
	topRef, _ := w.writeObject(&object{children: top})
	root = append(root, topRef)
	root = append(root, w.data([]byte(meta.serialize())))
	var ts []byte
	for i, s := range sampling {
		ts = binary.LittleEndian.AppendUint32(ts, w.maxSamps[i])
		ts = binary.LittleEndian.AppendUint64(ts, math.Float64bits(s.timePerCycle))
		ts = binary.LittleEndian.AppendUint32(ts, uint32(len(s.times)))
		for _, t := range s.times {
			ts = binary.LittleEndian.AppendUint64(ts, math.Float64bits(t))
		}
	}
	root = append(root, w.data(ts))
	var md []byte
	for _, s := range w.mdList {
		md = append(md, byte(len(s)))
		md = append(md, s...)
	}
	root = append(root, w.data(md))
	rootPos := w.group(root)
	binary.LittleEndian.PutUint64(w.buf[8:], rootPos)
	w.buf[5] = 0xff
	return w.buf
}

// checkName refuses the names Alembic refuses for objects and properties: empty ones and ones holding '/'.
func checkName(kind, name string) error {
	if name == "" || strings.Contains(name, "/") {
		return fmt.Errorf("alembic: invalid %s name %q", kind, name)
	}
	return nil
}

// checkMeta refuses metadata TokenMap::get would throw on.
func checkMeta(m metaData) error {
	for k, v := range m {
		if strings.ContainsAny(k, ";=") || strings.ContainsAny(v, ";=") {
			return fmt.Errorf("alembic: metadata %q=%q holds ';' or '='", k, v)
		}
	}
	return nil
}
