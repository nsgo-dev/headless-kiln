package sceneperf

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Defaults of StreamBudgetOptions.
const (
	DefaultStreamEyeHeight = 1.7
	DefaultStreamFOVDeg    = 60.0
	DefaultStreamWidth     = 1920
	DefaultStreamHeight    = 1080
)

// StreamBudgetOptions configures StreamBudget.
type StreamBudgetOptions struct {
	// Mode is the manifest's partition mode: in 2d the load radius is measured in XZ, in 3d in XYZ.
	Mode PartitionMode
	// Radius is the load radius: a chunk is resident while its bounds come within it of the player.
	Radius float64
	// Positions are the player's feet positions to sample; empty samples the floor centre of every chunk.
	Positions []scenecore2.Vec
	// EyeHeight lifts the camera above each position.
	EyeHeight float64
	// Width and Height are the screen resolution; 0 is DefaultStreamWidth x DefaultStreamHeight.
	Width, Height int
	// FOVDeg is the vertical field of view; 0 is DefaultStreamFOVDeg.
	FOVDeg float64
	// Format is the GPU texture format; empty is StreamTextureFormat(Target).
	Format mediatexpack.TextureFormat
	// Target picks the platform budget preset of PerfTargetBudget.
	Target PerfTarget
	// MaxVRAMMB overrides the preset's VRAM budget when above 0.
	MaxVRAMMB float64
}

// StreamSample is the memory resident with the player at one position.
type StreamSample struct {
	Index    int            `json:"index"`
	Position scenecore2.Vec `json:"position"`
	Chunks   []string       `json:"chunks"`
	// Meshes and Textures count unique contents: a mesh or image several resident chunks share counts once.
	Meshes               int     `json:"meshes"`
	Textures             int     `json:"textures"`
	Triangles            int     `json:"triangles"`
	MeshBytes            int64   `json:"meshBytes"`
	TextureFullBytes     int64   `json:"textureFullBytes"`
	TextureStreamedBytes int64   `json:"textureStreamedBytes"`
	FullMB               float64 `json:"fullMB"`
	StreamedMB           float64 `json:"streamedMB"`
	OverBudget           bool    `json:"overBudget,omitempty"`
}

// StreamTexture is one unique texture resident at a sample and the finest mip any resident use of it needs there.
type StreamTexture struct {
	// Hash is the start of the SHA-256 of the decoded pixels (or KTX2 bytes).
	Hash          string `json:"hash"`
	Name          string `json:"name"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	Mip           int    `json:"mip"`
	MipWidth      int    `json:"mipWidth"`
	MipHeight     int    `json:"mipHeight"`
	Chunks        int    `json:"chunks"`
	FullBytes     int64  `json:"fullBytes"`
	StreamedBytes int64  `json:"streamedBytes"`
}

// StreamBudgetReport is the worst-case resident memory of a partitioned level along sampled player positions.
type StreamBudgetReport struct {
	Target         PerfTarget                 `json:"target"`
	Format         mediatexpack.TextureFormat `json:"format"`
	Mode           string                     `json:"mode"`
	Radius         float64                    `json:"radius"`
	Resolution     [2]int                     `json:"resolution"`
	FOVDeg         float64                    `json:"fovDeg"`
	EyeHeight      float64                    `json:"eyeHeight"`
	BudgetMB       float64                    `json:"budgetMB"`
	Status         PerfStatus                 `json:"status"`
	Passed         bool                       `json:"passed"`
	Chunks         int                        `json:"chunks"`
	UniqueMeshes   int                        `json:"uniqueMeshes"`
	UniqueTextures int                        `json:"uniqueTextures"`
	// LevelFullMB is the whole level resident at once at full resolution, what streaming saves against.
	LevelFullMB    float64         `json:"levelFullMB"`
	PeakStreamedMB float64         `json:"peakStreamedMB"`
	PeakFullMB     float64         `json:"peakFullMB"`
	Worst          int             `json:"worst"`
	OverBudget     int             `json:"overBudget"`
	Check          PerfBudgetCheck `json:"check"`
	Samples        []StreamSample  `json:"samples"`
	WorstTextures  []StreamTexture `json:"worstTextures"`
	Notes          []string        `json:"notes,omitempty"`
}

// StreamTextureFormat is the texture format kiln texsettings defaults to for target's platform group: ASTC 4x4 on mobile and VR headsets, BC7 elsewhere.
func StreamTextureFormat(target PerfTarget) mediatexpack.TextureFormat {
	switch target {
	case PerfTargetMobile, PerfTargetVR:
		return mediatexpack.TextureFormatASTC4
	default:
		return mediatexpack.TextureFormatBC7
	}
}

type streamTex struct {
	hash      string
	name      string
	w, h      int
	fullBytes int64
}

type streamUse struct {
	tex    int
	bounds math3d.AABB
	// uvPerMeter is sqrt(UV area / world area): texels per metre once multiplied by sqrt(w*h); 0 when unknown.
	uvPerMeter float64
}

type streamChunk struct {
	id        string
	bounds    math3d.AABB
	meshes    []int
	uses      []streamUse
	triangles int
}

// StreamBudget reports, for each sampled player position, the meshes and textures of the chunks within opts.Radius counted once by content, the mip each texture needs from its texel density and the screen, and the streamed total against the platform VRAM budget.
func StreamBudget(chunks []PartitionChunk, opts StreamBudgetOptions) (StreamBudgetReport, error) {
	if len(chunks) == 0 {
		return StreamBudgetReport{}, errors.New("scene: stream budget needs at least one chunk")
	}
	if opts.Radius <= 0 || math.IsNaN(opts.Radius) || math.IsInf(opts.Radius, 0) {
		return StreamBudgetReport{}, fmt.Errorf("scene: load radius must be positive and finite, got %v", opts.Radius)
	}
	mode, err := ParsePartitionMode(string(opts.Mode))
	if err != nil {
		return StreamBudgetReport{}, fmt.Errorf("scene: invalid partition mode: %w", err)
	}
	budget, err := PerfTargetBudget(opts.Target)
	if err != nil {
		return StreamBudgetReport{}, err
	}
	if opts.MaxVRAMMB > 0 {
		budget.MaxVRAMMB = opts.MaxVRAMMB
	}
	eyeH := opts.EyeHeight
	if eyeH < 0 || math.IsNaN(eyeH) || math.IsInf(eyeH, 0) {
		return StreamBudgetReport{}, fmt.Errorf("scene: eye height must be >= 0 and finite, got %v", eyeH)
	}
	width, height := opts.Width, opts.Height
	if width <= 0 || height <= 0 {
		width, height = DefaultStreamWidth, DefaultStreamHeight
	}
	fov := opts.FOVDeg
	if fov == 0 {
		fov = DefaultStreamFOVDeg
	}
	if fov <= 0 || fov >= 180 || math.IsNaN(fov) {
		return StreamBudgetReport{}, fmt.Errorf("scene: field of view must be in (0, 180) degrees, got %v", fov)
	}
	format := opts.Format
	if format == "" {
		format = StreamTextureFormat(budget.Target)
	}
	// Screen pixels one metre covers one metre from the camera.
	pxAt1m := float64(height) / 2 / math.Tan(fov*math.Pi/360)

	var (
		texs      []streamTex
		texByHash = map[string]int{}
		texCache  = map[*scenemodel.Texture][32]byte{}
		meshBytes []int64
		meshByKey = map[[32]byte]int{}
		jms       = map[*scenemodel.Skin][]math3d.Mat4{}
		notes     []string
		undecoded = map[string]bool{}
	)
	data := make([]streamChunk, 0, len(chunks))
	for _, ch := range chunks {
		sc := streamChunk{id: ch.Info.ID, bounds: math3d.AABBEmpty()}
		if ch.Built == nil {
			return StreamBudgetReport{}, fmt.Errorf("scene: chunk %s has no scene", ch.Info.ID)
		}
		seenMesh := map[int]bool{}
		for _, d := range ch.Built.Drawables {
			if d == nil || d.LODLevel() > 0 || (d.Node != nil && !scenecore4.NodeChainVisible(d.Node)) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				if len(p.Mesh.Positions) == 0 {
					continue
				}
				wPos, _, _, idx, _ := transformPartToWorld(d, p, jms)
				partBounds := math3d.AABBEmpty()
				for _, v := range wPos {
					partBounds = partBounds.ExpandPoint(v)
				}
				sc.bounds = sc.bounds.Union(partBounds)
				sc.triangles += scenecore2.TriangleCount(p.Mesh)

				key := streamMeshHash(p.Mesh)
				mi, ok := meshByKey[key]
				if !ok {
					mi = len(meshBytes)
					meshByKey[key] = mi
					meshBytes = append(meshBytes, int64(perfMeshBufferBytes(p.Mesh)))
				}
				if !seenMesh[mi] {
					seenMesh[mi] = true
					sc.meshes = append(sc.meshes, mi)
				}

				uvPerMeter := streamUVPerMeter(wPos, p.Mesh.UVs, idx)
				for _, t := range perfMaterialTextures(p.Material) {
					if t == nil {
						continue
					}
					w, h := streamTextureSize(t)
					if w <= 0 || h <= 0 {
						if name := scenecore1.TextureName(t); !undecoded[name] {
							undecoded[name] = true
							notes = append(notes, fmt.Sprintf("texture %q has no readable size and is not counted", name))
						}
						continue
					}
					sum := scenelod.TextureContentHash(t, texCache)
					hash := hex.EncodeToString(sum[:6])
					ti, ok := texByHash[hash]
					if !ok {
						ti = len(texs)
						texByHash[hash] = ti
						texs = append(texs, streamTex{hash: hash, name: scenecore1.TextureName(t), w: w, h: h, fullBytes: mediatexpack.EstimateVRAMBytes(w, h, format, true)})
					}
					sc.uses = append(sc.uses, streamUse{tex: ti, bounds: partBounds, uvPerMeter: uvPerMeter})
				}
			}
		}
		data = append(data, sc)
	}

	positions := opts.Positions
	if len(positions) == 0 {
		for _, c := range data {
			if c.bounds.Empty() {
				continue
			}
			positions = append(positions, scenecore2.Vec{
				(float64(c.bounds.Min.X) + float64(c.bounds.Max.X)) / 2,
				float64(c.bounds.Min.Y),
				(float64(c.bounds.Min.Z) + float64(c.bounds.Max.Z)) / 2,
			})
		}
	}
	if len(positions) == 0 {
		return StreamBudgetReport{}, errors.New("scene: no positions to sample")
	}

	rep := StreamBudgetReport{
		Target:         budget.Target,
		Format:         format,
		Mode:           string(mode),
		Radius:         opts.Radius,
		Resolution:     [2]int{width, height},
		FOVDeg:         fov,
		EyeHeight:      eyeH,
		BudgetMB:       budget.MaxVRAMMB,
		Chunks:         len(chunks),
		UniqueMeshes:   len(meshBytes),
		UniqueTextures: len(texs),
		Samples:        make([]StreamSample, 0, len(positions)),
		Notes:          notes,
	}
	var levelBytes int64
	for _, b := range meshBytes {
		levelBytes += b
	}
	for _, t := range texs {
		levelBytes += t.fullBytes
	}
	rep.LevelFullMB = perfRound4(float64(levelBytes) / perfBytesPerMB)

	var worstMips map[int]int
	var worstRefs map[int]int
	var worstBytes int64 = -1
	for si, pos := range positions {
		eye := math3d.Vec3{X: float32(pos[0]), Y: float32(pos[1] + eyeH), Z: float32(pos[2])}
		feet := math3d.Vec3{X: float32(pos[0]), Y: float32(pos[1]), Z: float32(pos[2])}
		s := StreamSample{Index: si, Position: pos, Chunks: []string{}}
		meshSet := map[int]bool{}
		mips := map[int]int{}
		refs := map[int]int{}
		for _, c := range data {
			if c.bounds.Empty() || streamDistance(feet, c.bounds, mode) > opts.Radius {
				continue
			}
			s.Chunks = append(s.Chunks, c.id)
			s.Triangles += c.triangles
			for _, mi := range c.meshes {
				if !meshSet[mi] {
					meshSet[mi] = true
					s.MeshBytes += meshBytes[mi]
				}
			}
			chunkRef := map[int]bool{}
			for _, u := range c.uses {
				t := texs[u.tex]
				m := streamRequiredMip(t.w, t.h, u.uvPerMeter, streamDistance(eye, u.bounds, PartitionMode3D), pxAt1m)
				if old, ok := mips[u.tex]; !ok || m < old {
					mips[u.tex] = m
				}
				if !chunkRef[u.tex] {
					chunkRef[u.tex] = true
					refs[u.tex]++
				}
			}
		}
		s.Meshes = len(meshSet)
		s.Textures = len(mips)
		for ti, m := range mips {
			t := texs[ti]
			s.TextureFullBytes += t.fullBytes
			s.TextureStreamedBytes += streamMipBytes(t, m, format)
		}
		full := s.MeshBytes + s.TextureFullBytes
		streamed := s.MeshBytes + s.TextureStreamedBytes
		s.FullMB = perfRound4(float64(full) / perfBytesPerMB)
		s.StreamedMB = perfRound4(float64(streamed) / perfBytesPerMB)
		s.OverBudget = budget.MaxVRAMMB > 0 && float64(streamed)/perfBytesPerMB > budget.MaxVRAMMB
		if s.OverBudget {
			rep.OverBudget++
		}
		if streamed > worstBytes {
			worstBytes = streamed
			rep.Worst = si
			worstMips, worstRefs = mips, refs
		}
		if s.FullMB > rep.PeakFullMB {
			rep.PeakFullMB = s.FullMB
		}
		rep.Samples = append(rep.Samples, s)
	}
	rep.PeakStreamedMB = rep.Samples[rep.Worst].StreamedMB

	rep.WorstTextures = make([]StreamTexture, 0, len(worstMips))
	for ti, m := range worstMips {
		t := texs[ti]
		rep.WorstTextures = append(rep.WorstTextures, StreamTexture{
			Hash:          t.hash,
			Name:          t.name,
			Width:         t.w,
			Height:        t.h,
			Mip:           m,
			MipWidth:      max(1, t.w>>m),
			MipHeight:     max(1, t.h>>m),
			Chunks:        worstRefs[ti],
			FullBytes:     t.fullBytes,
			StreamedBytes: streamMipBytes(t, m, format),
		})
	}
	sort.Slice(rep.WorstTextures, func(i, j int) bool {
		a, b := rep.WorstTextures[i], rep.WorstTextures[j]
		if a.StreamedBytes != b.StreamedBytes {
			return a.StreamedBytes > b.StreamedBytes
		}
		return a.Hash < b.Hash
	})

	rep.Check = perfCheckMetric("streamedVram", float64(worstBytes)/perfBytesPerMB, budget.MaxVRAMMB, "MB")
	rep.Status = rep.Check.Status
	rep.Passed = rep.Status != PerfStatusFail
	return rep, nil
}

// SamplePolyline returns points every step along the polyline through points, from its first point to its last, both included.
func SamplePolyline(points []scenecore2.Vec, step float64) []scenecore2.Vec {
	if len(points) == 0 {
		return nil
	}
	out := []scenecore2.Vec{points[0]}
	if step <= 0 || math.IsNaN(step) || math.IsInf(step, 0) {
		return append(out, points[1:]...)
	}
	// carry is how far along the current segment the next sample lies.
	carry := step
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		seg := math.Sqrt((b[0]-a[0])*(b[0]-a[0]) + (b[1]-a[1])*(b[1]-a[1]) + (b[2]-a[2])*(b[2]-a[2]))
		for carry <= seg+1e-9 && seg > 0 {
			t := min(carry/seg, 1)
			out = append(out, scenecore2.Vec{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t})
			carry += step
		}
		carry -= seg
	}
	if last := points[len(points)-1]; out[len(out)-1] != last {
		out = append(out, last)
	}
	return out
}

// streamRequiredMip is the mip a texture of w x h needs when uvPerMeter of its UV space spans a metre of surface dist from the camera: the level whose texels are no smaller than a screen pixel.
func streamRequiredMip(w, h int, uvPerMeter, dist, pxAt1m float64) int {
	if uvPerMeter <= 0 || dist <= 0 {
		return 0
	}
	texelsPerMeter := uvPerMeter * math.Sqrt(float64(w)*float64(h))
	pixelsPerMeter := pxAt1m / dist
	ratio := texelsPerMeter / pixelsPerMeter
	if ratio <= 1 {
		return 0
	}
	maxMip := int(math.Floor(math.Log2(float64(max(w, h)))))
	return min(int(math.Floor(math.Log2(ratio))), maxMip)
}

func streamMipBytes(t streamTex, mip int, format mediatexpack.TextureFormat) int64 {
	return mediatexpack.EstimateVRAMBytes(max(1, t.w>>mip), max(1, t.h>>mip), format, true)
}

// streamDistance is the distance from p to the box b, in XZ for 2d and XYZ for 3d.
func streamDistance(p math3d.Vec3, b math3d.AABB, mode PartitionMode) float64 {
	axis := func(v, lo, hi float32) float64 {
		switch {
		case v < lo:
			return float64(lo - v)
		case v > hi:
			return float64(v - hi)
		}
		return 0
	}
	dx := axis(p.X, b.Min.X, b.Max.X)
	dz := axis(p.Z, b.Min.Z, b.Max.Z)
	if mode != PartitionMode3D {
		return math.Hypot(dx, dz)
	}
	dy := axis(p.Y, b.Min.Y, b.Max.Y)
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// streamUVPerMeter is sqrt(UV area / world area) over the triangles, 0 without UVs or area.
func streamUVPerMeter(pos []math3d.Vec3, uvs []math3d.Vec2, idx []uint32) float64 {
	if len(uvs) != len(pos) || len(pos) == 0 {
		return 0
	}
	var uvArea, worldArea float64
	tri := func(i0, i1, i2 int) {
		if i0 >= len(pos) || i1 >= len(pos) || i2 >= len(pos) {
			return
		}
		e1, e2 := pos[i1].Sub(pos[i0]), pos[i2].Sub(pos[i0])
		worldArea += float64(e1.Cross(e2).Len()) / 2
		u1x, u1y := float64(uvs[i1].X-uvs[i0].X), float64(uvs[i1].Y-uvs[i0].Y)
		u2x, u2y := float64(uvs[i2].X-uvs[i0].X), float64(uvs[i2].Y-uvs[i0].Y)
		uvArea += math.Abs(u1x*u2y-u1y*u2x) / 2
	}
	if len(idx) >= 3 {
		for t := 0; t+2 < len(idx); t += 3 {
			tri(int(idx[t]), int(idx[t+1]), int(idx[t+2]))
		}
	} else {
		for t := 0; t+2 < len(pos); t += 3 {
			tri(t, t+1, t+2)
		}
	}
	if worldArea <= 1e-12 || uvArea <= 1e-12 {
		return 0
	}
	return math.Sqrt(uvArea / worldArea)
}

// streamTextureSize is the pixel size of a decoded image, or of a KTX2 container from its header.
func streamTextureSize(t *scenemodel.Texture) (int, int) {
	if t.Image != nil {
		return perfSceneTextureSize(t)
	}
	if t.KTX2 != nil && len(t.KTX2.Bytes) >= 28 {
		return int(binary.LittleEndian.Uint32(t.KTX2.Bytes[20:24])), int(binary.LittleEndian.Uint32(t.KTX2.Bytes[24:28]))
	}
	return 0, 0
}

// streamMeshHash keys a mesh by the vertex and index data a GPU holds.
func streamMeshHash(m render3d.Mesh) [32]byte {
	h := sha256.New()
	var buf [4]byte
	f := func(v float32) {
		binary.LittleEndian.PutUint32(buf[:], math.Float32bits(v))
		_, _ = h.Write(buf[:])
	}
	u := func(v uint32) {
		binary.LittleEndian.PutUint32(buf[:], v)
		_, _ = h.Write(buf[:])
	}
	section := func(tag string, n int) {
		_, _ = h.Write([]byte(tag))
		u(uint32(n))
	}
	section("p", len(m.Positions))
	for _, v := range m.Positions {
		f(v.X)
		f(v.Y)
		f(v.Z)
	}
	section("n", len(m.Normals))
	for _, v := range m.Normals {
		f(v.X)
		f(v.Y)
		f(v.Z)
	}
	section("t", len(m.Tangents))
	for _, v := range m.Tangents {
		f(v.X)
		f(v.Y)
		f(v.Z)
		f(v.W)
	}
	section("uv", len(m.UVs))
	for _, v := range m.UVs {
		f(v.X)
		f(v.Y)
	}
	section("uv2", len(m.UV2s))
	for _, v := range m.UV2s {
		f(v.X)
		f(v.Y)
	}
	section("c", len(m.Colors))
	for _, c := range m.Colors {
		u(uint32(c))
	}
	section("lc", len(m.LinearColors))
	for _, v := range m.LinearColors {
		f(v.X)
		f(v.Y)
		f(v.Z)
		f(v.W)
	}
	section("i", len(m.Indices))
	for _, i := range m.Indices {
		u(i)
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum
}
