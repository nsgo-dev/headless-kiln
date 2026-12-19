package tilemap3d

import (
	"bytes"
	"flag"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/tiles.png from tileArt")

// Tiles of testdata/tiles.png, an 8x2 sheet of 16-pixel tiles drawn by tileArt.
const (
	artGrass   = 0
	artDirt    = 1
	artStone   = 2
	artBrick   = 3
	artWater   = 4
	artPlanks  = 5
	artTuft    = 6
	artTorch   = 7
	artBush    = 8
	artArrow   = 9
	artHeight1 = 10
	artHeight2 = 11
	artSand    = 12
	artUnknown = 13
	artCorners = 14
	artCap     = 15
)

// Quadrant colours of artCorners: top left, top right, bottom left, bottom right.
var cornerColors = [4]color.NRGBA{{220, 40, 40, 255}, {40, 190, 60, 255}, {40, 80, 220, 255}, {240, 210, 40, 255}}

func hex(s string) color.NRGBA {
	var c [3]uint8
	for i := range 3 {
		v := 0
		for _, r := range s[1+2*i : 3+2*i] {
			v *= 16
			switch {
			case r >= '0' && r <= '9':
				v += int(r - '0')
			default:
				v += int(r-'a') + 10
			}
		}
		c[i] = uint8(v)
	}
	return color.NRGBA{c[0], c[1], c[2], 255}
}

// tileArt draws the test tileset: plain procedural pixel art, so the repository owns every pixel of it.
func tileArt() *image.NRGBA {
	const ts = 16
	img := image.NewNRGBA(image.Rect(0, 0, 8*ts, 2*ts))
	tile := func(id int, f func(x, y int) color.NRGBA) {
		ox, oy := id%8*ts, id/8*ts
		for y := range ts {
			for x := range ts {
				img.SetNRGBA(ox+x, oy+y, f(x, y))
			}
		}
	}
	none := color.NRGBA{}
	tile(artGrass, func(x, y int) color.NRGBA {
		switch {
		case (x*7+y*3)%11 == 0:
			return hex("#7bd055")
		case (x*5+y*11)%13 == 0:
			return hex("#3b7a2a")
		}
		return hex("#55a33c")
	})
	tile(artDirt, func(x, y int) color.NRGBA {
		edge := 3 + (x*3)%3
		switch {
		case y < edge:
			return hex("#55a33c")
		case (x*5+y*3)%7 == 0:
			return hex("#6b4224")
		}
		return hex("#8d5d34")
	})
	tile(artStone, func(x, y int) color.NRGBA {
		switch {
		case x%8 == 0 || y%8 == 0:
			return hex("#6a6a72")
		case x%8 == 1 && y%8 == 1:
			return hex("#b0b0b8")
		}
		return hex("#8e8e96")
	})
	tile(artBrick, func(x, y int) color.NRGBA {
		switch {
		case y%4 == 3, (x+(y/4%2)*4)%8 == 7:
			return hex("#d6c7ad")
		case (x+y)%5 == 0:
			return hex("#86402f")
		}
		return hex("#a34d3a")
	})
	tile(artWater, func(x, y int) color.NRGBA {
		if y%6 == 2 && (x+y)%4 < 2 {
			return hex("#9cc8ff")
		}
		return hex("#3a78cf")
	})
	tile(artPlanks, func(x, y int) color.NRGBA {
		switch {
		case y%5 == 4:
			return hex("#6e4520")
		case (x+y*3)%9 == 0:
			return hex("#c58c4c")
		}
		return hex("#a9733a")
	})
	tile(artTuft, func(x, y int) color.NRGBA {
		blades := map[int]int{2: 9, 4: 5, 6: 3, 8: 6, 9: 2, 11: 4, 13: 8}
		if top, ok := blades[x]; ok && y >= top {
			if y < top+2 {
				return hex("#9be36b")
			}
			return hex("#3f8f2e")
		}
		return none
	})
	tile(artTorch, func(x, y int) color.NRGBA {
		switch {
		case (x == 7 || x == 8) && y >= 7:
			return hex("#6b4224")
		case y >= 1 && y < 7 && (x-7)*(x-8) <= 2-(y-4)*(y-4)/3:
			if y < 4 {
				return hex("#ffe066")
			}
			return hex("#ff8a1f")
		}
		return none
	})
	tile(artBush, func(x, y int) color.NRGBA {
		dx, dy := x-8, y-9
		switch d := dx*dx + dy*dy; {
		case d <= 12 && dx < 0 && dy < 0:
			return hex("#62b844")
		case d <= 42:
			return hex("#2f7a2a")
		}
		return none
	})
	tile(artArrow, func(x, y int) color.NRGBA {
		ay := y - 8
		switch {
		case x >= 2 && x < 10 && ay >= -1 && ay <= 0:
			return hex("#4a2e14")
		case x >= 10 && x < 15 && ay*ay*4 <= (15-x)*(15-x)*2:
			return hex("#4a2e14")
		}
		return hex("#cdb58a")
	})
	tile(artHeight1, func(x, y int) color.NRGBA {
		if x >= 7 && x <= 8 && y >= 4 && y <= 11 {
			return hex("#e0e0e0")
		}
		return hex("#5a5a5a")
	})
	tile(artHeight2, func(x, y int) color.NRGBA {
		if (x == 5 || x == 10) && y >= 4 && y <= 11 {
			return hex("#e0e0e0")
		}
		return hex("#2e2e2e")
	})
	tile(artSand, func(x, y int) color.NRGBA {
		if (x*3+y*7)%10 == 0 {
			return hex("#b89a52")
		}
		return hex("#d9c27d")
	})
	tile(artUnknown, func(x, y int) color.NRGBA {
		if (x/4+y/4)%2 == 0 {
			return hex("#ff00ff")
		}
		return hex("#200020")
	})
	tile(artCorners, func(x, y int) color.NRGBA {
		return cornerColors[y/8*2+x/8]
	})
	tile(artCap, func(x, y int) color.NRGBA {
		switch {
		case x == 0 || y == 0:
			return hex("#d8d4ca")
		case x == 15 || y == 15:
			return hex("#8f8a7e")
		}
		return hex("#bab4a6")
	})
	return img
}

// TestTileArt holds testdata/tiles.png to tileArt; -update rewrites it.
func TestTileArt(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, tileArt()); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("testdata", "tiles.png")
	if *update {
		if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, b.Bytes()) {
		t.Fatal("testdata/tiles.png differs from tileArt; rerun with -update")
	}
}
