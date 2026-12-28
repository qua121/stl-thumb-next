PREFIX ?= /usr/local
VERSION ?= $(shell git describe --tags --always 2>/dev/null)

meshglance: *.go cmd/meshglance/*.go go.mod
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o $@ ./cmd/meshglance

install: meshglance
	install -d "$(DESTDIR)$(PREFIX)/bin" "$(DESTDIR)$(PREFIX)/share/thumbnailers"
	install -m 755 meshglance "$(DESTDIR)$(PREFIX)/bin/meshglance"
	install -m 644 packaging/meshglance.thumbnailer "$(DESTDIR)$(PREFIX)/share/thumbnailers/meshglance.thumbnailer"

uninstall:
	rm -f "$(DESTDIR)$(PREFIX)/bin/meshglance" "$(DESTDIR)$(PREFIX)/share/thumbnailers/meshglance.thumbnailer"

check:
	go vet ./...
	go test ./...

clean:
	rm -f meshglance

.PHONY: install uninstall check clean
