package logging

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func TestJSONHandler(t *testing.T) {
	buffer := &bytes.Buffer{}
	New("info", "json", buffer).Info("application created", slog.String("app", "api"))

	var record map[string]any
	if err := json.Unmarshal(buffer.Bytes(), &record); err != nil {
		t.Fatalf("output is not valid json: %v", err)
	}
	if record["msg"] != "application created" || record["app"] != "api" {
		t.Errorf("record = %v", record)
	}
}

func TestTextHandler(t *testing.T) {
	buffer := &bytes.Buffer{}
	New("info", "text", buffer).Info("started")

	if !strings.Contains(buffer.String(), "msg=started") {
		t.Errorf("output = %q", buffer.String())
	}
}

func TestLevelFiltering(t *testing.T) {
	buffer := &bytes.Buffer{}
	logger := New("warn", "text", buffer)

	logger.Info("hidden")
	if buffer.Len() != 0 {
		t.Errorf("info records should be filtered: %q", buffer.String())
	}

	logger.Warn("visible")
	if !strings.Contains(buffer.String(), "visible") {
		t.Error("warn records should be emitted")
	}
}

func TestLevelParsing(t *testing.T) {
	if parseLevel("DEBUG") != slog.LevelDebug {
		t.Error("level parsing should ignore case")
	}
	if parseLevel("verbose") != slog.LevelInfo {
		t.Error("unknown levels should fall back to info")
	}
}
