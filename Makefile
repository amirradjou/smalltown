.PHONY: build test lint run picture

build:
	go build -o bin/smalltown ./cmd/smalltown

test:
	go test ./...

lint:
	gofmt -l . && test -z "$$(gofmt -l .)"
	go vet ./...

run: build
	./bin/smalltown run

# The README picture: day 2 of a scripted run with one director event, drawn
# from the run's own event log. The PNG step needs Chrome or Chromium.
CHROME ?= $(shell command -v google-chrome || command -v chromium-browser || command -v chromium)
picture: build
	./bin/smalltown run --seed 3 --days 2 --event "2 12:00 @bridge A barge runs aground." --out runs/picture > /dev/null
	go run ./tools/timeline -day 2 runs/picture > docs/timeline.svg
	"$(CHROME)" --headless=new --disable-gpu --hide-scrollbars --force-device-scale-factor=2 \
		--window-size=1200,$$(grep -o 'height="[0-9]*"' docs/timeline.svg | head -1 | tr -dc 0-9) \
		--screenshot=docs/timeline.png "file://$(CURDIR)/docs/timeline.svg" 2>/dev/null
