package driver

import (
	"testing"
	"time"
)

func TestLocationAge(t *testing.T) {
	now := time.Now()
	for age, want := range map[time.Duration]bool{-1: false, 0: true, 29999 * time.Millisecond: true, 30 * time.Second: true, 30001 * time.Millisecond: false} {
		p := Position{ObservedAt: now.Add(-age)}
		if p.Fresh(now, 30*time.Second) != want {
			t.Errorf("age %v: want eligible=%v", age, want)
		}
	}
}
