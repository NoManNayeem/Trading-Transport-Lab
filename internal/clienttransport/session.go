// Package clienttransport is the client side of the three benchmark transports,
// mirroring internal/gwtransport. The headless load client uses it to drive
// identical workloads over every transport (PRD §32). Because client and
// gateway run on the same host, the monotonic clock is shared and one-way
// latency is measured directly (PRD §14).
package clienttransport

import (
	pb "github.com/tradingtransportlab/ttl/packages/protocol/genpb/ttl/v1"
)

// Conn is a client connection over any transport.
type Conn interface {
	SendStream(env *pb.Envelope) error
	SendDatagram(env *pb.Envelope) error
	Recv() (*pb.Envelope, error)
	Close() error
	Kind() string
}
