package meshglance

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"
)

// A 3MF file is a zip archive with a model in XML, and often a picture of it.
type threeMF struct {
	archive *zip.Reader
	parts   map[string]*part
	size    int64
}

// A part is one XML file of a 3MF file.
type part struct {
	objects map[string]*object
	colors  map[string][]uint32
	items   []reference
}

type object struct {
	points     []vec
	faces      []face
	components []reference
}

type face struct {
	corner [3]int32
	color  uint32
}

type reference struct {
	path, object string
	place        transform
}

// maxPart is how much of a compressed file is read. More is an attack or a mistake.
const maxPart = 1 << 30

func open3MF(data []byte) (*threeMF, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	return &threeMF{archive: archive, parts: map[string]*part{}}, nil
}

func (f *threeMF) read(name string) ([]byte, error) {
	name = strings.TrimPrefix(path.Clean("/"+name), "/")
	for _, file := range f.archive.File {
		if strings.EqualFold(strings.TrimPrefix(file.Name, "/"), name) {
			r, err := file.Open()
			if err != nil {
				return nil, err
			}
			defer r.Close()
			data, err := io.ReadAll(io.LimitReader(r, maxPart-f.size))
			f.size += int64(len(data))
			return data, err
		}
	}
	return nil, errors.New("this 3MF file has no " + name)
}

// related returns the names of the files with a certain role.
func (f *threeMF) related(role string) (names []string) {
	data, _ := f.read("_rels/.rels")
	scanTags(data, func(name, attributes []byte) {
		if string(name) == "Relationship" && strings.HasSuffix(attribute(attributes, "Type"), role) {
			names = append(names, attribute(attributes, "Target"))
		}
	})
	return names
}

// pictures returns the pictures that a slicer has put into the file, best first.
func (f *threeMF) pictures() (pictures [][]byte) {
	names := append([]string{"Metadata/plate_1.png"}, f.related("/thumbnail")...)
	for _, name := range append(names, "Metadata/thumbnail.png") {
		if data, err := f.read(name); err == nil {
			pictures = append(pictures, data)
		}
	}
	return pictures
}

func (f *threeMF) mesh() (*Mesh, error) {
	start := "3D/3dmodel.model"
	if names := f.related("/3dmodel"); len(names) > 0 {
		start = names[0]
	}
	root, err := f.part(start)
	if err != nil {
		return nil, err
	}
	m := &Mesh{}
	for _, item := range root.items {
		if err := f.addObject(m, start, item, identity, 0); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func (f *threeMF) part(name string) (*part, error) {
	if p := f.parts[name]; p != nil {
		return p, nil
	}
	data, err := f.read(name)
	if err != nil {
		return nil, err
	}
	p := parsePart(data)
	f.parts[name] = p
	return p, nil
}

// addObject adds an object, or what it consists of, at its place.
func (f *threeMF) addObject(m *Mesh, name string, r reference, place transform, depth int) error {
	if r.path != "" {
		name = r.path
	}
	p, err := f.part(name)
	if err != nil {
		return err
	}
	o := p.objects[r.object]
	if o == nil || depth > 16 || len(m.Triangles) > 1<<27 {
		return nil
	}
	place = r.place.then(place)
	for _, t := range o.faces {
		n := int32(len(o.points))
		if a, b, c := t.corner[0], t.corner[1], t.corner[2]; a >= 0 && b >= 0 && c >= 0 && a < n && b < n && c < n {
			m.add(place.apply(o.points[a]), place.apply(o.points[b]), place.apply(o.points[c]), t.color)
		}
	}
	for _, component := range o.components {
		if err := f.addObject(m, name, component, place, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func parsePart(data []byte) *part {
	p := &part{objects: map[string]*object{}, colors: map[string][]uint32{}}
	var o *object
	var group string       // the list of colors that is read
	var objectColor uint32 // of triangles without a color of their own
	var objectGroup string // which their numbers refer to
	scanTags(data, func(name, attributes []byte) {
		switch string(name) {
		case "vertex":
			if o != nil {
				o.points = append(o.points, vec{number(attributes, "x"), number(attributes, "y"), number(attributes, "z")})
			}
		case "triangle":
			if o == nil {
				return
			}
			t := face{color: objectColor}
			for k, v := range [3]string{"v1", "v2", "v3"} {
				t.corner[k] = integer(attributes, v)
			}
			if p1 := attribute(attributes, "p1"); p1 != "" {
				group := objectGroup
				if pid := attribute(attributes, "pid"); pid != "" {
					group = pid
				}
				if c := p.color(group, p1); c != 0 {
					t.color = c
				}
			}
			o.faces = append(o.faces, t)
		case "basematerials", "colorgroup":
			group = attribute(attributes, "id")
		case "base":
			p.colors[group] = append(p.colors[group], parseColor(attribute(attributes, "displaycolor")))
		case "color":
			p.colors[group] = append(p.colors[group], parseColor(attribute(attributes, "color")))
		case "object":
			o = &object{}
			if attribute(attributes, "type") != "support" {
				p.objects[attribute(attributes, "id")] = o
			}
			objectGroup = attribute(attributes, "pid")
			objectColor = p.color(objectGroup, attribute(attributes, "pindex"))
		case "component", "item":
			r := reference{attribute(attributes, "path"), attribute(attributes, "objectid"), parseTransform(attribute(attributes, "transform"))}
			if string(name) == "item" {
				if attribute(attributes, "printable") != "0" {
					p.items = append(p.items, r)
				}
			} else if o != nil {
				o.components = append(o.components, r)
			}
		}
	})
	return p
}

func (p *part) color(group, index string) uint32 {
	colors := p.colors[group]
	if i, err := strconv.Atoi(index); err == nil && i >= 0 && i < len(colors) {
		return colors[i]
	}
	return 0
}

func parseColor(text string) uint32 {
	if len(text) != 7 && len(text) != 9 || text[0] != '#' {
		return 0
	}
	c, err := strconv.ParseUint(text[1:7], 16, 32)
	if err != nil {
		return 0
	}
	return 0xff000000 | uint32(c)
}

// A transform moves a point: three rows for x, y and z, and one to add.
type transform [12]float32

var identity = transform{1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0}

func parseTransform(text string) transform {
	fields := strings.Fields(text)
	if len(fields) != 12 {
		return identity
	}
	var t transform
	for i := range t {
		f, _ := strconv.ParseFloat(fields[i], 32)
		t[i] = float32(f)
	}
	return t
}

func (t transform) apply(p vec) vec {
	return vec{
		p[0]*t[0] + p[1]*t[3] + p[2]*t[6] + t[9],
		p[0]*t[1] + p[1]*t[4] + p[2]*t[7] + t[10],
		p[0]*t[2] + p[1]*t[5] + p[2]*t[8] + t[11],
	}
}

// then returns the transform that does t first and then next.
func (t transform) then(next transform) (both transform) {
	zero := next.apply(vec{})
	for row := 0; row < 4; row++ {
		p := next.apply(vec{t[row*3], t[row*3+1], t[row*3+2]})
		if row < 3 {
			p = p.sub(zero)
		}
		copy(both[row*3:], p[:])
	}
	return both
}

// --- a small and fast reader for XML, as a model can have millions of tags ---

// scanTags calls f for every opening tag, with its name without the prefix.
func scanTags(data []byte, f func(name, attributes []byte)) {
	for {
		i := bytes.IndexByte(data, '<')
		if i < 0 {
			return
		}
		data = data[i+1:]
		if bytes.HasPrefix(data, []byte("!--")) {
			if i = bytes.Index(data, []byte("-->")); i < 0 {
				return
			}
			data = data[i+3:]
			continue
		}
		end, quote := 0, byte(0)
		for ; end < len(data) && (quote != 0 || data[end] != '>'); end++ {
			if c := data[end]; quote != 0 {
				if c == quote {
					quote = 0
				}
			} else if c == '"' || c == '\'' {
				quote = c
			}
		}
		tag := data[:end]
		data = data[end:]
		if len(tag) == 0 || tag[0] == '/' || tag[0] == '?' || tag[0] == '!' {
			continue
		}
		n := bytes.IndexAny(tag, " \t\r\n/")
		if n < 0 {
			n = len(tag)
		}
		f(tag[bytes.IndexByte(tag[:n], ':')+1:n], tag[n:])
	}
}

// find returns the value of an attribute, whatever its prefix is.
func find(attributes []byte, name string) []byte {
	for {
		i := bytes.IndexByte(attributes, '=')
		if i < 0 {
			return nil
		}
		key := bytes.TrimSpace(attributes[:i])
		if j := bytes.LastIndexAny(key, ": \t\r\n"); j >= 0 {
			key = key[j+1:]
		}
		rest := bytes.TrimLeft(attributes[i+1:], " \t\r\n")
		if len(rest) == 0 {
			return nil
		}
		j := bytes.IndexByte(rest[1:], rest[0])
		if j < 0 {
			return nil
		}
		if string(key) == name {
			return rest[1 : j+1]
		}
		attributes = rest[j+2:]
	}
}

func attribute(attributes []byte, name string) string { return string(find(attributes, name)) }

func number(attributes []byte, name string) float32 {
	f, _ := strconv.ParseFloat(string(find(attributes, name)), 32)
	return float32(f)
}

func integer(attributes []byte, name string) int32 {
	i, err := strconv.ParseInt(string(find(attributes, name)), 10, 32)
	if err != nil {
		return -1
	}
	return int32(i)
}
