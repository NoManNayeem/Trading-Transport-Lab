// Package control defines the in-band CONTROL messages the data-plane client
// and gateway exchange to start a run and report totals. These ride the
// transport-under-test as CONTROL envelopes but are not part of the measured
// workload; the control PLANE (experiment lifecycle) is separate REST (PRD §27).
package control

import "encoding/json"

// StartMsg is sent by the client to ask the gateway to begin generating a named
// workload profile for the given experiment.
type StartMsg struct {
	ExperimentID string `json:"experiment_id"`
	Profile      string `json:"profile"`
}

// DoneMsg is sent by the gateway when the workload is exhausted, carrying the
// per-stream sent counts so the client can compute loss accurately even when
// the final messages were dropped.
type DoneMsg struct {
	TotalSent uint64            `json:"total_sent"`
	Sent      map[string]uint64 `json:"sent"` // key: "TYPE|CHANNEL"
}

func (m StartMsg) Encode() []byte { b, _ := json.Marshal(m); return b }
func (m DoneMsg) Encode() []byte  { b, _ := json.Marshal(m); return b }

// DecodeStart parses a StartMsg payload.
func DecodeStart(b []byte) (StartMsg, error) {
	var m StartMsg
	err := json.Unmarshal(b, &m)
	return m, err
}

// DecodeDone parses a DoneMsg payload.
func DecodeDone(b []byte) (DoneMsg, error) {
	var m DoneMsg
	err := json.Unmarshal(b, &m)
	return m, err
}
