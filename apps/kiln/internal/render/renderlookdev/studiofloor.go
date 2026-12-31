package renderlookdev

import (
	"image"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// studioFloorShadow is the share of its light the studio floor loses where neither the lamp nor the room reaches it.
	studioFloorShadow = 0.95
	// studioFloorLamp is the lamp's share of the light on the floor; the rest comes from the room.
	studioFloorLamp = 0.55
	// The backdrop is lit from its middle, where it is a little brighter than its colour, and falls off to the corners.
	studioPoolCentre, studioPoolCorner = 1.05, 0.72
	// studioKeySlope is the least height of the key light over its distance along the ground.
	studioKeySlope = 1.4
	// studioRoomLeads is the strength from which the studio's softbox room gives a model more light than the key lamp does, and studioRoomTurn how far round from the lamp its ceiling light then stands: behind the model as a camera in front sees it, so that the shadow falls toward the camera.
	studioRoomLeads = 0.25
	studioRoomTurn  = 150 * math.Pi / 180
)

// StudioFloorOptions describes the picture ApplyStudioFloor completes.
type StudioFloorOptions struct {
	// Backdrop is the colour of the seamless paper the model stands on.
	Backdrop core.Color
	// FullW and FullH are the size of the whole frame, and Region the part of it that dst shows, empty for all of it.
	FullW, FullH int
	Region       image.Rectangle
}

// StudioKeyDir points from a scene under kiln's studio lights to the one whose shadow its floor shows: the ceiling light of the softbox room, or the key lamp of a rig that has little of the room. A low light is raised, as its shadow would run out of the picture.
func StudioKeyDir(b *scenemodel.Built) math3d.Vec3 {
	wb, _ := b.WorldBounds()
	d := shadowCatcherKeyDir(b, wb.Center())
	if e := &b.Environment; e.IBLPrefilter != nil && e.IBLIntensity > studioRoomLeads {
		d = math3d.QuatFromEuler(0, studioRoomTurn, 0).RotateVec3(d)
	}
	d.Y = max(d.Y, studioKeySlope*float32(math.Hypot(float64(d.X), float64(d.Z))))
	return d.Norm()
}

// LinearColor is c in linear light.
func LinearColor(c core.Color) math3d.Vec3 {
	rgba := rendercore.Rgba8(c)
	linear := func(v uint8) float32 { return float32(srgbToLinear(float64(v) / 0xff)) }
	return math3d.Vec3{X: linear(rgba.R), Y: linear(rgba.G), Z: linear(rgba.B)}
}

// ApplyStudioFloor lays a sheet of seamless paper behind and under what dst (*image.RGBA or *image.RGBA64, premultiplied) shows of the scene through cam, with the shadow the scene leaves on it. The paper has no horizon; shadow says where it lies, and a camera below it sees only the backdrop.
func ApplyStudioFloor(dst image.Image, cam *scene3d.Camera, shadow *GroundShadow, o StudioFloorOptions) {
	im8, _ := dst.(*image.RGBA)
	im16, _ := dst.(*image.RGBA64)
	if im8 == nil && im16 == nil || cam == nil {
		return
	}
	region := o.Region
	if region.Empty() {
		region = image.Rect(0, 0, o.FullW, o.FullH)
	}
	invVP, seen := cam.ViewProj().Inverse()
	seen = seen && shadow != nil
	pc := LinearColor(o.Backdrop)
	paper := [3]float64{float64(pc.X), float64(pc.Y), float64(pc.Z)}
	bounds := dst.Bounds()
	w := bounds.Dx()
	spreadRows(bounds.Dy(), func(y int) {
		fy := (float64(region.Min.Y+y)+0.5)/float64(o.FullH)*2 - 1
		for x := range w {
			var a float64
			var off int
			if im8 != nil {
				off = im8.PixOffset(bounds.Min.X+x, bounds.Min.Y+y)
				a = float64(im8.Pix[off+3]) / 0xff
			} else {
				off = im16.PixOffset(bounds.Min.X+x, bounds.Min.Y+y)
				a = float64(uint16(im16.Pix[off+6])<<8|uint16(im16.Pix[off+7])) / 0xffff
			}
			if a >= 1 {
				continue
			}
			fx := (float64(region.Min.X+x)+0.5)/float64(o.FullW)*2 - 1
			t := min((fx*fx+fy*fy)/2, 1)
			light := studioPoolCentre + (studioPoolCorner-studioPoolCentre)*t*(2-t)
			if seen {
				orig, dir, ok := unprojectPixelRay(invVP, float32(fx), float32(-fy))
				if ok && dir.Y < 0 && orig.Y > shadow.Y {
					hit := orig.Add(dir.Scale((shadow.Y - orig.Y) / dir.Y))
					lamp, room := shadow.At(hit.X, hit.Z)
					light *= 1 - studioFloorShadow*(studioFloorLamp*float64(lamp)+(1-studioFloorLamp)*float64(room))
				}
			}
			for c := range 3 {
				v := linearToSRGB(paper[c]*light) * (1 - a)
				if im8 != nil {
					im8.Pix[off+c] = ClampByte(float64(im8.Pix[off+c]) + v*0xff)
				} else {
					u := clampUint16(float64(uint16(im16.Pix[off+2*c])<<8|uint16(im16.Pix[off+2*c+1])) + v*0xffff)
					im16.Pix[off+2*c], im16.Pix[off+2*c+1] = uint8(u>>8), uint8(u)
				}
			}
			if im8 != nil {
				im8.Pix[off+3] = 0xff
			} else {
				im16.Pix[off+6], im16.Pix[off+7] = 0xff, 0xff
			}
		}
	})
}

func srgbToLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func linearToSRGB(v float64) float64 {
	v = min(max(v, 0), 1)
	if v <= 0.0031308 {
		return v * 12.92
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}
