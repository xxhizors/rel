.PHONY: lint generate

# Lint the .proto files.
lint:
	buf lint

# Regenerate Go code into gen/go. Requires buf, protoc-gen-go and
# protoc-gen-go-grpc on PATH.
generate: lint
	buf generate
