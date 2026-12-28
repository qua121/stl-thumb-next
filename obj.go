package meshglance

import (
	"bytes"
	"strconv"
)

// readOBJ reads the corners and faces of a Wavefront file.
func readOBJ(data []byte) (*Mesh, error) {
	m := &Mesh{}
	var points []vec
	for len(data) > 0 {
		var line []byte
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			line, data = data[:i], data[i+1:]
		} else {
			line, data = data, nil
		}
		// a line that ends with "\" continues in the next one
		for bytes.HasSuffix(bytes.TrimRight(line, "\r"), []byte("\\")) && len(data) > 0 {
			line = append([]byte{}, bytes.TrimRight(line, "\\\r")...)
			i := bytes.IndexByte(data, '\n')
			if i < 0 {
				i = len(data) - 1
			}
			line, data = append(append(line, ' '), data[:i+1]...), data[i+1:]
		}
		w := words{line}
		switch string(w.next()) {
		case "v":
			var p vec
			for k := range p {
				f, _ := strconv.ParseFloat(string(w.next()), 32)
				p[k] = float32(f)
			}
			points = append(points, p)
		case "f":
			var face []vec
			for word := w.next(); word != nil; word = w.next() {
				if i := bytes.IndexByte(word, '/'); i >= 0 {
					word = word[:i]
				}
				i, err := strconv.Atoi(string(word))
				if i < 0 { // counts from the end
					i += len(points) + 1
				}
				if err != nil || i < 1 || i > len(points) {
					face = nil
					break
				}
				face = append(face, points[i-1])
			}
			for i := 2; i < len(face); i++ {
				m.add(face[0], face[i-1], face[i], 0)
			}
		}
	}
	return m, nil
}
