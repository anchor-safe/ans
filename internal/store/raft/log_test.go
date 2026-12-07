package raft

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestRaftLogWriterRoutesLevels(t *testing.T) {
	var buf bytes.Buffer
	writer := raftLogWriter{logger: slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))}
	if _, err := writer.Write([]byte("raft: heartbeat failed")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if !strings.Contains(buf.String(), `"level":"WARN"`) || !strings.Contains(buf.String(), "heartbeat failed") {
		t.Fatalf("warn log = %s", buf.String())
	}
	buf.Reset()
	if _, err := writer.Write([]byte("raft: state follower")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if !strings.Contains(buf.String(), `"level":"DEBUG"`) {
		t.Fatalf("debug log = %s", buf.String())
	}
}
