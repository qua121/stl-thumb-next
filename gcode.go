package meshglance

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
)

// gcodePictures returns the pictures that a slicer has put into the comments of a
// G-code file:
//
//	; thumbnail begin 300x300 12345
//	; iVBORw0KGgo...
//	; thumbnail end
func gcodePictures(data []byte) (pictures [][]byte) {
	for {
		i := bytes.Index(data, []byte("; thumbnail"))
		if i < 0 {
			return pictures
		}
		data = data[i+len("; thumbnail"):]
		end := bytes.IndexByte(data, '\n')
		if end < 0 {
			return pictures
		}
		first := data[:end]
		data = data[end+1:]
		if !bytes.Contains(first, []byte(" begin")) {
			continue
		}
		var text []byte
		for {
			end := bytes.IndexByte(data, '\n')
			if end < 0 || len(data) == 0 || data[0] != ';' || bytes.HasPrefix(data, []byte("; thumbnail")) {
				break
			}
			text = append(text, bytes.TrimSpace(data[1:end])...)
			data = data[end+1:]
		}
		if picture, err := base64.StdEncoding.DecodeString(string(text)); err == nil {
			pictures = append(pictures, picture)
		}
	}
}

// binaryGcodePictures does the same for the .bgcode files of Prusa.
func binaryGcodePictures(data []byte) (pictures [][]byte) {
	const thumbnail = 5
	if len(data) < 10 {
		return nil
	}
	checksum := 4 * int(min32(float32(binary.LittleEndian.Uint16(data[8:])), 1))
	data = data[10:]
	for len(data) >= 8 {
		kind, compression := binary.LittleEndian.Uint16(data), binary.LittleEndian.Uint16(data[2:])
		size := int64(binary.LittleEndian.Uint32(data[4:]))
		header := 8
		if compression != 0 {
			if len(data) < 12 {
				return pictures
			}
			size = int64(binary.LittleEndian.Uint32(data[8:]))
			header = 12
		}
		parameters := 2
		if kind == thumbnail {
			parameters = 6
		}
		start := int64(header + parameters)
		if int64(len(data)) < start+size+int64(checksum) {
			return pictures
		}
		if block := data[start : start+size]; kind == thumbnail {
			if compression == 1 {
				if r, err := zlib.NewReader(bytes.NewReader(block)); err == nil {
					block, _ = io.ReadAll(io.LimitReader(r, 1<<26))
				}
			}
			pictures = append(pictures, block)
		}
		data = data[start+size+int64(checksum):]
	}
	return pictures
}

// decodeQOI reads the "quite OK image format", which some printers prefer.
func decodeQOI(data []byte) (image.Image, error) {
	bad := errors.New("invalid QOI picture")
	if len(data) < 14 || string(data[:4]) != "qoif" {
		return nil, bad
	}
	w, h := int(binary.BigEndian.Uint32(data[4:])), int(binary.BigEndian.Uint32(data[8:]))
	if w <= 0 || h <= 0 || w > 1<<14 || h > 1<<14 {
		return nil, bad
	}
	picture := image.NewNRGBA(image.Rect(0, 0, w, h))
	data = data[14:]
	var seen [64]color.NRGBA
	c := color.NRGBA{A: 255}
	run := 0
	next := func() byte {
		if len(data) == 0 {
			return 0
		}
		b := data[0]
		data = data[1:]
		return b
	}
	for i := 0; i < w*h; i++ {
		if run > 0 {
			run--
		} else if len(data) == 0 {
			return nil, bad
		} else {
			switch b := next(); {
			case b == 0xfe:
				c.R, c.G, c.B = next(), next(), next()
			case b == 0xff:
				c.R, c.G, c.B, c.A = next(), next(), next(), next()
			case b>>6 == 0:
				c = seen[b]
			case b>>6 == 1:
				c.R, c.G, c.B = c.R+(b>>4&3)-2, c.G+(b>>2&3)-2, c.B+(b&3)-2
			case b>>6 == 2:
				d, green := next(), b&63-32
				c.R, c.G, c.B = c.R+green-8+d>>4, c.G+green, c.B+green-8+d&15
			default:
				run = int(b & 63)
			}
			seen[(int(c.R)*3+int(c.G)*5+int(c.B)*7+int(c.A)*11)%64] = c
		}
		picture.SetNRGBA(i%w, i/w, c)
	}
	return picture, nil
}
