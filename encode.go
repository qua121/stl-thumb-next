package meshglance

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
)

// Encode writes a picture as png, jpeg, gif, ico or bmp.
func Encode(w io.Writer, picture *image.NRGBA, format string) error {
	switch strings.ToLower(format) {
	case "png", "":
		return (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(w, picture)
	case "jpg", "jpeg":
		return jpeg.Encode(w, opaque(picture), &jpeg.Options{Quality: 90})
	case "gif":
		return gif.Encode(w, opaque(picture), nil)
	case "bmp":
		return encodeBMP(w, opaque(picture))
	case "ico":
		return encodeICO(w, picture)
	}
	return fmt.Errorf("unknown picture format %q: use png, jpeg, gif, ico or bmp", format)
}

// opaque puts a picture on white, for formats without transparency.
func opaque(picture *image.NRGBA) *image.RGBA {
	result := image.NewRGBA(picture.Bounds())
	draw.Draw(result, result.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(result, result.Bounds(), picture, image.Point{}, draw.Over)
	return result
}

func encodeBMP(w io.Writer, picture *image.RGBA) error {
	width, height := picture.Bounds().Dx(), picture.Bounds().Dy()
	line := (width*3 + 3) &^ 3
	const header = 14 + 40
	var b bytes.Buffer
	b.WriteString("BM")
	for _, v := range []any{
		uint32(header + line*height), uint32(0), uint32(header),
		uint32(40), int32(width), int32(height), uint16(1), uint16(24), uint32(0), uint32(line * height), int32(2835), int32(2835), uint32(0), uint32(0),
	} {
		binary.Write(&b, binary.LittleEndian, v)
	}
	for y := height - 1; y >= 0; y-- {
		row := make([]byte, line)
		for x := 0; x < width; x++ {
			c := picture.RGBAAt(x, y)
			row[x*3], row[x*3+1], row[x*3+2] = c.B, c.G, c.R
		}
		b.Write(row)
	}
	_, err := w.Write(b.Bytes())
	return err
}

// encodeICO writes an icon with a PNG picture in it, which all systems since
// Windows Vista can read.
func encodeICO(w io.Writer, picture *image.NRGBA) error {
	width, height := picture.Bounds().Dx(), picture.Bounds().Dy()
	if width > 256 || height > 256 {
		return fmt.Errorf("an icon has at most 256 x 256 pixels: use -s 256")
	}
	var data, b bytes.Buffer
	if err := png.Encode(&data, picture); err != nil {
		return err
	}
	for _, v := range []any{
		uint16(0), uint16(1), uint16(1),
		uint8(width), uint8(height), uint8(0), uint8(0), uint16(1), uint16(32), uint32(data.Len()), uint32(22),
	} {
		binary.Write(&b, binary.LittleEndian, v)
	}
	b.Write(data.Bytes())
	_, err := w.Write(b.Bytes())
	return err
}

// Blocks shows a picture in a terminal with 24-bit color. Every character is two
// pixels, one above the other.
func Blocks(w io.Writer, picture *image.NRGBA) error {
	var b bytes.Buffer
	size := picture.Bounds()
	for y := 0; y < size.Dy(); y += 2 {
		for x := 0; x < size.Dx(); x++ {
			upper, lower := picture.NRGBAAt(x, y), picture.NRGBAAt(x, y+1)
			switch {
			case upper.A < 128 && lower.A < 128:
				b.WriteString("\x1b[0m ")
			case lower.A < 128:
				fmt.Fprintf(&b, "\x1b[0;38;2;%d;%d;%dm▀", upper.R, upper.G, upper.B)
			case upper.A < 128:
				fmt.Fprintf(&b, "\x1b[0;38;2;%d;%d;%dm▄", lower.R, lower.G, lower.B)
			default:
				fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm▀", upper.R, upper.G, upper.B, lower.R, lower.G, lower.B)
			}
		}
		b.WriteString("\x1b[0m\n")
	}
	_, err := w.Write(b.Bytes())
	return err
}
