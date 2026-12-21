package sceneassembly

import (
	"errors"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// NewHighPolyBVH builds the BVH kiln bakemaps casts its cage rays against, over the visible triangles of high in world space at rest, so other commands project onto a high-poly surface exactly as the bake does. It fails when high draws no triangle.
func NewHighPolyBVH(high *scenemodel.Built) (*BakeBVH, error) {
	bvh := buildHighPolyBVH(high, BakeIDMaterial)
	if len(bvh.Tris) == 0 {
		return nil, errors.New("high-poly scene has no visible triangles")
	}
	return bvh, nil
}

// ProjectCage finds the high-poly point kiln bakemaps samples for the low-poly point posW whose smoothed outward direction is the unit vector dir: the cage ray starts cageOffset out along dir and travels inward up to maxRayDist past posW, taking the first front-facing hit, else any hit, else the closest high-poly point to posW. It reports whether the ray hit, and false for ok only when the BVH is empty.
func (b *BakeBVH) ProjectCage(posW, dir [3]float64, cageOffset, maxRayDist float64) (pos [3]float64, rayHit, ok bool) {
	rayOrig, rayDir, outwardDir, _, tMax := cageRayForSample(nil, 0, [3]int{}, [3]float64{}, posW, dir, cageOffset, maxRayDist, true)
	hit, rayHit, ok := b.projectCageRay(rayOrig, rayDir, outwardDir, tMax, posW)
	return hit.Pos, rayHit, ok
}

// ClosestPoint returns the high-poly point nearest p and its distance, and false when the BVH is empty.
func (b *BakeBVH) ClosestPoint(p [3]float64) ([3]float64, float64, bool) {
	hit, ok := b.closestPoint(p)
	return hit.Pos, hit.T, ok
}

// projectCageRay casts one cage ray for the low-poly point posW: the first hit on a triangle facing outwardDir along rayOrig + t*rayDir within tMax, any hit when none faces it, and the closest high-poly point to posW when the ray misses, which rayHit reports. ok is false only when nothing was found at all.
func (b *BakeBVH) projectCageRay(rayOrig, rayDir, outwardDir [3]float64, tMax float64, posW [3]float64) (hit scenecore1.BakeHit, rayHit, ok bool) {
	hit, ok = b.intersectRay(rayOrig, rayDir, 0, tMax, true, outwardDir)
	if !ok {
		hit, ok = b.intersectRay(rayOrig, rayDir, 0, tMax, false, outwardDir)
	}
	if ok {
		return hit, true, true
	}
	hit, ok = b.closestPoint(posW)
	return hit, false, ok
}
