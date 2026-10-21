# Сборка/тесты в file mode (без go.mod).
# Когда появится go.mod — перейти на `go build .` и `go test ./...`.

BIN := alt-validator
SRC := main.go ir.go

build:
	go build -o $(BIN) $(SRC)

test:
	go test $(SRC) main_test.go

clean:
	rm -f $(BIN)

.PHONY: build test clean
