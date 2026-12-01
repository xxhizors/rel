.PHONY: lint generate

# Lint the .proto files.
lint:
	buf lint

# Regenerate Go code into gen/go. Requires buf, protoc-gen-go,
# protoc-gen-go-grpc and protoc-gen-connect-go on PATH.
generate: lint
	buf generate
