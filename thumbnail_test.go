package meshglance

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"testing"
	"time"
)

// --- models ---

// box returns the twelve triangles of a box.
func box(x, y, z float32) (points []vec, faces [][3]int) {
	for i := 0; i < 8; i++ {
		points = append(points, vec{x * float32(i&1), y * float32(i>>1&1), z * float32(i>>2&1)})
	}
	for _, q := range [][4]int{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}} {
		faces = append(faces, [3]int{q[0], q[1], q[2]}, [3]int{q[0], q[2], q[3]})
	}
	return points, faces
}

func binarySTL(header string, points []vec, faces [][3]int) []byte {
	var b bytes.Buffer
	b.WriteString(header + strings.Repeat("\x00", 80-len(header)))
	binary.Write(&b, binary.LittleEndian, uint32(len(faces)))
	for _, f := range faces {
		binary.Write(&b, binary.LittleEndian, vec{}) // many programs leave the normals out
		for _, i := range f {
			binary.Write(&b, binary.LittleEndian, points[i])
		}
		b.Write([]byte{0, 0})
	}
	return b.Bytes()
}

func textSTL(points []vec, faces [][3]int) []byte {
	var b strings.Builder
	b.WriteString("solid a name with a vertex in it\n")
	for _, f := range faces {
		b.WriteString(" facet normal 0 0 0\r\n  OUTER LOOP\r\n")
		for _, i := range f {
			fmt.Fprintf(&b, "   vertex %e %g %f\r\n", points[i][0], points[i][1], points[i][2])
		}
		b.WriteString("  endloop\r\n endfacet\r\n")
	}
	return []byte(b.String() + "endsolid")
}

func obj(points []vec) []byte {
	b := "# a comment\nmtllib x.mtl\n"
	for _, p := range points { // y is up in these files
		b += fmt.Sprintf("v %g %g %g\nvn 0 0 1\n", p[0], p[2], -p[1])
	}
	return []byte(b + "f 1/1/1 3//1 4 2\nf -4 -3 -1 -2\nf 1 2 \\\n6 5\nf 3 7 8 4\nf 1 5 7 3\nf 2 4 8 6\n")
}

func zipped(files map[string]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, text := range files {
		w, _ := z.Create(name)
		w.Write([]byte(text))
	}
	z.Close()
	return b.Bytes()
}

func meshXML(points []vec, faces [][3]int, attributes string) string {
	b := "<mesh><vertices>"
	for _, p := range points {
		b += fmt.Sprintf(`<vertex x="%g" y='%g' z = "%g"/>`, p[0], p[1], p[2])
	}
	b += "</vertices><!-- <triangle v1='0' v2='1' v3='2'/> --><triangles>"
	for _, f := range faces {
		b += fmt.Sprintf(`<triangle v1="%d" v2="%d" v3="%d"%s/>`, f[0], f[1], f[2], attributes)
	}
	return b + "</triangles></mesh>"
}

const relations = `<?xml version="1.0"?><Relationships><Relationship Target="/3D/3dmodel.model" Id="r" Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel"/></Relationships>`

// --- helpers ---

func options(size int) Options {
	o := DefaultOptions()
	o.Width, o.Height = size, size
	return o
}

func draws(t *testing.T, data []byte, extension string) *image.NRGBA {
	t.Helper()
	p, err := Thumbnail(data, extension, options(64), true)
	if err != nil {
		t.Fatalf("%s: %v", extension, err)
	}
	return p
}

// covered returns the part of the picture that is not background, and its limits.
func covered(p *image.NRGBA) (part float64, limits image.Rectangle) {
	n := 0
	limits = image.Rectangle{Min: image.Pt(1<<20, 1<<20), Max: image.Pt(-1, -1)}
	b := p.Bounds()
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			if p.NRGBAAt(x, y).A > 127 {
				n++
				limits.Min.X, limits.Min.Y = min(limits.Min.X, x), min(limits.Min.Y, y)
				limits.Max.X, limits.Max.Y = max(limits.Max.X, x+1), max(limits.Max.Y, y+1)
			}
		}
	}
	return float64(n) / float64(b.Dx()*b.Dy()), limits
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int { return -min(-a, -b) }

func different(a, b *image.NRGBA) (n int) {
	for i := range a.Pix {
		if d := int(a.Pix[i]) - int(b.Pix[i]); d > 3 || d < -3 {
			n++
		}
	}
	return n
}

// --- tests ---

func TestAllFormatsGiveTheSamePicture(t *testing.T) {
	points, faces := box(30, 20, 10)
	want := draws(t, binarySTL("", points, faces), "stl")
	if part, _ := covered(want); part < 0.3 || part > 0.9 {
		t.Fatalf("%.2f of the picture is covered", part)
	}
	model := `<model><resources><object id="1">` + meshXML(points, faces, "") + `</object></resources><build><item objectid="1"/></build></model>`
	for name, data := range map[string][]byte{
		"binary that begins with solid": binarySTL("solid from a program", points, faces),
		"text":                          textSTL(points, faces),
		"obj":                           obj(points),
		"3mf":                           zipped(map[string]string{"_rels/.rels": relations, "3D/3dmodel.model": model}),
		"3mf without relations":         zipped(map[string]string{"3D/3dmodel.model": model}),
	} {
		for _, extension := range []string{strings.Fields(name)[0], ""} { // also without a name
			if extension == "binary" || extension == "text" {
				extension = "stl"
			}
			if n := different(want, draws(t, data, extension)); n > 0 {
				t.Errorf("%s (%q): %d values differ", name, extension, n)
			}
		}
	}
}

func TestTheModelFillsThePicture(t *testing.T) {
	for _, size := range [][3]float32{{1, 1, 1}, {40, 1, 1}, {1, 40, 1}, {1, 1, 40}, {1e-6, 1e-6, 1e-6}, {1e7, 1e7, 1e7}, {5, 5, 0}} {
		points, faces := box(size[0], size[1], size[2])
		for i := range points {
			points[i] = points[i].add(vec{size[0] * 100, -size[1] * 50, 0})
		}
		_, limits := covered(draws(t, binarySTL("", points, faces), "stl"))
		if longest := max(limits.Dx(), limits.Dy()); longest < 56 || longest > 62 {
			t.Errorf("%v covers %v of 64 pixels", size, limits)
		}
	}
}

func TestRenderLeavesTheMeshAlone(t *testing.T) {
	points, faces := box(3, 2, 1)
	m := readBinarySTL(binarySTL("", points, faces))
	first, err := Render(m, options(64))
	if err != nil {
		t.Fatal(err)
	}
	if second, _ := Render(m, options(64)); different(first, second) > 0 {
		t.Error("the second picture is different")
	}
}

// unlimitedbacon/stl-thumb#111
func TestDamagedSTL(t *testing.T) {
	points, faces := box(1, 1, 1)
	data := binarySTL("", points, faces)
	draws(t, data[:len(data)-60], "stl") // the end is missing
	wrong := append([]byte{}, data...)
	binary.LittleEndian.PutUint32(wrong[80:], 4000000000) // the number of triangles is wrong
	draws(t, wrong, "stl")
	draws(t, append(data, "more"...), "stl")
	broken := append([]byte{}, data...)
	binary.LittleEndian.PutUint32(broken[84+12:], 0x7fc00000) // not a number
	draws(t, broken, "stl")
	for _, bad := range [][]byte{nil, []byte("solid x\nendsolid"), data[:90], bytes.Repeat([]byte{0}, 400)} {
		if _, err := Thumbnail(bad, "stl", options(64), true); err == nil {
			t.Errorf("no error for %d bytes", len(bad))
		}
	}
}

func TestTrianglesThatFaceTheWrongWay(t *testing.T) {
	points, faces := box(3, 2, 1)
	want := draws(t, binarySTL("", points, faces), "stl")
	for i := range faces {
		faces[i][0], faces[i][1] = faces[i][1], faces[i][0]
	}
	if n := different(want, draws(t, binarySTL("", points, faces), "stl")); n > 0 {
		t.Errorf("%d values differ", n)
	}
}

func TestCamera(t *testing.T) { // unlimitedbacon/stl-thumb#18 #78 #104
	points, faces := box(4, 2, 1)
	o := options(100)
	for _, c := range []struct {
		camera [3]float64
		ratio  float64
	}{{[3]float64{0, 0, 1}, 2}, {[3]float64{0, -1, 0}, 4}, {[3]float64{1, 0, 0}, 2}} {
		o.Camera = c.camera
		p, err := Thumbnail(binarySTL("", points, faces), "stl", o, true)
		if err != nil {
			t.Fatal(err)
		}
		_, limits := covered(p)
		if ratio := float64(limits.Dx()) / float64(limits.Dy()); math.Abs(ratio-c.ratio) > 0.35 {
			t.Errorf("from %v the box is %v", c.camera, limits)
		}
	}
}

func TestUp(t *testing.T) {
	points, faces := box(1, 1, 5)
	o := options(64)
	for _, c := range []struct {
		data []byte
		up   byte
		tall bool
	}{{binarySTL("", points, faces), 0, true}, {binarySTL("", points, faces), 'z', true}, {binarySTL("", points, faces), 'y', false}, {obj(points), 0, true}, {obj(points), 'z', false}} {
		o.Up = c.up
		p, err := Thumbnail(c.data, "", o, true)
		if err != nil {
			t.Fatal(err)
		}
		if _, limits := covered(p); (limits.Dy() > 2*limits.Dx()) != c.tall {
			t.Errorf("up %q: %v", c.up, limits)
		}
	}
}

func TestBackgroundAndMaterial(t *testing.T) {
	points, faces := box(1, 1, 1)
	o := options(64)
	o.Background = color.NRGBA{10, 20, 30, 255}
	o.Ambient, o.Diffuse, o.Specular = color.NRGBA{200, 0, 0, 255}, color.NRGBA{A: 255}, color.NRGBA{A: 255}
	p, _ := Thumbnail(binarySTL("", points, faces), "stl", o, true)
	if c := p.NRGBAAt(0, 0); c != (color.NRGBA{10, 20, 30, 255}) {
		t.Errorf("background is %v", c)
	}
	if c := p.NRGBAAt(32, 32); c != (color.NRGBA{200, 0, 0, 255}) {
		t.Errorf("model is %v", c)
	}
}

// Components, transformations, other files (unlimitedbacon/stl-thumb#130) and colors (#93)
func Test3MF(t *testing.T) {
	points, faces := box(1, 1, 1)
	model := `<model xmlns:p="x" xmlns:m="y"><resources>
		<basematerials id="5"><base name="a" displaycolor="#FF0000"/><base name="b" displaycolor="#0000FFFF"/></basematerials>
		<object id="2" pid="5" pindex="1"><components>
			<component p:path="/3D/Objects/part.model" objectid="1" transform="4 0 0 0 1 0 0 0 1 0 0 0"/>
		</components></object>
		<object id="3" type="support">` + meshXML(points, faces, "") + `</object>
		<object id="4" pid="5" pindex="1">` + meshXML(points, faces, ` pid="5" p1="0"`) + `</object></resources>
		<build><item objectid="2" transform="1 0 0 0 1 0 0 0 1 0 0 0"/><item objectid="3"/><item objectid="4" printable="0"/></build></model>`
	part := `<model><resources><object id="1">` + meshXML(points, faces, "") + `</object></resources><build/></model>`
	files := map[string]string{"3D/3dmodel.model": model, "3D/Objects/part.model": part}
	got := draws(t, zipped(files), "3mf")
	wide, _ := box(4, 1, 1)
	if n := different(draws(t, binarySTL("", wide, faces), "stl"), got); n > 0 {
		t.Errorf("%d values differ", n)
	}

	files["3D/3dmodel.model"] = strings.Replace(model, `<item objectid="2"`, `<item objectid="4"`, 1)
	c := draws(t, zipped(files), "3mf").NRGBAAt(32, 40)
	if c.R < 60 || c.G > c.R/2 || c.B > c.R/2 {
		t.Errorf("the red box is %v", c)
	}

	// an object that contains itself
	files["3D/3dmodel.model"] = `<model><resources><object id="1"><components><component objectid="1"/><component objectid="1"/></components></object></resources><build><item objectid="1"/></build></model>`
	if _, err := Thumbnail(zipped(files), "3mf", options(64), true); err == nil {
		t.Error("no error for an object without a mesh")
	}
}

func picture(w, h int, c color.NRGBA) []byte {
	p := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h/2; i++ {
		p.SetNRGBA(i%w, i/w, c)
	}
	var b bytes.Buffer
	png.Encode(&b, p)
	return b.Bytes()
}

func TestPicturesOfTheSlicer(t *testing.T) {
	green := color.NRGBA{0, 255, 0, 255}
	small, large := picture(16, 16, color.NRGBA{255, 0, 0, 255}), picture(100, 50, green)
	points, faces := box(1, 1, 1)
	model := `<model><resources><object id="1">` + meshXML(points, faces, "") + `</object></resources><build><item objectid="1"/></build></model>`

	comment := func(kind string, data []byte) string {
		text := base64.StdEncoding.EncodeToString(data)
		s := fmt.Sprintf("; %s begin 10x10 %d\n", kind, len(text))
		for len(text) > 78 {
			s, text = s+"; "+text[:78]+"\n", text[78:]
		}
		return s + "; " + text + "\n; " + kind + " end\n;\n"
	}
	block := func(data []byte) []byte {
		var b bytes.Buffer
		binary.Write(&b, binary.LittleEndian, []uint16{5, 0})
		binary.Write(&b, binary.LittleEndian, uint32(len(data)))
		binary.Write(&b, binary.LittleEndian, []uint16{0, 100, 50})
		b.Write(data)
		binary.Write(&b, binary.LittleEndian, crc32.ChecksumIEEE(b.Bytes()))
		return b.Bytes()
	}
	bgcode := append([]byte("GCDE\x01\x00\x00\x00\x01\x00"), append(block(small), block(large)...)...)

	for name, data := range map[string][]byte{
		"x.gcode":    []byte("; generated by a slicer\n" + comment("thumbnail", small) + comment("thumbnail", large) + "G28\n"),
		"y.gcode":    []byte(strings.ReplaceAll("G28\n"+comment("thumbnail_JPG", large), "\n", "\r\n")),
		"x.bgcode":   bgcode,
		"bambu.3mf":  zipped(map[string]string{"Metadata/plate_1.png": string(large), "3D/3dmodel.model": model}),
		"sliced.3mf": zipped(map[string]string{"Metadata/plate_1.png": string(large), "3D/3dmodel.model": `<model><resources/><build/></model>`}),
		"prusa.3mf":  zipped(map[string]string{"Metadata/thumbnail.png": string(large), "3D/3dmodel.model": model}),
	} {
		p := draws(t, data, name[strings.IndexByte(name, '.'):])
		// 100 x 50 in 64 x 64, with the upper half of it green
		if p.NRGBAAt(32, 20) != green || p.NRGBAAt(32, 40).A != 0 || p.NRGBAAt(32, 4).A != 0 {
			t.Errorf("%s: %v %v %v", name, p.NRGBAAt(32, 20), p.NRGBAAt(32, 40), p.NRGBAAt(32, 4))
		}
	}
	if _, err := Thumbnail([]byte("; nothing\nG28\n"), "gcode", options(64), true); err == nil {
		t.Error("no error for G-code without a picture")
	}
	// The model is drawn on request, and when the picture is empty.
	for _, file := range [][]byte{large, picture(100, 50, color.NRGBA{})} {
		data := zipped(map[string]string{"Metadata/plate_1.png": string(file), "3D/3dmodel.model": model})
		p, err := Thumbnail(data, "3mf", options(64), !bytes.Equal(file, large))
		if err != nil || different(p, draws(t, binarySTL("", points, faces), "stl")) > 0 {
			t.Error("the model is not drawn", err)
		}
	}
}

func TestQOI(t *testing.T) {
	// red, the same twice, red + (1, 0, -1), a luma step, green, and the first red again
	data := append([]byte("qoif\x00\x00\x00\x07\x00\x00\x00\x01\x04\x00"),
		0xfe, 255, 0, 0, 0xc1, 0x40|2<<4|2<<2|3, 0x80|34, 8<<4|9, 0xff, 0, 255, 0, 128, byte((255*3+255*11)%64))
	p, err := decodeQOI(data)
	if err != nil {
		t.Fatal(err)
	}
	want := []color.NRGBA{{255, 0, 0, 255}, {255, 0, 0, 255}, {255, 0, 0, 255}, {255, 0, 1, 255}, {1, 2, 4, 255}, {0, 255, 0, 128}, {255, 0, 0, 255}}
	for i, c := range want {
		if got := p.(*image.NRGBA).NRGBAAt(i, 0); got != c {
			t.Errorf("pixel %d is %v, not %v", i, got, c)
		}
	}
	if _, err := decodeQOI(data[:20]); err == nil {
		t.Error("no error for half a picture")
	}
}

func TestEncode(t *testing.T) {
	points, faces := box(1, 1, 1)
	p := draws(t, binarySTL("", points, faces), "stl")
	for format, start := range map[string]string{"png": "\x89PNG", "jpg": "\xff\xd8", "GIF": "GIF8", "bmp": "BM", "ico": "\x00\x00\x01\x00"} {
		var b bytes.Buffer
		if err := Encode(&b, p, format); err != nil || !strings.HasPrefix(b.String(), start) {
			t.Errorf("%s: %v %q", format, err, b.String()[:4])
		}
	}
	if Encode(&bytes.Buffer{}, p, "tiff") == nil {
		t.Error("no error for an unknown format")
	}
}

func FuzzThumbnail(f *testing.F) {
	points, faces := box(3, 2, 1)
	f.Add(binarySTL("", points, faces), "stl")
	f.Add(textSTL(points, faces), "stl")
	f.Add(obj(points), "obj")
	f.Add(zipped(map[string]string{"3D/3dmodel.model": `<model><resources><object id="1">` + meshXML(points, faces, "") + `</object></resources><build><item objectid="1" transform="1 0 0 0 1 0 0 0 1 0 0 0"/></build></model>`}), "3mf")
	f.Add([]byte("; thumbnail begin 1x1 4\n; cW9pZg==\n; thumbnail end\n"), "gcode")
	f.Add([]byte("GCDE\x01\x00\x00\x00\x01\x00\x05\x00\x01\x00\x04\x00\x00\x00\x04\x00\x00\x00abcdefghij"), "bgcode")
	f.Fuzz(func(t *testing.T, data []byte, extension string) {
		start := time.Now()
		p, err := Thumbnail(data, extension, options(24), true)
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("a file of %d bytes took %v", len(data), took)
		}
		if err == nil && p.Bounds().Dx() != 24 {
			t.Error("wrong size")
		}
		if err != nil && strings.Contains(err.Error(), "cannot read this file") {
			t.Error(err) // something went wrong that should have been noticed earlier
		}
	})
}

func FuzzModelXML(f *testing.F) {
	points, faces := box(3, 2, 1)
	f.Add(`<model><object id="1">` + meshXML(points, faces, ` pid="2" p1="0"`) + `</object><item objectid="1"/></model>`)
	f.Fuzz(func(t *testing.T, text string) { parsePart([]byte(text)) })
}
