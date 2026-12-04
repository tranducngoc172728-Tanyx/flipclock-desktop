package main

import "testing"

func TestLayout(t *testing.T) {
	for _, s := range [][2]int32{{1920, 1080}, {1366, 768}, {3840, 2160}, {1080, 1920}, {800, 600}} {
		c, d := layout(s[0], s[1])
		for i, r := range c {
			if r.Left < 0 || r.Top < 0 || r.Right > s[0] || r.Bottom > s[1] || r.w() <= 0 || r.h() <= 0 {
				t.Fatal(s, r)
			}
			if i > 0 && intersects(c[i-1], r) {
				t.Fatal("overlap")
			}
		}
		if d.Top < c[0].Bottom || d.Bottom > s[1] {
			t.Fatal("date", s, d)
		}
	}
}
func TestClock(t *testing.T) {
	if dateLabel(4, 12, 2026, 5) != "Thứ sáu  •  04/12/2026" {
		t.Fatal("date")
	}
	if nextTick(0) != 1012 || nextTick(999) != 13 {
		t.Fatal("timer")
	}
	if !shouldKeepAwake(true, 1) || shouldKeepAwake(true, 0) || shouldKeepAwake(true, 255) || shouldKeepAwake(false, 1) {
		t.Fatal("power")
	}
}
