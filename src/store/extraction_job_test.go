package store

import (
	"testing"
	"time"
)

func TestExtractionJobIsStuck_OnlyWhenProcessingWithoutRecentHeartbeat(t *testing.T) {
	tests := []struct {
		status string
		age    time.Duration
		want   bool
	}{
		{"processing", 6 * time.Minute, true},
		{"processing", 4 * time.Minute, false},
		{"failed", time.Hour, false},
		{"pending", time.Hour, false},
		{"completed", time.Hour, false},
	}
	for _, tt := range tests {
		job := ExtractionJob{Status: tt.status, UpdatedAt: time.Now().Add(-tt.age)}
		if got := job.IsStuck(); got != tt.want {
			t.Errorf("%s, silent for %v: IsStuck() = %v, want %v", tt.status, tt.age, got, tt.want)
		}
	}
}
