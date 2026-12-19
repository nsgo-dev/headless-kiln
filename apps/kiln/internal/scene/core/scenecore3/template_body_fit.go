package scenecore3

// The raster's labels: nothing, what hides the skin, the template body, and the model's own skin.
const (
	RasterNone uint8 = iota
	RasterCover
	RasterBody
	RasterSkin
)

// viewFrame maps a view of the concept to the model's world: pixel (u, v) of the image is world X = TX ± S·u, Y = TY - S·v, + for the front view and - for the back, which sees the character's left on the image's left.
type ViewFrame struct {
	S, TX, TY float64
	Back      bool
}

// pixel is where world point p lands in the view, in pixels of the image at factor f (f image pixels to one).
func (fr ViewFrame) Pixel(p [3]float64, f float64) (u, v, depth float64) {
	u = (p[0] - fr.TX) / fr.S
	depth = p[2]
	if fr.Back {
		u, depth = -u, -p[2]
	}
	return u / f, (fr.TY - p[1]) / fr.S / f, depth
}

// world is the world X and Y of image pixel (u, v) at factor f.
func (fr ViewFrame) World(u, v, f float64) (x, y float64) {
	x = u * f * fr.S
	if fr.Back {
		x = -x
	}
	return fr.TX + x, fr.TY - v*f*fr.S
}
