GO ?= go
export GO111MODULE := off

.PHONY: all build validator executor xbps apt-rpm test clean

all: build

build: validator executor xbps apt-rpm

validator:
	cd alt-pm/validator && $(GO) build -o altval .

executor:
	cd alt-pm/executor && CGO_ENABLED=0 $(GO) build -o alt-executor .

xbps:
	cd alt-pm/backends/xbps && $(GO) build -o xbps-adapter adapter.go

apt-rpm:
	cd alt-pm/backends/apt-rpm && $(GO) build -o apt-rpm-adapter adapter.go

test: build
	cd alt-pm/validator && $(GO) test -v .
	cd alt-pm/executor && $(GO) test -v .
	cd alt-pm && bash tests/mock-integration.sh
	cd alt-pm && bash tests/mock-integration-apt-rpm.sh

clean:
	rm -f alt-pm/validator/altval
	rm -f alt-pm/executor/alt-executor
	rm -f alt-pm/backends/xbps/xbps-adapter
	rm -f alt-pm/backends/apt-rpm/apt-rpm-adapter
