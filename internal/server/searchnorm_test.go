package server

import "testing"

func TestSearchScore(t *testing.T) {
	q := normSearch("Shingeki no Kyōjin!!")
	if q != "shingeki no kyojin" {
		t.Fatal(q)
	}
	cases := []struct {
		title, q string
		min, max float64
	}{
		{"Shingeki no Kyojin", "shingeki no kyojin", 100, 100},
		{"One Piece", "onepiece", 75, 75},
		{"One Piece: Party", "one piece", 80, 90},
		{"Berserk", "bersrek", 30, 50},
		{"Naruto", "bleach", 0, 0},
	}
	for _, c := range cases {
		got := searchScore(c.title, normSearch(c.q))
		if got < c.min || got > c.max {
			t.Errorf("%q ~ %q = %v, want %v..%v", c.title, c.q, got, c.min, c.max)
		}
	}
}
