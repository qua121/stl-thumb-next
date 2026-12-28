package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const pyramid = `solid x
facet normal 0 0 0 outer loop vertex 0 0 0 vertex 1 0 0 vertex 0 1 0 endloop endfacet
facet normal 0 0 0 outer loop vertex 0 0 0 vertex 1 0 0 vertex 0 0 1 endloop endfacet
facet normal 0 0 0 outer loop vertex 0 0 0 vertex 0 1 0 vertex 0 0 1 endloop endfacet
facet normal 0 0 0 outer loop vertex 1 0 0 vertex 0 1 0 vertex 0 0 1 endloop endfacet
endsolid x
`

func TestCommandLine(t *testing.T) {
	dir := t.TempDir()
	model := filepath.Join(dir, "a model.STL")
	if err := os.WriteFile(model, []byte(pyramid), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args          []string
		width, height int
	}{
		{[]string{model, "OUT"}, 1024, 768},
		{[]string{"-s", "128", model, "OUT"}, 128, 128},
		{[]string{"-f", "png", "-s", "64", model, "OUT"}, 64, 64}, // as file managers call it
		{[]string{model, "OUT", "--size=32", "-a", "none", "-v", "--recalc-normals"}, 32, 32},
		{[]string{"-s32", "-m", "102030", "#405060", "ffffff", "-b", "00000080", "-c", "0,0,1", "-u", "Y", model, "OUT"}, 32, 32},
	} {
		out := filepath.Join(dir, "out")
		for i, a := range c.args {
			if a == "OUT" {
				c.args[i] = out
			}
		}
		if err := run(c.args, nil, nil); err != nil {
			t.Errorf("%v: %v", c.args, err)
			continue
		}
		data, _ := os.ReadFile(out)
		p, err := png.Decode(bytes.NewReader(data))
		if err != nil || p.Bounds().Dx() != c.width || p.Bounds().Dy() != c.height {
			t.Errorf("%v: %v", c.args, err)
		}
	}

	var out bytes.Buffer
	if err := run([]string{"-s", "16", "-", "-"}, strings.NewReader(pyramid), &out); err != nil || !strings.HasPrefix(out.String(), "\x89PNG") {
		t.Error("from standard input to standard output:", err)
	}
	out.Reset()
	if err := run([]string{model}, nil, &out); err != nil || strings.Count(out.String(), "\n") != 36 || !strings.Contains(out.String(), "▀") {
		t.Error("in the terminal:", err)
	}
	jpg := filepath.Join(dir, "x.JPG")
	if err := run([]string{model, jpg}, nil, nil); err != nil {
		t.Error(err)
	}
	if data, _ := os.ReadFile(jpg); !bytes.HasPrefix(data, []byte("\xff\xd8")) {
		t.Error("the name decides about the format")
	}
}

func TestMistakes(t *testing.T) {
	for _, args := range [][]string{
		{}, {"a", "b", "c"}, {"--what", "a", "b"}, {"-s"}, {"-s", "x", "a", "b"}, {"-s", "0", "a.stl", "b"},
		{"-m", "red", "a", "b"}, {"-m", "ffffff"}, {"-b", "12345", "a", "b"}, {"-c", "1,2", "a", "b"}, {"-c", "0,0,0", "a", "b"}, {"-u", "x", "a", "b"},
		{"/does/not/exist.stl", "b"},
	} {
		if err := run(args, strings.NewReader(""), &bytes.Buffer{}); err == nil {
			t.Errorf("no error for %q", args)
		}
	}
}
