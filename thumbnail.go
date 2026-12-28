package meshglance

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strings"
)

// kindOf finds out what a file is. Its contents count more than its name.
func kindOf(data []byte, extension string) string {
	start := data
	if len(start) > 4096 {
		start = start[:4096]
	}
	lower := bytes.ToLower(start)
	extension = strings.ToLower(strings.TrimPrefix(extension, "."))
	switch {
	case bytes.HasPrefix(start, []byte("PK\x03\x04")):
		return "3mf"
	case bytes.HasPrefix(start, []byte("GCDE")):
		return "bgcode"
	case extension == "stl" || extension == "obj" || extension == "3mf":
		return extension
	case extension == "gcode" || extension == "gco" || extension == "g" || bytes.Contains(start, []byte("; thumbnail")) || bytes.HasPrefix(start, []byte("; ")):
		return "gcode"
	case bytes.HasPrefix(bytes.TrimSpace(lower), []byte("solid")) || isBinarySTL(data):
		return "stl"
	case bytes.HasPrefix(lower, []byte("v ")) || bytes.Contains(lower, []byte("\nv ")):
		return "obj"
	}
	return ""
}

// GcodeHeader is how much of a G-code file is enough to find its pictures.
const GcodeHeader = 16 << 20

// Thumbnail makes a picture of a file. If embedded is true, a picture that a slicer
// has put into the file is used. The extension helps to recognize the file.
func Thumbnail(data []byte, extension string, o Options, embedded bool) (picture *image.NRGBA, err error) {
	if o.Width < 1 || o.Height < 1 || o.Width > 1<<14 || o.Height > 1<<14 {
		return nil, fmt.Errorf("cannot make a picture of %d x %d pixels", o.Width, o.Height)
	}
	defer func() { // a broken file must not end the program that uses this package
		if r := recover(); r != nil {
			picture, err = nil, fmt.Errorf("cannot read this file: %v", r)
		}
	}()
	var m *Mesh
	kind := kindOf(data, extension)
	switch kind {
	case "stl":
		m, err = readSTL(data)
	case "obj":
		m, err = readOBJ(data)
	case "3mf":
		f, err := open3MF(data)
		if err != nil {
			return nil, err
		}
		if embedded {
			if picture := best(f.pictures(), o); picture != nil {
				return picture, nil
			}
		}
		if m, err = f.mesh(); err == nil && len(m.Triangles) == 0 {
			// a sliced file: there is nothing but the picture
			if picture := best(f.pictures(), o); picture != nil {
				return picture, nil
			}
		}
		if err != nil {
			return nil, err
		}
	case "gcode", "bgcode":
		pictures := gcodePictures(data)
		if kind == "bgcode" {
			pictures = binaryGcodePictures(data)
		}
		if picture := best(pictures, o); picture != nil {
			return picture, nil
		}
		return nil, errors.New("the slicer has not put a picture into this G-code")
	default:
		return nil, errors.New("this is not an STL, OBJ, 3MF or G-code file")
	}
	if err != nil {
		return nil, err
	}
	if o.Up == 'y' || o.Up == 0 && kind == "obj" { // Blender and most others write OBJ files like that
		m.raise()
	}
	return Render(m, o)
}

// best returns the picture that is large enough, or the largest one, in the size
// that is wanted.
func best(pictures [][]byte, o Options) *image.NRGBA {
	var found image.Image
	for _, data := range pictures {
		var picture image.Image
		var err error
		if bytes.HasPrefix(data, []byte("qoif")) {
			picture, err = decodeQOI(data)
		} else {
			var config image.Config
			if config, _, err = image.DecodeConfig(bytes.NewReader(data)); err != nil || config.Width > 1<<12 || config.Height > 1<<12 {
				continue
			}
			picture, _, err = image.Decode(bytes.NewReader(data))
		}
		if err == nil && picture.Bounds().Dx() > 0 && !isBlank(picture) && (found == nil || picture.Bounds().Dx() > found.Bounds().Dx()) {
			found = picture
		}
	}
	if found == nil {
		return nil
	}
	return fit(found, o)
}

func isBlank(p image.Image) bool {
	b := p.Bounds()
	first := p.At(b.Min.X, b.Min.Y)
	r, g, bl, a := first.RGBA()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if r2, g2, b2, a2 := p.At(x, y).RGBA(); r2 != r || g2 != g || b2 != bl || a2 != a {
				return false
			}
		}
	}
	return true
}

// fit scales a picture so that it just fits, and puts it in the middle.
func fit(source image.Image, o Options) *image.NRGBA {
	b := source.Bounds()
	pixels := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy())) // premultiplied, so that they can be added
	draw.Draw(pixels, pixels.Bounds(), source, b.Min, draw.Src)
	scale := min32(float32(o.Width)/float32(b.Dx()), float32(o.Height)/float32(b.Dy()))
	w, h := int(float32(b.Dx())*scale+0.5), int(float32(b.Dy())*scale+0.5)
	left, top := (o.Width-w)/2, (o.Height-h)/2
	result := image.NewNRGBA(image.Rect(0, 0, o.Width, o.Height))
	background := rgb(o.Background)
	for y := 0; y < o.Height; y++ {
		for x := 0; x < o.Width; x++ {
			var c [4]float32
			if x >= left && x < left+w && y >= top && y < top+h {
				c = area(pixels, float32(x-left)/scale, float32(y-top)/scale, 1/scale)
			}
			// what is behind it
			clear := (1 - c[3]) * float32(o.Background.A) / 255
			alpha := c[3] + clear
			if alpha <= 0 {
				continue
			}
			for k := 0; k < 3; k++ {
				c[k] = (c[k] + background[k]*clear) / alpha * 255
			}
			result.SetNRGBA(x, y, color.NRGBA{uint8(c[0] + 0.5), uint8(c[1] + 0.5), uint8(c[2] + 0.5), uint8(alpha*255 + 0.5)})
		}
	}
	return result
}

// area returns the average color of a square of a picture.
func area(p *image.RGBA, x, y, size float32) (sum [4]float32) {
	if size < 1 { // larger than the original: mix the closest pixels
		x, y, size = x+size/2-0.5, y+size/2-0.5, 1
	}
	var total float32
	b := p.Bounds()
	for py := floor(y); float32(py) < y+size; py++ {
		height := min32(float32(py+1), y+size) - max32(float32(py), y)
		for px := floor(x); float32(px) < x+size; px++ {
			part := height * (min32(float32(px+1), x+size) - max32(float32(px), x))
			if px < 0 || py < 0 || px >= b.Dx() || py >= b.Dy() || part <= 0 {
				continue
			}
			i := p.PixOffset(px, py)
			for k := range sum {
				sum[k] += part * float32(p.Pix[i+k])
			}
			total += part
		}
	}
	if total > 0 {
		for k := range sum {
			sum[k] /= total * 255
		}
	}
	return sum
}

func floor(f float32) int {
	i := int(f)
	if float32(i) > f {
		i--
	}
	return i
}
