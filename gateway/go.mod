module rel/gateway

go 1.26.0

replace (
	rel/contracts => ../contracts
	rel/pkg => ../pkg
)

require (
	connectrpc.com/connect v1.21.1
	google.golang.org/grpc v1.78.0
	rel/contracts v0.0.0-00010101000000-000000000000
)

require (
	golang.org/x/net v0.60.0 // indirect
	golang.org/x/sys v0.48.0 // indirect
	golang.org/x/text v0.42.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260817212433-ac3dfec99bb1 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)
