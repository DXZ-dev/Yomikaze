package app

import (
	"testing"
	"time"
)

func TestReconnectBackoff(t *testing.T) {
	cases := map[int]time.Duration{0: time.Minute, 1: time.Minute, 2: 2 * time.Minute, 3: 5 * time.Minute, 5: 30 * time.Minute, 99: 30 * time.Minute}
	for n, want := range cases {
		if got := reconnectBackoff(n); got != want {
			t.Errorf("fails=%d: got %v want %v", n, got, want)
		}
	}
}
