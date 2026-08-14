// Package wire handles envelope (de)serialization and stream framing shared by
// every transport, so all three benchmark the SAME encoding (PRD §32).
package wire

import (
	"encoding/binary"
	"fmt"
	"io"

	pb "github.com/tradingtransportlab/ttl/packages/protocol/genpb/ttl/v1"
	"google.golang.org/protobuf/proto"
)

// MaxFrameBytes bounds a single framed message to guard against corrupt or
// hostile length prefixes on byte-stream transports.
const MaxFrameBytes = 16 << 20 // 16 MiB

// Marshal encodes an envelope to its Protobuf wire bytes.
func Marshal(env *pb.Envelope) ([]byte, error) {
	return proto.Marshal(env)
}

// Unmarshal decodes Protobuf wire bytes into a new envelope.
func Unmarshal(b []byte) (*pb.Envelope, error) {
	env := &pb.Envelope{}
	if err := proto.Unmarshal(b, env); err != nil {
		return nil, err
	}
	return env, nil
}

// WriteFrame writes a length-prefixed envelope to a byte stream (WebTransport
// bidirectional streams). Message-oriented transports (WebSocket binary frames,
// WebRTC DataChannel messages, WebTransport datagrams) preserve message
// boundaries themselves and use Marshal/Unmarshal directly instead.
func WriteFrame(w io.Writer, env *pb.Envelope) error {
	b, err := Marshal(env)
	if err != nil {
		return err
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(b)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

// ReadFrame reads one length-prefixed envelope from a byte stream.
func ReadFrame(r io.Reader) (*pb.Envelope, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n > MaxFrameBytes {
		return nil, fmt.Errorf("wire: frame too large: %d bytes", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return Unmarshal(buf)
}
