// Package meshglance draws pictures of 3D models without a GPU.
package meshglance

import (
	"errors"
	"math"
)

type vec [3]float32

func (a vec) sub(b vec) vec       { return vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a vec) add(b vec) vec       { return vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a vec) scale(f float32) vec { return vec{a[0] * f, a[1] * f, a[2] * f} }
func (a vec) dot(b vec) float32   { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a vec) cross(b vec) vec {
	return vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func (a vec) unit() vec {
	n := float32(math.Sqrt(float64(a.dot(a))))
	if n == 0 {
		return vec{}
	}
	return a.scale(1 / n)
}

// isFinite is false for infinity and for what is not a number. (x-x == 0 would not do: on
// ARM and others, a multiplication and a subtraction can be one step, without rounding.)
func isFinite(x float32) bool { return x >= -math.MaxFloat32 && x <= math.MaxFloat32 }

func (a vec) finite() bool {
	for _, x := range a {
		if !isFinite(x) {
			return false
		}
	}
	return true
}

// A Triangle of a model. Color is 0 for the color of the material, or 0xff000000
// and the red, green and blue of the triangle.
type Triangle struct {
	corner [3]vec
	Color  uint32
}

// A Mesh is a model to draw.
type Mesh struct {
	Triangles []Triangle
}

var errEmpty = errors.New("there is nothing to draw in this file")

func (m *Mesh) add(a, b, c vec, color uint32) {
	if a.finite() && b.finite() && c.finite() {
		m.Triangles = append(m.Triangles, Triangle{[3]vec{a, b, c}, color})
	}
}

// raise turns a model whose y axis points up, so that its z axis does.
func (m *Mesh) raise() {
	for i := range m.Triangles {
		for k, p := range &m.Triangles[i].corner {
			m.Triangles[i].corner[k] = vec{p[0], -p[2], p[1]}
		}
	}
}

// bounds returns the corners of the box around the model.
func (m *Mesh) bounds() (low, high vec) {
	low, high = m.Triangles[0].corner[0], m.Triangles[0].corner[0]
	for i := range m.Triangles {
		for _, p := range &m.Triangles[i].corner {
			for k := 0; k < 3; k++ {
				if p[k] < low[k] {
					low[k] = p[k]
				}
				if p[k] > high[k] {
					high[k] = p[k]
				}
			}
		}
	}
	return low, high
}
