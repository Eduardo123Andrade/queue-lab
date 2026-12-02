.PHONY: gen lint run check test

gen:            ## gera gen/ a partir de proto/ (rode depois de mudar o .proto)
	buf lint
	buf generate

run:            ## sobe o broker em :8080
	go run ./broker/cmd/broker

check:          ## make check C=01 [Q=1]
	go run ./lab/cmd/check $(C) $(if $(Q),--quick,)

test:           ## seus testes (go test) do broker, com race detector
	go test -race ./broker/...
