GO ?= go
export PATH := $(HOME)/go/bin:$(PATH)

.PHONY: test race eval proto tidy serve bench image kustomize

test:
	$(GO) test ./...

race:
	$(GO) test -race ./...

eval:
	$(GO) run ./cmd/gval eval -backend memory -corpus testdata/corpus -gold testdata/eval/gold.jsonl -gates eval/gates.yaml -out report.json

proto:
	protoc --go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		api/gval/v1/gval.proto

tidy:
	$(GO) mod tidy

serve:
	$(GO) run ./cmd/gval serve -backend memory -addr :9090

bench:
	$(GO) run ./cmd/gval bench -backend memory

image:
	docker build -t gval:local .

kustomize:
	sh deploy/k8s/check.sh
