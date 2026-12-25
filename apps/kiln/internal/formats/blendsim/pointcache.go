// Package blendsim reads the baked simulations a .blend file keeps: the point caches of cloth, soft bodies, particles, dynamic paint and rigid body worlds, held in the file or as .bphys files beside it, and evaluates the Cloth, Soft Body and Fluid modifiers from them, the Dynamic Paint modifier's vertex surfaces, and the Collision and Surface modifiers, which leave the mesh as it is (Modifiers). The layouts are read from the file's own SDNA and from caches Blender 5.2 writes; no Blender source is used.
package blendsim

import (
	"cmp"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The point cache flags kiln reads (PointCache.flag).
const (
	flagBaked    = 1 << 0
	flagDisk     = 1 << 6
	flagExternal = 1 << 9
)

// The data types a point cache frame holds, in the order of PTCacheMem.data and of a .bphys file's data_types bits.
const (
	DataIndex = iota
	DataLocation
	DataVelocity
	DataRotation
	DataAngularVelocity
	DataSize
	DataTimes
	DataBoids
	numData
)

// dataWords is the number of 4-byte words one point takes in each data type.
var dataWords = [numData]int{1, 3, 3, 4, 3, 1, 3, 5}

// The cache kinds a .bphys header names, the ones Blender 5.2 was seen to write.
const (
	KindSoftBody  = 0
	KindParticles = 1
	KindCloth     = 2
)

// Frame is one cached frame: the state of Points points in each data type the cache keeps, nil for those it does not.
type Frame struct {
	Frame, Points int
	// Index numbers the particle each point is, for a particle cache, whose points are the particles alive at the frame.
	Index []int32
	// Location is each point's position in world space; Velocity its velocity.
	Location, Velocity [][3]float32
	// Rotation is a rigid body's or particle's rotation as a quaternion, w first.
	Rotation [][4]float32
	// AngularVelocity is a particle's angular velocity; a cloth keeps the positions its vertices are pinned towards here.
	AngularVelocity [][3]float32
	// Size is a particle's size; Times its birth time, lifetime and death time.
	Size  []float32
	Times [][3]float32
	// Boids is a boid particle's state.
	Boids []Boid
}

// Boid is a boid particle's state as a cache keeps it.
type Boid struct {
	Health      float32
	Acc         [3]float32
	State, Mode int16
}

// Cache is a point cache: its frame range and where its frames are, in the .blend or in .bphys files beside it.
type Cache struct {
	// Name is the cache's name, which a disk cache names its files by when set.
	Name string
	// Start, End and Step are the frames the cache covers and how often it keeps one.
	Start, End, Step int
	// Baked is set for a baked cache; an unbaked one holds the frames simulated before the file was saved.
	Baked bool
	// Disk is set for a cache kept in .bphys files, Dir their directory as Blender names it (// standing for the .blend's) and Prefix the start of their names.
	Disk        bool
	Dir, Prefix string
	index       int
	kind        int
	open        func(string) ([]byte, error)
	mem         map[int]*Frame
	frames      []int
	damaged     []BadFrame
	probed      bool
	// skip is set once Damaged has returned the damaged frames, which bracket then passes over.
	skip bool
}

// BadFrame is a frame a cache holds but that cannot be read, such as one of a file cut short, and why.
type BadFrame struct {
	Frame int
	Err   error
}

// maxFrame is the last frame Blender's scenes and caches can have, whose negative is the first a cache can.
const maxFrame = 1048574

// maxGap is how many frames in a row a cache on disk may lack a file for before kiln stops looking for more: over an hour at 24 frames a second. Every frame looked for opens a file, so a damaged range would take minutes.
const maxGap = 100000

// errGap reports that the search for a cache's frames, whose range ends at end, stopped after maxGap missing files.
func errGap(end int) error {
	return fmt.Errorf("no file for this and the %d frames before it, so those up to the range's end, %d, are not looked for", maxGap-1, end)
}

// ErrNotBaked is what Open returns for a cache that holds no frames.
var ErrNotBaked = errors.New("its simulation is not baked, and kiln reads baked caches only")

// Open reads the point cache pc of a cache of kind (KindCloth and so on, -1 for any) whose disk files, when it keeps them there, are named after owner, the object or scene that holds it; open reads the files beside the .blend named fileName. A cache in the file is read at once, one on disk frame by frame as asked for.
func Open(pc blend.Value, owner string, kind int, fileName string, open func(string) ([]byte, error)) (*Cache, error) {
	if !pc.Valid() {
		return nil, errors.New("it has no point cache")
	}
	flag := pc.Int("flag")
	c := &Cache{
		Name: pc.String("name"), Start: int(pc.Int("startframe")), End: int(pc.Int("endframe")), Step: max(1, int(pc.Int("step"))),
		Baked: flag&flagBaked != 0, Disk: flag&flagDisk != 0, index: max(0, int(pc.Int("index"))), kind: kind, open: open,
	}
	c.Start, c.End = max(c.Start, -maxFrame), min(c.End, maxFrame)
	if flag&flagExternal != 0 {
		c.Disk, c.Dir = true, pc.String("path")
	}
	if !c.Disk {
		c.mem = map[int]*Frame{}
		for _, m := range pc.List("mem_cache") {
			fr, err := memFrame(m)
			if at := int(m.Int("frame")); err == nil && (at < c.Start || at > c.End) {
				err = fmt.Errorf("it holds a frame %d, outside its own range of %d to %d", at, c.Start, c.End)
			}
			if err != nil {
				c.damaged = append(c.damaged, BadFrame{int(m.Int("frame")), err})
				continue
			}
			c.mem[fr.Frame] = fr
			c.frames = append(c.frames, fr.Frame)
		}
		slices.Sort(c.frames)
		c.probed = true
		if len(c.frames) == 0 && len(c.damaged) > 0 {
			return nil, c.damaged[0].Err
		}
		if len(c.frames) == 0 {
			return nil, ErrNotBaked
		}
		return c, nil
	}
	if !c.Baked {
		return nil, ErrNotBaked
	}
	if open == nil {
		return nil, errors.New("its disk cache cannot be read: no directory was given to read it from")
	}
	c.Prefix = c.Name
	if c.Prefix == "" {
		c.Prefix = strings.ToUpper(hex.EncodeToString([]byte(owner)))
	}
	if c.Dir == "" {
		stem := strings.TrimSuffix(path.Base(strings.ReplaceAll(fileName, "\\", "/")), path.Ext(fileName))
		if fileName == "" || stem == "" {
			return nil, errors.New("its disk cache cannot be found: the .blend's file name, which names the cache's directory, was not given")
		}
		c.Dir = "//blendcache_" + stem
	}
	return c, nil
}

// File returns the path, as Blender names it, of the .bphys file that holds frame.
func (c *Cache) File(frame int) string {
	return strings.TrimSuffix(c.Dir, "/") + "/" + fmt.Sprintf("%s_%06d_%02d.bphys", c.Prefix, frame, c.index)
}

// Frame returns cached frame n, an error wrapping fs.ErrNotExist when the cache does not hold it.
func (c *Cache) Frame(n int) (*Frame, error) {
	if c.mem != nil {
		if fr := c.mem[n]; fr != nil {
			return fr, nil
		}
		return nil, fmt.Errorf("frame %d is not cached: %w", n, fs.ErrNotExist)
	}
	data, err := c.open(c.File(n))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.File(n), err)
	}
	fr, err := ParseBPhys(data, c.kind)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.File(n), err)
	}
	fr.Frame = n
	return fr, nil
}

// Frames returns the frames the cache holds in order, without those Damaged returns, reading each file of a disk cache once to find them.
func (c *Cache) Frames() []int {
	if !c.probed {
		c.probed = true
		missing := 0
		for f := c.Start; f <= c.End; f++ {
			_, err := c.Frame(f)
			if errors.Is(err, fs.ErrNotExist) {
				if missing++; missing == maxGap && f < c.End {
					c.damaged = append(c.damaged, BadFrame{f, errGap(c.End)})
					break
				}
				continue
			}
			missing = 0
			if err != nil {
				c.damaged = append(c.damaged, BadFrame{f, err})
			} else {
				c.frames = append(c.frames, f)
			}
		}
	}
	return c.frames
}

// Damaged returns the frames the cache holds that cannot be read, which Frames leaves out; a frame that was never baked is in neither. The caller reports them, so Locations and what else reads between frames then blends across them, as across frames never baked, where it otherwise fails at one.
func (c *Cache) Damaged() []BadFrame {
	c.Frames()
	c.skip = true
	return c.damaged
}

// Locations returns the points' world positions at frame, as Blender shows them: a cached frame's own, the first one's before the cache starts and the last one's after it ends, and between two cached frames their positions blended linearly.
func (c *Cache) Locations(frame float64) ([][3]float32, error) {
	lo, hi, t, err := c.bracket(frame)
	if err != nil {
		return nil, err
	}
	if lo.Location == nil {
		return nil, fmt.Errorf("frame %d holds no positions", lo.Frame)
	}
	if hi == lo || t == 0 {
		return lo.Location, nil
	}
	if len(hi.Location) != len(lo.Location) {
		return nil, fmt.Errorf("frames %d and %d hold %d and %d points", lo.Frame, hi.Frame, len(lo.Location), len(hi.Location))
	}
	out := make([][3]float32, len(lo.Location))
	for i, a := range lo.Location {
		b := hi.Location[i]
		for k := range 3 {
			out[i][k] = float32(float64(a[k]) + t*float64(b[k]-a[k]))
		}
	}
	return out, nil
}

// bracket returns the cached frames on either side of frame and how far frame is from the first to the second, both the same frame at or past either end of the cache.
func (c *Cache) bracket(frame float64) (lo, hi *Frame, t float64, err error) {
	// unread reports whether err says the cache does not hold a frame, or one Damaged returned.
	unread := func(err error) bool { return c.skip || errors.Is(err, fs.ErrNotExist) }
	if c.mem != nil {
		for _, b := range c.damaged {
			if !c.skip && math.Abs(float64(b.Frame)-frame) < 1 {
				return nil, nil, 0, b.Err
			}
		}
		fl := c.frames
		i, _ := slices.BinarySearchFunc(fl, frame, func(f int, x float64) int { return cmp.Compare(float64(f), x) })
		switch {
		case i == len(fl):
			lo = c.mem[fl[i-1]]
			return lo, lo, 0, nil
		case i == 0 || float64(fl[i]) == frame:
			lo = c.mem[fl[i]]
			return lo, lo, 0, nil
		}
		lo, hi = c.mem[fl[i-1]], c.mem[fl[i]]
		return lo, hi, (frame - float64(lo.Frame)) / float64(hi.Frame-lo.Frame), nil
	}
	// A disk cache is searched outwards from the frame, so that a frame is read without reading the whole cache.
	f := min(max(int(math.Floor(frame)), c.Start), c.End)
	for g := f; g >= c.Start; g-- {
		if lo, err = c.Frame(g); err == nil {
			break
		}
		if !unread(err) {
			return nil, nil, 0, err
		}
	}
	for g := max(f+1, int(math.Ceil(frame))); g <= c.End && (lo == nil || float64(lo.Frame) < frame); g++ {
		if hi, err = c.Frame(g); err == nil {
			break
		}
		if !unread(err) {
			return nil, nil, 0, err
		}
		hi = nil
	}
	switch {
	case lo == nil && hi == nil:
		return nil, nil, 0, fmt.Errorf("no frame of %s is cached", c.File(c.Start))
	case lo == nil:
		return hi, hi, 0, nil
	case hi == nil || float64(lo.Frame) >= frame:
		return lo, lo, 0, nil
	}
	return lo, hi, (frame - float64(lo.Frame)) / float64(hi.Frame-lo.Frame), nil
}

// memFrame reads a frame the .blend holds (PTCacheMem): each data array a block of its own, in the file's byte order.
func memFrame(m blend.Value) (*Frame, error) {
	f := m.File()
	n := int(m.Int("totpoint"))
	if n < 0 {
		return nil, fmt.Errorf("frame %d counts %d points", m.Int("frame"), n)
	}
	types := m.Int("data_types")
	if types == 0 && n > 0 {
		return nil, fmt.Errorf("frame %d holds no data for its %d points", m.Int("frame"), n)
	}
	words := make([][]uint32, numData)
	for t := range numData {
		if types&(1<<t) == 0 {
			continue
		}
		b := m.DerefAt(t, "data")
		if b == nil && n == 0 {
			// A particle cache's frame with no particle alive holds no data arrays, though it names their types.
			continue
		}
		if b == nil {
			return nil, fmt.Errorf("frame %d lacks its data of type %d", m.Int("frame"), t)
		}
		if len(b.Data) < n*dataWords[t]*4 {
			return nil, fmt.Errorf("frame %d holds %d bytes of data type %d for %d points", m.Int("frame"), len(b.Data), t, n)
		}
		w := make([]uint32, n*dataWords[t])
		for i := range w {
			w[i] = f.Order.Uint32(b.Data[i*4:])
		}
		if t == DataBoids {
			// A boid's state and mode are two int16s in its last word, in the file's byte order.
			for i := 0; i < n; i++ {
				last := b.Data[(i*5+4)*4:]
				w[i*5+4] = uint32(uint16(f.Order.Uint16(last))) | uint32(f.Order.Uint16(last[2:]))<<16
			}
		}
		words[t] = w
	}
	fr := frameOf(n, words)
	fr.Frame = int(m.Int("frame"))
	return fr, nil
}

// frameOf types the words of each data type of an n-point frame, the boids' last word holding their state and mode low half first.
func frameOf(n int, words [][]uint32) *Frame {
	fr := &Frame{Points: n}
	f := func(t, i int) float32 { return math.Float32frombits(words[t][i]) }
	vec3 := func(t int) [][3]float32 {
		if words[t] == nil {
			return nil
		}
		out := make([][3]float32, n)
		for i := range out {
			out[i] = [3]float32{f(t, 3*i), f(t, 3*i+1), f(t, 3*i+2)}
		}
		return out
	}
	if w := words[DataIndex]; w != nil {
		fr.Index = make([]int32, n)
		for i := range fr.Index {
			fr.Index[i] = int32(w[i])
		}
	}
	fr.Location, fr.Velocity, fr.AngularVelocity, fr.Times = vec3(DataLocation), vec3(DataVelocity), vec3(DataAngularVelocity), vec3(DataTimes)
	if words[DataRotation] != nil {
		fr.Rotation = make([][4]float32, n)
		for i := range fr.Rotation {
			fr.Rotation[i] = [4]float32{f(DataRotation, 4*i), f(DataRotation, 4*i+1), f(DataRotation, 4*i+2), f(DataRotation, 4*i+3)}
		}
	}
	if words[DataSize] != nil {
		fr.Size = make([]float32, n)
		for i := range fr.Size {
			fr.Size[i] = f(DataSize, i)
		}
	}
	if w := words[DataBoids]; w != nil {
		fr.Boids = make([]Boid, n)
		for i := range fr.Boids {
			fr.Boids[i] = Boid{Health: f(DataBoids, 5*i), Acc: [3]float32{f(DataBoids, 5*i+1), f(DataBoids, 5*i+2), f(DataBoids, 5*i+3)}, State: int16(w[5*i+4]), Mode: int16(w[5*i+4] >> 16)}
		}
	}
	return fr
}
