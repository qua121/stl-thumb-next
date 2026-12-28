# Changelog

Numbers are issues and pull requests of
[unlimitedbacon/stl-thumb](https://github.com/unlimitedbacon/stl-thumb/issues).

### 1.0.0, 2026-12-26

The first release of meshglance: what stl-thumb does, written anew without OpenGL. The
options and colors are those of stl-thumb 0.5. The command is `meshglance`.

- Draws with the processor. It needs no graphics driver, no screen and no library.
  (55, 58, 94, 116, 117, 118, 121, 123, 125, 132, 133, 134)
- Works in GNOME's sandbox without `xvfb-run`, and in Dolphin without an extra package.
  (117, 118, 127, 132)
- Damaged STL files are drawn as far as possible. (111)
- 3MF files with parts in several files, as Bambu Studio writes them, and colors. The
  picture of the slicer is used if there is one. (93, 130)
- Pictures from G-code files.
- New options `--camera` and `--up`. (18, 78, 104)
- Without the name of a picture, or with `-x`, the model is shown in the terminal.
- The model fills the picture and is never cut off.
- Packages for Fedora and openSUSE, and programs for macOS and for Windows on ARM.
  (14, 90, 122, 126)

Not included: the C library, and thumbnails in the Explorer of Windows.
