package meshglance

import (
	"image"
	"image/color"
	"math"
)

// Options say how a model is drawn.
type Options struct {
	Width, Height              int
	Ambient, Diffuse, Specular color.NRGBA // the material
	Background                 color.NRGBA
	Camera                     [3]float64 // the direction the model is seen from
	Up                         byte       // 'y' or 'z', or 0 for what is usual for the file format
	Antialias                  bool
}

// DefaultOptions are those of the original stl-thumb: a blue model on a
// transparent background.
func DefaultOptions() Options {
	return Options{
		Width: 1024, Height: 768,
		Ambient:    color.NRGBA{0, 33, 66, 255},
		Diffuse:    color.NRGBA{97, 161, 255, 255},
		Specular:   color.NRGBA{255, 255, 255, 255},
		Background: color.NRGBA{255, 255, 255, 0},
		Camera:     [3]float64{2, -4, 2},
		Antialias:  true,
	}
}

const (
	fieldOfView = 30 // degrees
	margin      = 0.04
)

// light is where the light comes from, seen from the camera.
var light = vec{-1.1, 0.4, 1}.unit()

// A sample is the part of the model that is visible at one point of the picture.
type sample struct {
	nearness float32 // 1 / distance, 0 for the background
	triangle int32
}

// Render draws the model. It fills the picture, whatever its size and place are.
func Render(m *Mesh, o Options) (*image.NRGBA, error) {
	if len(m.Triangles) == 0 {
		return nil, errEmpty
	}
	n := 1 // samples per pixel, in each direction
	if o.Antialias {
		if n = 3; o.Width*o.Height > 1<<20 {
			n = 2
		}
	}
	w, h := o.Width*n, o.Height*n

	// The camera looks at the center from far enough away.
	low, high := m.bounds()
	center := low.add(high.sub(low).scale(0.5))
	size := high.sub(low)
	radius := float32(math.Sqrt(float64(size.dot(size)))) / 2
	if radius == 0 {
		return nil, errEmpty
	}
	back := vec{float32(o.Camera[0]), float32(o.Camera[1]), float32(o.Camera[2])}.unit()
	up := vec{0, 0, 1}
	if back[0] == 0 && back[1] == 0 {
		up = vec{0, 1, 0}
	}
	right := up.cross(back).unit()
	up = back.cross(right)
	distance := float32(1.02 / math.Sin(fieldOfView*math.Pi/360))
	view := func(t *Triangle) (seen [3]vec) {
		for k, p := range &t.corner {
			p = p.sub(center).scale(1 / radius)
			seen[k] = vec{p.dot(right), p.dot(up), distance - p.dot(back)}
		}
		return seen
	}

	// The picture shows just the part that the model covers.
	minX, maxX, minY, maxY := float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.Inf(1)), float32(math.Inf(-1))
	for i := range m.Triangles {
		for _, p := range view(&m.Triangles[i]) {
			x, y := p[0]/p[2], p[1]/p[2]
			minX, maxX = min32(minX, x), max32(maxX, x)
			minY, maxY = min32(minY, y), max32(maxY, y)
		}
	}
	zoom := min32(float32(w)/(maxX-minX), float32(h)/(maxY-minY)) * (1 - 2*margin)
	if !isFinite(zoom) { // a model without any extent in the picture
		return nil, errEmpty
	}
	midX := float32(w)/2 - zoom*(minX+maxX)/2
	midY := float32(h)/2 + zoom*(minY+maxY)/2

	samples := make([]sample, w*h)
	for i := range m.Triangles {
		cover(samples, w, h, view(&m.Triangles[i]), int32(i), zoom, midX, midY)
	}

	// What a point of the model looks like. The normal is kept, as the next point is
	// mostly on the same triangle.
	ambient, diffuse, specular := rgb(o.Ambient), rgb(o.Diffuse), rgb(o.Specular)
	last, normal, base := int32(-1), vec{}, vec{}
	shade := func(s sample, x, y float32) vec {
		depth := 1 / s.nearness
		eye := vec{(midX - x) * depth / zoom, (y - midY) * depth / zoom, depth}.unit()
		if s.triangle != last {
			last = s.triangle
			t := &m.Triangles[last]
			normal = normalOf(view(t))
			if normal.dot(eye) < 0 { // turned inside out
				normal = normal.scale(-1)
			}
			lit := max32(normal.dot(light), 0)
			if base = ambient.add(diffuse.scale(lit)); t.Color != 0 {
				base = vec{float32(t.Color >> 16 & 255), float32(t.Color >> 8 & 255), float32(t.Color & 255)}.scale((0.3 + 0.75*lit) / 255)
			}
		}
		shine := max32(normal.dot(light.add(eye).unit()), 0)
		shine *= shine
		shine *= shine
		shine *= shine
		shine *= shine // to the power of 16
		c := base.add(specular.scale(shine))
		return vec{min32(c[0], 1), min32(c[1], 1), min32(c[2], 1)}
	}

	// Mix the samples of each pixel.
	picture := image.NewNRGBA(image.Rect(0, 0, o.Width, o.Height))
	background, clear := rgb(o.Background), float32(o.Background.A)/255
	for y := 0; y < o.Height; y++ {
		for x := 0; x < o.Width; x++ {
			corner := y*n*w + x*n
			var sum vec
			var alpha float32 // of all samples
			if s := samples[corner]; uniform(samples[corner:], w, n) {
				if s.nearness == 0 {
					sum, alpha = background.scale(clear), clear
				} else {
					s = samples[corner+n/2*w+n/2]
					sum, alpha = shade(s, float32(x*n+n/2)+0.5, float32(y*n+n/2)+0.5), 1
				}
			} else {
				part := 1 / float32(n*n)
				for i := 0; i < n*n; i++ {
					sx, sy := i%n, i/n
					if s := samples[corner+sy*w+sx]; s.nearness == 0 {
						sum, alpha = sum.add(background.scale(clear*part)), alpha+clear*part
					} else {
						sum, alpha = sum.add(shade(s, float32(x*n+sx)+0.5, float32(y*n+sy)+0.5).scale(part)), alpha+part
					}
				}
			}
			if alpha > 0 {
				c := sum.scale(255 / alpha)
				picture.SetNRGBA(x, y, color.NRGBA{uint8(c[0] + 0.5), uint8(c[1] + 0.5), uint8(c[2] + 0.5), uint8(min32(alpha, 1)*255 + 0.5)})
			}
		}
	}
	return picture, nil
}

// uniform tells whether all samples of a pixel show the same triangle, or none.
func uniform(samples []sample, w, n int) bool {
	first := samples[0]
	for y := 0; y < n; y++ {
		for _, s := range samples[y*w : y*w+n] {
			if s.triangle != first.triangle || (s.nearness == 0) != (first.nearness == 0) {
				return false
			}
		}
	}
	return true
}

// normalOf returns the direction a triangle faces. The z axis points away from the
// camera here, but towards it for the light.
func normalOf(corner [3]vec) vec {
	n := corner[1].sub(corner[0]).cross(corner[2].sub(corner[0]))
	return vec{-n[0], -n[1], n[2]}.unit()
}

// cover puts a triangle into the samples it covers, unless something is in front of it.
func cover(samples []sample, w, h int, corner [3]vec, index int32, zoom, midX, midY float32) {
	var x, y, near [3]float64
	for k, p := range &corner {
		if p[2] <= 0 {
			return
		}
		x[k] = float64(midX + zoom*p[0]/p[2])
		y[k] = float64(midY - zoom*p[1]/p[2])
		near[k] = float64(1 / p[2])
	}
	left := clamp(math.Ceil(min3(x)-0.5), w)
	right := clamp(math.Floor(max3(x)-0.5)+1, w)
	top := clamp(math.Ceil(min3(y)-0.5), h)
	bottom := clamp(math.Floor(max3(y)-0.5)+1, h)
	area := (x[1]-x[0])*(y[2]-y[0]) - (x[2]-x[0])*(y[1]-y[0])
	if left >= right || top >= bottom || area == 0 { // small ones are often between the samples
		return
	}

	// How much each corner counts at a point changes evenly with x and y, and so
	// does 1/distance.
	var stepX, stepY, start [3]float64
	for k := 0; k < 3; k++ {
		i, j := (k+1)%3, (k+2)%3
		stepX[k] = (y[i] - y[j]) / area
		stepY[k] = (x[j] - x[i]) / area
		start[k] = (x[i]*y[j] - x[j]*y[i]) / area
	}
	for row := top; row < bottom; row++ {
		py := float64(row) + 0.5
		px := float64(left) + 0.5
		a := start[0] + stepX[0]*px + stepY[0]*py
		b := start[1] + stepX[1]*px + stepY[1]*py
		c := start[2] + stepX[2]*px + stepY[2]*py
		line := samples[row*w : row*w+w]
		for col := left; col < right; col++ {
			if a >= -1e-9 && b >= -1e-9 && c >= -1e-9 {
				if n := float32(a*near[0] + b*near[1] + c*near[2]); n > line[col].nearness {
					line[col] = sample{n, index}
				}
			}
			a += stepX[0]
			b += stepX[1]
			c += stepX[2]
		}
	}
}

func rgb(c color.NRGBA) vec { return vec{float32(c.R), float32(c.G), float32(c.B)}.scale(1. / 255) }

func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func min3(v [3]float64) float64 {
	a := v[0]
	if v[1] < a {
		a = v[1]
	}
	if v[2] < a {
		a = v[2]
	}
	return a
}

func max3(v [3]float64) float64 { return -min3([3]float64{-v[0], -v[1], -v[2]}) }

func clamp(f float64, high int) int {
	if !(f > 0) {
		return 0
	}
	if f > float64(high) {
		return high
	}
	return int(f)
}
