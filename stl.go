package meshglance

import (
	"bytes"
	"encoding/binary"
	"math"
	"strconv"
)

// readSTL reads a binary or a text file. Many programs begin a binary file with
// "solid", like a text file, or give a wrong number of triangles.
func readSTL(data []byte) (*Mesh, error) {
	if isBinarySTL(data) {
		return readBinarySTL(data), nil
	}
	return readTextSTL(data), nil
}

func isBinarySTL(data []byte) bool {
	if len(data) < 84+50 {
		return false
	}
	if int64(len(data)) == 84+50*int64(binary.LittleEndian.Uint32(data[80:])) {
		return true
	}
	start := data
	if len(start) > 4096 {
		start = start[:4096]
	}
	return bytes.IndexByte(start, 0) >= 0 // the two unused bytes of a triangle, for example
}

func readBinarySTL(data []byte) *Mesh {
	data = data[84:]
	n := len(data) / 50
	m := &Mesh{Triangles: make([]Triangle, 0, n)}
	for ; n > 0; n-- {
		var p [3]vec
		for k := 0; k < 9; k++ {
			p[k/3][k%3] = math.Float32frombits(binary.LittleEndian.Uint32(data[12+4*k:]))
		}
		m.add(p[0], p[1], p[2], 0)
		data = data[50:]
	}
	return m
}

// readTextSTL looks for the word "vertex" and takes the three numbers after it.
func readTextSTL(data []byte) *Mesh {
	m := &Mesh{}
	var corner [3]vec
	count := 0
	words := words{data}
	for {
		word := words.next()
		if word == nil {
			return m
		}
		switch {
		case bytes.EqualFold(word, []byte("facet")):
			count = 0
		case bytes.EqualFold(word, []byte("vertex")):
			p, ok := vec{}, true
			for k := range p {
				f, err := strconv.ParseFloat(string(words.next()), 32)
				p[k], ok = float32(f), ok && err == nil
			}
			if ok && count < 3 {
				corner[count] = p
				if count++; count == 3 {
					m.add(corner[0], corner[1], corner[2], 0)
				}
			}
		}
	}
}

// words splits text at spaces.
type words struct{ rest []byte }

func (w *words) next() []byte {
	i := 0
	for i < len(w.rest) && w.rest[i] <= ' ' {
		i++
	}
	j := i
	for j < len(w.rest) && w.rest[j] > ' ' {
		j++
	}
	word := w.rest[i:j]
	w.rest = w.rest[j:]
	if len(word) == 0 {
		return nil
	}
	return word
}
