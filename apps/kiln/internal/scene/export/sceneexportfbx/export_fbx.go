package sceneexportfbx

import (
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// fbxGroup is the parts of one drawable written as one FBX geometry: its rigid parts, in the space of its node, or its skinned parts, in their bind space.
type FbxGroup struct {
	D       *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
	Parts   []int                `json:"-" yaml:"-" xml:"-"`
	Skinned bool                 `json:"-" yaml:"-" xml:"-"`
}

func FbxGroups(b *scenemodel.Built) []FbxGroup {
	var out []FbxGroup
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		rigid := FbxGroup{D: d}
		skinned := FbxGroup{D: d, Skinned: true}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) < 3 {
				continue
			}
			if scenecore2.PartSkinned(d, p) && scenecore2.SkinLengthsMatch(p) {
				skinned.Parts = append(skinned.Parts, pi)
			} else {
				rigid.Parts = append(rigid.Parts, pi)
			}
		}
		if len(rigid.Parts) > 0 {
			out = append(out, rigid)
		}
		if len(skinned.Parts) > 0 {
			out = append(out, skinned)
		}
	}
	return out
}

// fbxPolygons returns the polygons of m as vertex index lists: the first quads triangle pairs as quads, as EncodeOBJ writes them, then the remaining triangles; polygons naming a vertex past the mesh are dropped.
func FbxPolygons(m render3d.Mesh, quads int) [][]int {
	indexed := len(m.Indices) >= 3
	triCount := len(m.Positions) / 3
	if indexed {
		triCount = len(m.Indices) / 3
	}
	corner := func(ti, k int) int {
		if indexed {
			return int(m.Indices[ti*3+k])
		}
		return ti*3 + k
	}
	n := len(m.Positions)
	inRange := func(q []int) bool { return !slices.ContainsFunc(q, func(i int) bool { return i >= n }) }
	quads = min(quads, triCount/2)
	var out [][]int
	for qi := range quads {
		t0, t1 := 2*qi, 2*qi+1
		if q := []int{corner(t0, 0), corner(t1, 2), corner(t0, 1), corner(t0, 2)}; inRange(q) {
			out = append(out, q)
		}
	}
	for ti := 2 * quads; ti < triCount; ti++ {
		if t := []int{corner(ti, 0), corner(ti, 1), corner(ti, 2)}; inRange(t) {
			out = append(out, t)
		}
	}
	return out
}

func (g FbxGroup) Triangles(quads map[*scenemodel.Part]int) int {
	n := 0
	for _, pi := range g.Parts {
		for _, poly := range FbxPolygons(g.D.Parts[pi].Mesh, quads[&g.D.Parts[pi]]) {
			n += len(poly) - 2
		}
	}
	return n
}

type FbxMaterial struct {
	Id   int64  `json:"-" yaml:"-" xml:"-"`
	Name string `json:"-" yaml:"-" xml:"-"`
}

// fbxPartColors returns the linear vertex colours of p, nil when it has none.
func FbxPartColors(p *scenemodel.Part) []math3d.Vec4 {
	if len(p.VertexColors) == len(p.Mesh.Positions) {
		return p.VertexColors
	}
	if len(p.Mesh.LinearColors) == len(p.Mesh.Positions) {
		return p.Mesh.LinearColors
	}
	return nil
}

// fbxSRGB encodes a linear colour channel, clamped to [0, 1], as the sRGB FBX vertex colours are read as.
func FbxSRGB(c float32) float64 {
	return scenecore1.InternalLinearToSRGB(math.Max(0, math.Min(1, float64(c))))
}

// fbxFileName makes s safe as part of a file name: letters, digits, dots, dashes and underscores, anything else an underscore.
func FbxFileName(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '-' || r == '_') {
			return r
		}
		return '_'
	}, s)
}

// FBXFrameRate is the frame rate an .fbx of anims is written at: that of the first clip's keys, rounded to whole frames per second, 0 without one.
func FBXFrameRate(anims []scenemodel.GLBAnimation) float64 { return FbxFrameRate(anims) }

func FbxFrameRate(anims []scenemodel.GLBAnimation) float64 {
	for _, a := range anims {
		if len(a.Times) >= 2 {
			if dt := float64(a.Times[1]) - float64(a.Times[0]); dt > 0 {
				return math.Round(1 / dt)
			}
		}
	}
	return 0
}

// fbxTime converts t seconds to FBX time, landing on the exact frame time of fps when t is within a thousandth of a frame of one, so float32 key times keep an even spacing.
func FbxTime(t float32, fps float64) int64 {
	if fps > 0 {
		f := float64(t) * fps
		if r := math.Round(f); math.Abs(f-r) < 1e-3 {
			return int64(math.Round(r * scenefbx.FbxKTime / fps))
		}
	}
	return int64(math.Round(float64(t) * scenefbx.FbxKTime))
}

// fbxEuler returns q as FBX's default XYZ Euler angles in degrees, the rotation Rz·Ry·Rx that turns about X first.
func FbxEuler(q math3d.Quat) [3]float64 {
	x, y, z, w := float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)
	n := math.Sqrt(x*x + y*y + z*z + w*w)
	if n == 0 {
		return [3]float64{}
	}
	x, y, z, w = x/n, y/n, z/n, w/n
	// Row-major elements of the rotation matrix.
	r00 := 1 - 2*(y*y+z*z)
	r10 := 2 * (x*y + w*z)
	r20 := 2 * (x*z - w*y)
	r21 := 2 * (y*z + w*x)
	r22 := 1 - 2*(x*x+y*y)
	r11 := 1 - 2*(x*x+z*z)
	r12 := 2 * (y*z - w*x)
	var ex, ey, ez float64
	ey = math.Asin(math.Max(-1, math.Min(1, -r20)))
	if math.Hypot(r21, r22) > 1e-9 {
		ex = math.Atan2(r21, r22)
		ez = math.Atan2(r10, r00)
	} else {
		ex = math.Atan2(-r12, r11)
	}
	deg := 180 / math.Pi
	return [3]float64{cleanAngle(ex * deg), cleanAngle(ey * deg), cleanAngle(ez * deg)}
}

func cleanAngle(a float64) float64 {
	if a == 0 {
		return 0
	}
	return a
}

// FbxEulerCompatible returns the XYZ Euler angles in degrees that name the same rotation as e and lie nearest prev, the previous key's angles, so a curve of keys does not jump by a turn or flip between the two angle sets of one rotation. Every rotation has two such sets, (x, y, z) and (x+180, 180-y, z+180), each also valid with any whole turn added to an axis; the result is the candidate, unwrapped axis by axis to within half a turn of prev, whose summed absolute difference from prev is least, as Blender's compatible Euler conversion picks (observed through mathutils' Quaternion.to_euler with a compatible Euler).
func FbxEulerCompatible(e, prev [3]float64) [3]float64 {
	best, bestDist := e, math.Inf(1)
	for _, c := range [2][3]float64{e, {e[0] + 180, 180 - e[1], e[2] + 180}} {
		dist := 0.0
		for i := range c {
			c[i] += 360 * math.Round((prev[i]-c[i])/360)
			dist += math.Abs(c[i] - prev[i])
		}
		if dist < bestDist {
			best, bestDist = c, dist
		}
	}
	return best
}
