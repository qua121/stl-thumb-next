PREFIX ?= /usr/local
VERSION ?= $(shell git describe --tags --always 2>/dev/null)

stl-thumb: *.go cmd/stl-thumb/*.go go.mod
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o $@ ./cmd/stl-thumb

install: stl-thumb
	install -d "$(DESTDIR)$(PREFIX)/bin" "$(DESTDIR)$(PREFIX)/share/thumbnailers"
	install -m 755 stl-thumb "$(DESTDIR)$(PREFIX)/bin/stl-thumb"
	install -m 644 packaging/stl-thumb.thumbnailer "$(DESTDIR)$(PREFIX)/share/thumbnailers/stl-thumb.thumbnailer"

uninstall:
	rm -f "$(DESTDIR)$(PREFIX)/bin/stl-thumb" "$(DESTDIR)$(PREFIX)/share/thumbnailers/stl-thumb.thumbnailer"

check:
	go vet ./...
	go test ./...

clean:
	rm -f stl-thumb

.PHONY: install uninstall check clean
