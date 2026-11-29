package main

import "testing"

func codes(keys []Key) []KeyCode {
	out := make([]KeyCode, len(keys))
	for i, k := range keys {
		out[i] = k.Code
	}
	return out
}

func equalCodes(a, b []KeyCode) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestParseKeys(t *testing.T) {
	cases := []struct {
		in   string
		want []KeyCode
	}{
		{"\x1b[A", []KeyCode{keyUp}},
		{"\x1b[B", []KeyCode{keyDown}},
		{"\x1b[C", []KeyCode{keyRight}},
		{"\x1b[D", []KeyCode{keyLeft}},
		{"\x1b[H", []KeyCode{keyHome}},
		{"\x1b[F", []KeyCode{keyEnd}},
		{"\x1b[5~", []KeyCode{keyPgUp}},
		{"\x1b[6~", []KeyCode{keyPgDn}},
		{"\x1b[3~", []KeyCode{keyDelete}},
		{"\x1b[Z", []KeyCode{keyShiftTab}},
		{"\t", []KeyCode{keyTab}},
		{"\r", []KeyCode{keyEnter}},
		{"\x7f", []KeyCode{keyBackspace}},
		{"\x03", []KeyCode{keyCtrlC}},
		{"a", []KeyCode{keyChar}},
	}
	for _, c := range cases {
		if got := codes(parseKeys([]byte(c.in))); !equalCodes(got, c.want) {
			t.Errorf("parseKeys(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestParseKeysRunes(t *testing.T) {
	keys := parseKeys([]byte("qs"))
	if len(keys) != 2 || keys[0].Rune != 'q' || keys[1].Rune != 's' {
		t.Fatalf("keys = %+v", keys)
	}
}

func TestParseKeysPartial(t *testing.T) {
	// A lone trailing ESC is held back: it may be the start of a sequence.
	keys, rest := parseKeysPartial([]byte("h\x1b"))
	if len(keys) != 1 || keys[0].Rune != 'h' || string(rest) != "\x1b" {
		t.Fatalf("keys=%v rest=%q", keys, rest)
	}
	// Truncated CSI sequences are also held back.
	_, rest = parseKeysPartial([]byte("\x1b["))
	if string(rest) != "\x1b[" {
		t.Fatalf("rest = %q", rest)
	}
	// Complete input leaves nothing pending.
	keys, rest = parseKeysPartial([]byte("\x1b[Aq"))
	if len(keys) != 2 || keys[0].Code != keyUp || keys[1].Rune != 'q' || rest != nil {
		t.Fatalf("keys=%v rest=%q", keys, rest)
	}
}
