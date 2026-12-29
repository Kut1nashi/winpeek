package window

import (
	"testing"
)

func TestParseHWND(t *testing.T) {
	cases := []struct {
		in   string
		want uint64
		err  bool
	}{
		{"0x1A2B", 0x1A2B, false},
		{"0XFF", 0xFF, false},
		{"12345", 12345, false},
		{"0", 0, true},
		{"", 0, true},
		{"0xZZZZ", 0, true},
	}
	for _, tc := range cases {
		got, err := ParseHWND(tc.in)
		if (err != nil) != tc.err {
			t.Fatalf("ParseHWND(%q) err=%v wantErr=%v", tc.in, err, tc.err)
		}
		if got != tc.want {
			t.Fatalf("ParseHWND(%q)=%d want=%d", tc.in, got, tc.want)
		}
	}
}

func TestListWindowsLive(t *testing.T) {
	wins, err := List()
	if err != nil {
		t.Fatalf("List() failed: %v", err)
	}
	if len(wins) == 0 {
		t.Fatalf("expected at least 1 visible top-level window on desktop")
	}
	procResolved := 0
	for _, w := range wins {
		if w.HWND == 0 || w.HWNDHex == "" {
			t.Fatalf("invalid hwnd in %+v", w)
		}
		if w.Bounds.Width <= 0 || w.Bounds.Height <= 0 {
			t.Fatalf("invalid bounds in %+v", w)
		}
		if w.Process != "" {
			procResolved++
		}
	}
	if procResolved == 0 {
		t.Fatalf("expected at least one window with resolved process name")
	}
	t.Logf("Enumerated %d visible windows (%d with process names); sample=%q (%s, %dx%d)",
		len(wins), procResolved, wins[0].Title, wins[0].Process, wins[0].Bounds.Width, wins[0].Bounds.Height)
}
