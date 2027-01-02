package scenecore6

import (
	"runtime"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// PosedParts holds the world positions of the vertices of each part of the drawables that were shown when PoseParts filled it, for those who look at one pose several times. They go for the pose, the parts and the morph weights of that time. A nil PosedParts measures a part whenever it is asked for.
type PosedParts map[*scenemodel.Drawable][][]math3d.Vec3

// PoseParts measures every part of b's visible drawables in their present pose.
func PoseParts(b *scenemodel.Built) PosedParts {
	shown := PosedParts{}
	var ds []*scenemodel.Drawable
	for _, d := range b.Drawables {
		if d != nil && d.LODLevel() == 0 && d.Node != nil && scenecore4.NodeChainVisible(d.Node) && shown[d] == nil {
			shown[d] = make([][]math3d.Vec3, len(d.Parts))
			ds = append(ds, d)
		}
	}
	EachPosedPart(ds, func(k, pi int, joints []math3d.Mat4) {
		shown[ds[k]][pi] = PartWorldPositions(ds[k], pi, &joints)
	})
	return shown
}

// Of returns what PartWorldPositions does for part pi of d.
func (p PosedParts) Of(d *scenemodel.Drawable, pi int, jm *[]math3d.Mat4) []math3d.Vec3 {
	if parts := p[d]; pi < len(parts) {
		return parts[pi]
	}
	return PartWorldPositions(d, pi, jm)
}

// EachPosedPart calls do for every part pi of every ds[k], on all cores, to read its present pose: its PosedMesh, or its PartWorldPositions with joints, which are those of its skin and nil without one. do must write nothing another call reads.
func EachPosedPart(ds []*scenemodel.Drawable, do func(k, pi int, joints []math3d.Mat4)) {
	type job struct {
		k, pi  int
		joints []math3d.Mat4
	}
	var jobs []job
	for k, d := range ds {
		// A node works out its matrix when it is first asked for it in a pose. After this every node that the parts ask has done so, and they only read.
		d.Node.WorldMatrix()
		var joints []math3d.Mat4
		if d.Skin != nil {
			joints = d.Skin.JointMatrices(nil, nil)
		}
		for pi := range d.Parts {
			jobs = append(jobs, job{k, pi, joints})
		}
	}
	room := make(chan struct{}, runtime.GOMAXPROCS(0))
	var wg sync.WaitGroup
	for _, j := range jobs {
		room <- struct{}{}
		wg.Go(func() {
			do(j.k, j.pi, j.joints)
			<-room
		})
	}
	wg.Wait()
}
