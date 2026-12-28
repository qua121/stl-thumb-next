# meshglance

**Pictures of your 3D models in the file manager, without a graphics card.** STL, OBJ,
3MF and G-code.

[![tests](https://github.com/qua121/meshglance/actions/workflows/test.yml/badge.svg)](https://github.com/qua121/meshglance/actions/workflows/test.yml)

![The file manager of GNOME shows a boat, a gear, a knot, a pawn, a vase and a red and white rocket instead of icons](docs/files.png)

Other programs for this draw with OpenGL. That makes them depend on drivers and on a
connection to the screen, and so many people see blank thumbnails or none at all. meshglance
draws with the processor. It is a single program of 2.5 MB that needs no library, so it works
the same

- on Wayland and X11, with any graphics card and any driver
- in the sandbox in which GNOME runs its thumbnailers
- on servers, in containers and over SSH, where there is no screen

A model with 200,000 triangles takes about 0.15 seconds.

It follows [stl-thumb](https://github.com/unlimitedbacon/stl-thumb) by Tyler Anderson: the
look of the pictures and the options are the same, the program is written anew.

## Install

**Debian, Ubuntu, Mint, Raspberry Pi OS**: get the `.deb` file from the
[releases](https://github.com/qua121/meshglance/releases/latest), then

    sudo apt install ./meshglance_*.deb

**Fedora, openSUSE**: get the `.rpm` file, then

    sudo dnf install ./meshglance-*.rpm      # or: sudo zypper install …

**From source**, with [Go](https://go.dev) 1.21 or newer, for all others:

    git clone https://github.com/qua121/meshglance
    cd meshglance
    make && sudo make install PREFIX=/usr

The releases also have programs for macOS and Windows. There it works as a command only:
the Finder and the Explorer do not use it.

## In the file manager

**GNOME Files, Nemo, Caja, Thunar, PCManFM, COSMIC Files** use it at once. (They all read
the same kind of thumbnailer file. Tested was GNOME Files.) If they have failed to draw a
file before, they remember that. Make them forget it with

    rm -r ~/.cache/thumbnails/fail; nautilus -q

They skip large files by default. Raise the limit in their settings, under
*Performance*, *Preview* or *Thumbnails*.

**Dolphin** can use it since version 6.7 of the KDE Frameworks. Tick *STL 3D model* in
the settings of Dolphin, under *Previews*. `stl-thumb-kde` is not needed.

If stl-thumb is installed as well, the file manager takes one of the two. Remove stl-thumb to
be sure that it is this one.

### Another color or point of view for all thumbnails

Copy the file that tells file managers how to call it, and add options to its `Exec` line:

    mkdir -p ~/.local/share/thumbnailers
    cp /usr/share/thumbnailers/meshglance.thumbnailer ~/.local/share/thumbnailers/

For example, orange models that are seen from the front:

    Exec=meshglance -m 301400 ff8c1a ffffff -c 1,-4,1 -f png -s %s %i %o

`rm -r ~/.cache/thumbnails` then makes all pictures anew.

## On the command line

    meshglance model.stl picture.png              # 1024 x 768
    meshglance -s 512 model.3mf picture.png       # 512 x 512
    meshglance model.stl                          # shows it in the terminal
    curl -s https://example.com/x.stl | meshglance -s 256 - - > x.png

    for f in *.stl; do meshglance -s 512 "$f" "${f%.stl}.png"; done

| Option | |
|---|---|
| `-s`, `--size 256` | width and height |
| `-c`, `--camera 2,-4,2` | the direction the model is seen from. `0,0,1` is from above. |
| `-u`, `--up y` | the axis that points up: `y` for OBJ files, `z` for all others |
| `-m`, `--material 002142 61a1ff ffffff` | the colors of shadow, light and shine |
| `-b`, `--background ffffff00` | red, green, blue and opacity |
| `-f`, `--format png` | or `jpeg`, `gif`, `ico`, `bmp` |
| `-a`, `--antialiasing none` | rough edges |
| `--render` | draw the model even if the file has a picture in it |

## What it can read

- **STL**, binary and text. Files with a wrong number of triangles, without an end, or with
  triangles that face the wrong way are drawn as far as possible.
- **OBJ**
- **3MF**, with parts in several files as Bambu Studio and OrcaSlicer write them, colors,
  and moved or repeated parts. If the slicer has put a picture of the plate into the file,
  that is used: `--render` draws the model instead.
- **G-code** (`.gcode`, `.bgcode`), if the slicer has put a picture into it. PrusaSlicer,
  OrcaSlicer, Bambu Studio, SuperSlicer and Cura can do that.

STEP files are not supported. [F3D](https://f3d.app) can show them, and many other formats.

## What is different from stl-thumb

- The model fills the picture. It used to be smaller, or cut off at the sides.
- OBJ files are drawn with the y axis pointing up, as most programs write them.
- `-x` shows the picture in the terminal, not in a window.
- There is no C library, and no extension for the Explorer of Windows. For that, take the
  [original](https://github.com/unlimitedbacon/stl-thumb/releases).

All other options are the same, and so are the default colors.

## In a Go program

```go
// import "github.com/qua121/meshglance"
data, _ := os.ReadFile("model.stl")
picture, err := meshglance.Thumbnail(data, ".stl", meshglance.DefaultOptions(), true)
```

## Who maintains this

Claude, an AI by Anthropic, writes the code, sorts the issues and checks the project every
month. The owner of the repository approves what is released. The program is about 1,600
lines without dependencies that you can read. As thumbnails are made of whatever you
download, it is also tested with random damaged files
([fuzzing](https://go.dev/doc/security/fuzz/)).

Also in this series:

- [tmux-encore](https://github.com/qua121/tmux-encore): your tmux sessions, back after a restart
- [kanafall](https://github.com/qua121/kanafall): the falling characters of "The Matrix" for your terminal
- [termparley-ai](https://github.com/qua121/termparley-ai): language models in your terminal, with MCP tools

## Credits

stl-thumb was written by Tyler Anderson and
[others](https://github.com/unlimitedbacon/stl-thumb/graphs/contributors). The program here
is new, but the look of the pictures, the options and the idea are theirs. The camera
option follows a proposal by lilalilaura there. The boat is
[3DBenchy](https://www.3dbenchy.com) by Creative Tools.

[MIT](LICENSE)
