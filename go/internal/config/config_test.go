package config

import (
	"testing"
	"time"
)

func TestParseTimeoutRejectsUnrepresentableValues(t *testing.T) {
	for _, raw := range []string{
		"1e-10",
		"0.0000000009",
		"9223372036.854776",
		"1e300",
		"NaN",
		"Inf",
		"0",
		"-1",
	} {
		t.Run(raw, func(t *testing.T) {
			if _, err := parseTimeout(map[string]string{TimeoutEnv: raw}); err == nil {
				t.Fatalf("parseTimeout(%q) accepted an unrepresentable timeout", raw)
			}
		})
	}
}

func TestParseTimeoutNanosecondBoundary(t *testing.T) {
	got, err := parseTimeout(map[string]string{TimeoutEnv: "0.000000001"})
	if err != nil {
		t.Fatalf("parseTimeout rejected one nanosecond: %v", err)
	}
	if got != time.Nanosecond {
		t.Fatalf("parseTimeout = %v, want %v", got, time.Nanosecond)
	}
}
