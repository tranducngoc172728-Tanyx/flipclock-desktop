package main

import "fmt"

type rect struct{ Left, Top, Right, Bottom int32 }

func (r rect) w() int32 { return r.Right - r.Left }
func (r rect) h() int32 { return r.Bottom - r.Top }
func intersects(a, b rect) bool {
	return a.Left < b.Right && a.Right > b.Left && a.Top < b.Bottom && a.Bottom > b.Top
}
func min(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}
func max(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}
func layout(w, h int32) ([3]rect, rect) {
	var cards [3]rect
	cw := max(1, min(w*25/100, h*34/100))
	ch := max(1, cw*109/100)
	gap := max(1, cw*8/100)
	x := (w - 3*cw - 2*gap) / 2
	y := (h-ch)/2 - h*3/100
	for i := range cards {
		left := x + int32(i)*(cw+gap)
		cards[i] = rect{left, y, left + cw, y + ch}
	}
	return cards, rect{0, y + ch + max(5, ch/10), w, y + ch + max(5, ch/10) + max(20, ch/6)}
}
func dateLabel(day, month, year, weekday uint16) string {
	days := []string{"Chủ nhật", "Thứ hai", "Thứ ba", "Thứ tư", "Thứ năm", "Thứ sáu", "Thứ bảy"}
	d := ""
	if int(weekday) < len(days) {
		d = days[weekday] + "  •  "
	}
	return fmt.Sprintf("%s%02d/%02d/%04d", d, day, month, year)
}
func nextTick(ms uint16) uint32                  { return uint32(1000-ms) + 12 }
func shouldKeepAwake(enabled bool, ac byte) bool { return enabled && ac == 1 }
