.PHONY: build test run clean

build:
	go build -o wp-autoposter .

test:
	go test ./... -v

run: build
	./wp-autoposter config.yaml

clean:
	rm -f wp-autoposter wp-autoposter-linux

build-linux:
	GOOS=linux GOARCH=amd64 go build -o wp-autoposter-linux .
