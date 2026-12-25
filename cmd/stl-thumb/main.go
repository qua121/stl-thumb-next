// The command stl-thumb makes pictures of 3D models, for file managers and scripts.
package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	stlthumb "github.com/qua121/stl-thumb-next"
)

var version = "1.0.0"

const usage = `Usage: stl-thumb [options] MODEL_FILE [IMG_FILE]

Makes a picture of an STL, OBJ, 3MF or G-code file. "-" is the standard input or
output. Without IMG_FILE, or with -x, the picture is shown in the terminal.

Options:
  -s, --size PIXELS            width and height of the picture (default: 1024 x 768)
  -f, --format FORMAT          png, jpeg, gif, ico or bmp (default: from the file name)
  -c, --camera X,Y,Z           direction the model is seen from (default: 2,-4,2)
  -u, --up AXIS                y or z, the axis that points up (default: y for OBJ
                               files, z for all others)
  -m, --material A D S         colors for shadow, light and shine, each as RRGGBB
                               (default: 002142 61a1ff ffffff)
  -b, --background RRGGBBAA    (default: ffffff00, transparent)
  -a, --antialiasing METHOD    none or fxaa (default: smooth edges)
      --render                 draw the model even if the file has a picture in it
  -x                           show the picture in the terminal
  -h, --help                   show this help
  -V, --version                show the version

Accepted for compatibility: -v, --recalc-normals
`

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "stl-thumb:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout io.Writer) error {
	o := stlthumb.DefaultOptions()
	var files []string
	format, embedded, show, sized := "", true, false, false

	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		if arg == "--" {
			files = append(files, args...)
			break
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			files = append(files, arg)
			continue
		}
		// --size=256 and -s256
		value, attached := "", false
		if strings.HasPrefix(arg, "--") {
			if i := strings.IndexByte(arg, '='); i > 0 {
				arg, value, attached = arg[:i], arg[i+1:], true
			}
		} else if len(arg) > 2 && strings.Contains("sfcuba", arg[1:2]) {
			arg, value, attached = arg[:2], strings.TrimPrefix(arg[2:], "="), true
		}
		next := func() (string, error) {
			if attached {
				attached = false
				return value, nil
			}
			if len(args) == 0 {
				return "", fmt.Errorf("%s needs a value", arg)
			}
			v := args[0]
			args = args[1:]
			return v, nil
		}
		var err error
		switch arg {
		case "-s", "--size":
			if value, err = next(); err == nil {
				if o.Width, err = strconv.Atoi(value); err != nil {
					err = fmt.Errorf("%q is not a size", value)
				}
				o.Height, sized = o.Width, true
			}
		case "-f", "--format":
			format, err = next()
		case "-c", "--camera":
			if value, err = next(); err == nil {
				if n, _ := fmt.Sscanf(value, "%f,%f,%f", &o.Camera[0], &o.Camera[1], &o.Camera[2]); n != 3 || o.Camera == [3]float64{} {
					err = fmt.Errorf("%q is not a direction like 2,-4,2", value)
				}
			}
		case "-u", "--up":
			if value, err = next(); err == nil {
				if value = strings.ToLower(value); value != "y" && value != "z" {
					err = fmt.Errorf("the axis that points up is y or z, not %q", value)
				} else {
					o.Up = value[0]
				}
			}
		case "-m", "--material":
			for _, c := range []*color.NRGBA{&o.Ambient, &o.Diffuse, &o.Specular} {
				if value, err = next(); err == nil {
					*c, err = parseColor(value)
				}
				if err != nil {
					break
				}
			}
		case "-b", "--background":
			if value, err = next(); err == nil {
				o.Background, err = parseColor(value)
			}
		case "-a", "--antialiasing":
			if value, err = next(); err == nil {
				o.Antialias = value != "none"
			}
		case "--render":
			embedded = false
		case "-x":
			show = true
		case "-v", "-vv", "-vvv", "--recalc-normals":
		case "-h", "--help":
			_, err = io.WriteString(stdout, usage)
			return err
		case "-V", "--version":
			_, err = fmt.Fprintln(stdout, "stl-thumb", version, "(stl-thumb-next)")
			return err
		default:
			err = fmt.Errorf("unknown option %s. See stl-thumb --help", arg)
		}
		if err != nil {
			return err
		}
	}
	if len(files) == 0 || len(files) > 2 {
		return fmt.Errorf("one model and one picture, please. See stl-thumb --help")
	}

	data, err := read(files[0], stdin)
	if err != nil {
		return err
	}
	show = show || len(files) == 1
	if show && !sized {
		o.Width, o.Height = 72, 72
	}
	picture, err := stlthumb.Thumbnail(data, filepath.Ext(files[0]), o, embedded)
	if err != nil {
		return fmt.Errorf("%s: %w", files[0], err)
	}
	if show {
		return stlthumb.Blocks(stdout, picture)
	}
	if format == "" {
		// a name without a known ending gets a PNG picture, as file managers want it
		switch ending := strings.ToLower(strings.TrimPrefix(filepath.Ext(files[1]), ".")); ending {
		case "jpg", "jpeg", "gif", "ico", "bmp":
			format = ending
		}
	}
	if files[1] == "-" {
		return stlthumb.Encode(stdout, picture, format)
	}
	out, err := os.Create(files[1])
	if err != nil {
		return err
	}
	buffered := bufio.NewWriter(out)
	if err = stlthumb.Encode(buffered, picture, format); err == nil {
		err = buffered.Flush()
	}
	if closed := out.Close(); err == nil {
		err = closed
	}
	return err
}

// read reads a model, or the beginning of a G-code file, which can be huge.
func read(name string, stdin io.Reader) ([]byte, error) {
	if name == "-" {
		return io.ReadAll(stdin)
	}
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	switch strings.ToLower(filepath.Ext(name)) {
	case ".gcode", ".gco", ".g", ".bgcode":
		return io.ReadAll(io.LimitReader(file, stlthumb.GcodeHeader))
	}
	size := int64(0)
	if info, err := file.Stat(); err == nil {
		size = info.Size()
	}
	data := make([]byte, 0, size+512)
	for {
		n, err := file.Read(data[len(data):cap(data)])
		data = data[:len(data)+n]
		if err == io.EOF {
			return data, nil
		}
		if err != nil {
			return nil, err
		}
		if len(data) == cap(data) {
			data = append(data, 0)[:len(data)]
		}
	}
}

// parseColor reads RRGGBB or RRGGBBAA, with or without a "#".
func parseColor(text string) (color.NRGBA, error) {
	b, err := hex.DecodeString(strings.TrimPrefix(text, "#"))
	if err != nil || len(b) != 3 && len(b) != 4 {
		return color.NRGBA{}, fmt.Errorf("%q is not a color like ff8800 or ff880080", text)
	}
	return color.NRGBA{b[0], b[1], b[2], append(b, 255)[3]}, nil
}
