package audit

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func testRecord(id uint64) Record {
	return Record{
		ID: id,
		Event: Event{
			Time:      time.Unix(1_700_000_000+int64(id), 0).UTC().Format(time.RFC3339Nano),
			RequestID: "req-1",
			Op:        "reveal",
			Caller:    "alice",
			CallerID:  "id-1",
			Project:   "payments",
			Secret:    "database",
			Decision:  "allow",
		},
	}
}

func TestListOptionsMatch(t *testing.T) {
	record := testRecord(5)
	if !(ListOptions{}).Match(record) {
		t.Fatal("empty filters must match")
	}
	if !(ListOptions{Op: "reveal", Decision: "allow", Caller: "alice", Project: "payments", Secret: "database"}).Match(record) {
		t.Fatal("matching filters rejected the record")
	}
	for name, opts := range map[string]ListOptions{
		"op":         {Op: "delete"},
		"decision":   {Decision: "deny"},
		"caller":     {Caller: "bob"},
		"caller id":  {CallerID: "id-2"},
		"project":    {Project: "billing"},
		"secret":     {Secret: "other"},
		"request id": {RequestID: "req-2"},
		"before id":  {BeforeID: 5},
	} {
		if opts.Match(record) {
			t.Fatalf("%s filter matched a non-matching record", name)
		}
	}

	from := time.Unix(1_700_000_000, 0).UTC()
	to := from.Add(10 * time.Second)
	if !(ListOptions{From: from, To: to}).Match(record) {
		t.Fatal("time range rejected the record")
	}
	if (ListOptions{From: to.Add(time.Second)}).Match(record) {
		t.Fatal("future from matched")
	}
	if (ListOptions{To: from.Add(-time.Second)}).Match(record) {
		t.Fatal("past to matched")
	}
}

func TestListOptionsNormalize(t *testing.T) {
	if got := (ListOptions{}).Normalize().Limit; got != DefaultListLimit {
		t.Fatalf("default limit = %d", got)
	}
	if got := (ListOptions{Limit: MaxListLimit + 1}).Normalize().Limit; got != MaxListLimit {
		t.Fatalf("max limit = %d", got)
	}
	if got := (ListOptions{Limit: 25}).Normalize().Limit; got != 25 {
		t.Fatalf("explicit limit = %d", got)
	}
}

func TestRecordJSONIsValueFreeAndFlattened(t *testing.T) {
	record := testRecord(7)
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	text := string(raw)
	for _, want := range []string{`"id":7`, `"op":"reveal"`, `"caller":"alice"`, `"decision":"allow"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("record %s missing %s", text, want)
		}
	}
	for _, forbidden := range []string{"value", "token", "key"} {
		if strings.Contains(strings.ToLower(text), forbidden) {
			t.Fatalf("record leaks %s: %s", forbidden, text)
		}
	}
}

func TestEventSourceScopeIsOptional(t *testing.T) {
	record := testRecord(8)
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(raw), "source_") {
		t.Fatalf("empty source scope must be omitted: %s", raw)
	}
	record.SourceProject = "payments"
	record.SourceEnv = "dev"
	record.SourceSecret = "database"
	raw, err = json.Marshal(record)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, want := range []string{
		`"source_project":"payments"`,
		`"source_env":"dev"`,
		`"source_secret":"database"`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("record %s missing %s", raw, want)
		}
	}
}
