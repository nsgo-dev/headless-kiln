package blendconstraint

import (
	"errors"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/alembic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// xformCache is the transform a Transform Cache constraint streams: its matrices in Blender's frame, and each one's time in seconds, nil for one matrix.
type xformCache struct {
	mats  []blend.Mat4
	times []float64
}

// yUp turns Alembic's Y-up frame into Blender's Z-up one: x stays, y goes to z and z to -y.
var yUp = blend.Mat4{0: 1, 6: 1, 9: -1, 15: 1}

// readCache reads the transform at the object path of c's cache file: the Xform's matrix relative to its parent's in the archive, turned into Blender's Z-up frame and, for an Xform at the archive's top, scaled by the cache file's scale.
func (s *Stacks) readCache(c *Constraint) (*xformCache, error) {
	cf := c.Data.Get("cache_file")
	if !cf.Valid() {
		return nil, nil
	}
	path := cf.String("filepath")
	if !strings.HasSuffix(strings.ToLower(path), ".abc") {
		return nil, fmt.Errorf("the cache %s is not an Alembic archive; only Alembic caches are read", path)
	}
	if cf.Int("is_sequence") != 0 {
		return nil, errors.New("file sequence caches are not read")
	}
	data, err := s.sc.ReadFile(cf, path)
	if err != nil {
		return nil, fmt.Errorf("the cache %s cannot be read: %w", path, err)
	}
	info, err := alembic.Read(data)
	if err != nil {
		return nil, err
	}
	objPath := strings.Trim(c.Data.String("object_path"), "/")
	ob := info.Top.Find(objPath)
	if ob == nil || !strings.HasPrefix(ob.Meta["schema"], "AbcGeom_Xform_v") {
		return nil, fmt.Errorf("the cache %s has no transform %s", path, c.Data.String("object_path"))
	}
	ms, times, err := alembic.XformSamples(info, ob)
	if err != nil {
		return nil, err
	}
	pre := yUp
	if !strings.Contains(objPath, "/") {
		scale := cf.Float("scale")
		if scale == 0 {
			scale = 1
		}
		pre = blend.Mat4{0: scale, 5: scale, 10: scale, 15: 1}.Mul(yUp)
	}
	out := &xformCache{times: times}
	for _, m := range ms {
		out.mats = append(out.mats, pre.Mul(blend.Mat4(m)).Mul(invert(yUp)))
	}
	return out, nil
}

// at is the cached transform at time t in seconds: the first before the first sample, the last after the last, and between two samples their blend.
func (xc *xformCache) at(t float64) blend.Mat4 {
	n := len(xc.mats)
	if n == 1 || t <= xc.times[0] {
		return xc.mats[0]
	}
	if t >= xc.times[n-1] {
		return xc.mats[n-1]
	}
	i := 0
	for xc.times[i+1] <= t {
		i++
	}
	return interpolate(xc.mats[i], xc.mats[i+1], (t-xc.times[i])/(xc.times[i+1]-xc.times[i]))
}

// transformCache is the Transform Cache constraint: it replaces the owner's matrix with the cached transform at the scene's time (the frame less the cache file's frame offset, or the cache file's own frame when it overrides the scene's, over the frame rate), placed under the owner object's parent through its parent inverse, as Blender places an object's own transform; earlier constraints are lost. A bone takes it under its armature object's parent, so as its world matrix when the armature has none.
func transformCache(x *solveCtx) (blend.Mat4, bool) {
	xc := x.sv.s.caches[x.c]
	if xc == nil {
		return blend.Mat4{}, false
	}
	cf := x.c.Data.Get("cache_file")
	f := x.sv.frame - cf.Float("frame_offset")
	if cf.Int("override_frame") != 0 {
		f = cf.Float("frame")
	}
	fps := x.sv.s.sc.FPS
	if fps <= 0 {
		fps = 24
	}
	m := xc.at(f / fps)
	if o := x.owner.o; o.Parent != nil {
		m = x.sv.world(o.Parent).Mul(o.ParentInverse).Mul(m)
	}
	return m, true
}
