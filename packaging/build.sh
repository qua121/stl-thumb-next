#!/usr/bin/env bash
# Makes everything that belongs to a release: packaging/build.sh VERSION
# Needs Go, and dpkg-deb and rpmbuild for the packages.
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:?which version?}
name=stl-thumb-next
export CGO_ENABLED=0 SOURCE_DATE_EPOCH="${SOURCE_DATE_EPOCH:-$(git log -1 --format=%ct)}"
umask 022
rm -rf dist
mkdir -p dist
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

build() { # OS ARCH ARM OUTPUT
	GOOS=$1 GOARCH=$2 GOARM=$3 go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$4" ./cmd/stl-thumb
}

for target in linux/amd64 linux/arm64 linux/arm darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
	os=${target%/*} arch=${target#*/}
	folder=$name-$version-$os-$arch
	mkdir "$work/$folder"
	if [ "$os" = windows ]; then
		build "$os" "$arch" "" "$work/$folder/stl-thumb.exe"
	else
		build "$os" "$arch" 7 "$work/$folder/stl-thumb"
	fi
	cp README.md LICENSE CHANGELOG.md "$work/$folder/"
	[ "$os" = linux ] && cp packaging/stl-thumb.thumbnailer packaging/stl-thumb-next.xml "$work/$folder/"
	if [ "$os" = windows ]; then
		(cd "$work" && TZ=UTC find "$folder" -exec touch -d "@$SOURCE_DATE_EPOCH" {} + && zip -qrX "$OLDPWD/dist/$folder.zip" "$folder")
	else
		tar -C "$work" --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$SOURCE_DATE_EPOCH" -cf - "$folder" | gzip -9n >"dist/$folder.tar.gz"
	fi
done

files() { # puts what is installed into a folder: ARCH FOLDER
	install -Dm 755 "$work/$name-$version-linux-$1/stl-thumb" "$2/usr/bin/stl-thumb"
	install -Dm 644 packaging/stl-thumb.thumbnailer "$2/usr/share/thumbnailers/stl-thumb.thumbnailer"
	install -Dm 644 packaging/stl-thumb-next.xml "$2/usr/share/mime/packages/stl-thumb-next.xml"
	install -Dm 644 LICENSE "$2/usr/share/doc/$name/copyright"
}
summary='Pictures of STL, OBJ, 3MF and G-code files for file managers'

for pair in amd64/amd64 arm64/arm64 arm/armhf; do
	root=$work/deb-${pair#*/}
	files "${pair%/*}" "$root"
	mkdir "$root/DEBIAN"
	cat >"$root/DEBIAN/control" <<END
Package: $name
Version: $version
Architecture: ${pair#*/}
Maintainer: The stl-thumb-next contributors
Homepage: https://github.com/@OWNER@/stl-thumb-next
Installed-Size: $(du -sk "$root/usr" | cut -f1)
Section: graphics
Priority: optional
Provides: stl-thumb
Conflicts: stl-thumb
Replaces: stl-thumb
Description: $summary
 One small program that needs neither a graphics card nor OpenGL.
END
	dpkg-deb --root-owner-group -Zxz --build "$root" "dist/${name}_${version}_${pair#*/}.deb" >/dev/null
done

if command -v rpmbuild >/dev/null; then
	for pair in amd64/x86_64 arm64/aarch64; do
		root=$work/rpm-${pair#*/}
		files "${pair%/*}" "$root"
		cat >"$work/package.spec" <<END
Name: $name
Version: ${version//-/\~}
Release: 1
Summary: $summary
License: MIT
URL: https://github.com/@OWNER@/stl-thumb-next
Provides: stl-thumb = %{version}
Conflicts: stl-thumb
AutoReqProv: no
%description
One small program that needs neither a graphics card nor OpenGL.
%files
/usr/bin/stl-thumb
/usr/share/thumbnailers/stl-thumb.thumbnailer
/usr/share/mime/packages/stl-thumb-next.xml
%doc /usr/share/doc/$name/copyright
END
		rpmbuild -bb --quiet --target "${pair#*/}" --buildroot "$root" \
			--define "_rpmdir $PWD/dist" --define "_rpmfilename %{NAME}-%{VERSION}.%{ARCH}.rpm" --define "_topdir $work/rpm" \
			--define "__strip /bin/true" --define "_build_id_links none" --define "debug_package %{nil}" "$work/package.spec"
	done
fi
(cd dist && sha256sum -- * >SHA256SUMS)
ls -l dist
