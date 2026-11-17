TAGS := sqlite_fts5
BIN := zapgo

.PHONY: build run test vet smoke dist install clean

build:
	CGO_ENABLED=1 go build -tags $(TAGS) -o $(BIN) .

run:
	CGO_ENABLED=1 go run -tags $(TAGS) .

test:
	CGO_ENABLED=1 go test -tags $(TAGS) ./...

vet:
	CGO_ENABLED=1 go vet -tags $(TAGS) ./...

smoke:
	QT_QPA_PLATFORM=offscreen ZAPGO_SMOKE=1 ZAPGO_DATA_DIR=$(CURDIR)/.smoke \
		CGO_ENABLED=1 go run -tags $(TAGS) .

dist:
	mkdir -p dist
	CGO_ENABLED=1 go build -tags $(TAGS) -trimpath -ldflags "-s -w" -o dist/$(BIN) .
	cp packaging/zapgo.desktop dist/
	cp assets/zapgo.svg dist/
	cp assets/zapgo.png dist/
	@echo "Pacote em dist/: $(BIN), zapgo.desktop, zapgo.svg, zapgo.png"

install: dist
	mkdir -p $(HOME)/.local/bin $(HOME)/.local/share/applications $(HOME)/.local/share/zapgo \
		$(HOME)/.local/share/icons/hicolor/128x128/apps \
		$(HOME)/.local/share/icons/hicolor/64x64/apps \
		$(HOME)/.local/share/icons/hicolor/48x48/apps \
		$(HOME)/.local/share/icons/hicolor/32x32/apps \
		$(HOME)/.local/share/icons/hicolor/24x24/apps \
		$(HOME)/.local/share/icons/hicolor/16x16/apps
	install -m755 dist/$(BIN) $(HOME)/.local/bin/$(BIN)
	install -m644 dist/zapgo.svg $(HOME)/.local/share/zapgo/zapgo.svg
	install -m644 dist/zapgo.png $(HOME)/.local/share/icons/hicolor/128x128/apps/zapgo.png
	rsvg-convert -w 64 -h 64 dist/zapgo.svg -o $(HOME)/.local/share/icons/hicolor/64x64/apps/zapgo.png
	rsvg-convert -w 48 -h 48 dist/zapgo.svg -o $(HOME)/.local/share/icons/hicolor/48x48/apps/zapgo.png
	rsvg-convert -w 32 -h 32 dist/zapgo.svg -o $(HOME)/.local/share/icons/hicolor/32x32/apps/zapgo.png
	rsvg-convert -w 24 -h 24 dist/zapgo.svg -o $(HOME)/.local/share/icons/hicolor/24x24/apps/zapgo.png
	rsvg-convert -w 16 -h 16 dist/zapgo.svg -o $(HOME)/.local/share/icons/hicolor/16x16/apps/zapgo.png
	sed -e 's|^Exec=zapgo|Exec=$(HOME)/.local/bin/zapgo|' \
	    -e 's|^Icon=zapgo|Icon=$(HOME)/.local/share/zapgo/zapgo.svg|' \
	    dist/zapgo.desktop > $(HOME)/.local/share/applications/zapgo.desktop
	@command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -f -t $(HOME)/.local/share/icons/hicolor >/dev/null 2>&1 || true
	@command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database $(HOME)/.local/share/applications || true
	@echo "Instalado: ~/.local/bin/zapgo e menu de aplicações (ZapGo)"

clean:
	rm -f $(BIN)
	rm -rf .smoke dist
