package scenelay

// Rise is how high p lies over the solid c covers, in metres, negative inside that.
func (c *Coat) Rise(p Vec) float64 { return c.height(p) }
