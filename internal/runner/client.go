package runner

import (
	"context"
	"fmt"
	"strings"

	"github.com/tradingtransportlab/ttl/internal/clienttransport"
	"github.com/tradingtransportlab/ttl/internal/clock"
	"github.com/tradingtransportlab/ttl/internal/control"
	pb "github.com/tradingtransportlab/ttl/packages/protocol/genpb/ttl/v1"
	"github.com/tradingtransportlab/ttl/services/metrics"
)

// parseSentKey turns a "TYPE|CHANNEL" done-message key into a metrics.Key.
func parseSentKey(k string) (metrics.Key, bool) {
	parts := strings.SplitN(k, "|", 2)
	if len(parts) != 2 {
		return metrics.Key{}, false
	}
	t, ok1 := pb.MessageType_value[parts[0]]
	c, ok2 := pb.Channel_value[parts[1]]
	if !ok1 || !ok2 {
		return metrics.Key{}, false
	}
	return metrics.Key{Type: pb.MessageType(t), Channel: pb.Channel(c)}, true
}

// RunClient sends START, measures one-way latency for every received message on
// the shared monotonic clock, and finalizes metrics on DONE. If raw is non-nil,
// each sample is also written to the raw JSONL sink.
func RunClient(ctx context.Context, conn clienttransport.Conn, experimentID, profile string, raw *metrics.RawWriter) (metrics.Result, error) {
	start := control.StartMsg{ExperimentID: experimentID, Profile: profile}
	startEnv := pb.Envelope_builder{
		ExperimentId: experimentID,
		MessageType:  pb.MessageType_MESSAGE_TYPE_CONTROL,
		TSendNs:      clock.MonotonicNs(),
		Payload:      start.Encode(),
	}.Build()
	if err := conn.SendStream(startEnv); err != nil {
		return metrics.Result{}, err
	}

	rec := metrics.NewRecorder()
	var firstNs, lastNs int64

	for {
		if ctx.Err() != nil {
			return metrics.Result{}, ctx.Err()
		}
		env, err := conn.Recv()
		if err != nil {
			return metrics.Result{}, fmt.Errorf("recv over %s: %w (type %T)", conn.Kind(), err, err)
		}
		if env.GetMessageType() == pb.MessageType_MESSAGE_TYPE_CONTROL {
			done, derr := control.DecodeDone(env.GetPayload())
			if derr != nil {
				continue // not a DONE control
			}
			sentMap := make(map[metrics.Key]uint64, len(done.Sent))
			for k, v := range done.Sent {
				if key, ok := parseSentKey(k); ok {
					sentMap[key] = v
				}
			}
			durationNs := lastNs - firstNs
			if durationNs <= 0 {
				durationNs = 1
			}
			res := rec.Finalize(sentMap, durationNs)
			res.ExperimentID = experimentID
			res.Transport = conn.Kind()
			res.Profile = profile
			res.ClockSync = "true_one_way"
			res.ClientKind = "headless-go"
			return res, nil
		}

		now := clock.MonotonicNs()
		if firstNs == 0 {
			firstNs = now
		}
		lastNs = now
		lat := now - env.GetTSendNs()
		s := metrics.Sample{
			Seq:       env.GetSequenceNumber(),
			Type:      env.GetMessageType(),
			Channel:   env.GetChannel(),
			Bytes:     len(env.GetPayload()),
			LatencyNs: lat,
		}
		rec.Observe(s)
		_ = raw.Write(s)
	}
}
