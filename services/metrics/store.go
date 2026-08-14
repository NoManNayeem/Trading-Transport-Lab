package metrics

import (
	"bufio"
	"encoding/json"
	"os"
)

// WriteProcessed writes the aggregated result as pretty JSON (PRD §20:
// data/processed/EXP-*.json).
func WriteProcessed(path string, res Result) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

// RawWriter appends one JSON line per observed sample (PRD §20:
// data/raw/EXP-*.jsonl). Raw data is preserved separately from aggregates so
// experiments can be re-analysed later.
type RawWriter struct {
	f   *os.File
	bw  *bufio.Writer
	enc *json.Encoder
}

// NewRawWriter opens a JSONL file for raw samples.
func NewRawWriter(path string) (*RawWriter, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	bw := bufio.NewWriterSize(f, 1<<20)
	return &RawWriter{f: f, bw: bw, enc: json.NewEncoder(bw)}, nil
}

// rawSample is the on-disk shape of a raw observation.
type rawSample struct {
	Seq       uint64 `json:"seq"`
	Type      string `json:"type"`
	Channel   string `json:"channel"`
	Bytes     int    `json:"bytes"`
	LatencyNs int64  `json:"latency_ns"`
}

// Write appends one sample line.
func (w *RawWriter) Write(s Sample) error {
	if w == nil {
		return nil
	}
	return w.enc.Encode(rawSample{
		Seq: s.Seq, Type: s.Type.String(), Channel: s.Channel.String(),
		Bytes: s.Bytes, LatencyNs: s.LatencyNs,
	})
}

// Close flushes and closes the raw file.
func (w *RawWriter) Close() error {
	if w == nil {
		return nil
	}
	if err := w.bw.Flush(); err != nil {
		return err
	}
	return w.f.Close()
}
