package app

import (
	"encoding/hex"
	"testing"
)

func TestHasAVIFBrand(t *testing.T) {
	cases := []struct {
		name   string
		header string
		want   bool
	}{
		{"major brand", "0000001c667479706176696600000000617669666d6966316d696166", true},
		{"compatible brand", "00000014667479706d6966310000000061766973", true},
		{"generic MP4", "00000014667479706d7034320000000069736f6d", false},
		{"truncated", "0000001c667479706176696600000000", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b, err := hex.DecodeString(c.header)
			if err != nil {
				t.Fatal(err)
			}
			if got := hasAVIFBrand(b); got != c.want {
				t.Fatalf("hasAVIFBrand = %v, want %v", got, c.want)
			}
		})
	}
}
