package main

import (
	"os"
	"time"
)

// KeyCode enumerates non-printable keys. Printable input arrives as
// keyChar with the rune attached, so the app can decide what "q" means.
type KeyCode int

const (
	keyNone KeyCode = iota
	keyChar
	keyEsc
	keyCtrlC
	keyUp
	keyDown
	keyLeft
	keyRight
	keyPgUp
	keyPgDn
	keyHome
	keyEnd
	keyEnter
	keyBackspace
	keyTab
	keyShiftTab
	keyDelete
	keyF1
)

// Key is one decoded key press.
type Key struct {
	Code KeyCode
	Rune rune
}

// escTimeout is how long a lone ESC byte waits for the rest of a sequence.
const escTimeout = 30 * time.Millisecond

// readKeys turns terminal bytes into Key values. Escape sequences for arrows,
// PgUp/PgDn, Home/End and F1 are decoded, and a lone ESC is disambiguated
// from the start of a sequence with a short timeout.
func readKeys(f *os.File, out chan<- Key) {
	chunks := make(chan []byte)
	go func() {
		defer close(chunks)
		buf := make([]byte, 256)
		for {
			n, err := f.Read(buf)
			if err != nil || n == 0 {
				return
			}
			chunk := make([]byte, n)
			copy(chunk, buf[:n])
			chunks <- chunk
		}
	}()

	var pending []byte
	var timeout <-chan time.Time

	for {
		select {
		case chunk, ok := <-chunks:
			if !ok {
				for _, k := range parseKeys(pending) {
					out <- k
				}
				return
			}
			data := append(pending, chunk...)
			pending = nil
			keys, rest := parseKeysPartial(data)
			for _, k := range keys {
				out <- k
			}
			if len(rest) > 0 {
				pending = rest
				timeout = time.After(escTimeout)
			} else {
				timeout = nil
			}
		case <-timeout:
			for _, k := range parseKeys(pending) {
				out <- k
			}
			pending = nil
			timeout = nil
		}
	}
}

// parseKeys decodes a complete byte chunk.
func parseKeys(b []byte) []Key {
	keys, _ := parseKeysPartial(b)
	return keys
}

// parseKeysPartial decodes bytes and returns a trailing incomplete escape
// sequence (if any) for the caller to retry later.
func parseKeysPartial(b []byte) ([]Key, []byte) {
	var keys []Key
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch c {
		case 0x1b:
			if i+1 >= len(b) {
				return keys, b[i:] // might be Esc, might be a sequence
			}
			if b[i+1] != '[' && b[i+1] != 'O' {
				keys = append(keys, Key{Code: keyEsc})
				continue
			}
			j := i + 2
			for j < len(b) && b[j] >= 0x30 && b[j] <= 0x3f {
				j++ // parameters
			}
			for j < len(b) && b[j] >= 0x20 && b[j] <= 0x2f {
				j++ // intermediates
			}
			if j >= len(b) {
				return keys, b[i:]
			}
			final := b[j]
			params := string(b[i+2 : j])
			switch final {
			case 'A':
				keys = append(keys, Key{Code: keyUp})
			case 'B':
				keys = append(keys, Key{Code: keyDown})
			case 'C':
				keys = append(keys, Key{Code: keyRight})
			case 'D':
				keys = append(keys, Key{Code: keyLeft})
			case 'H':
				keys = append(keys, Key{Code: keyHome})
			case 'F':
				keys = append(keys, Key{Code: keyEnd})
			case 'Z':
				keys = append(keys, Key{Code: keyShiftTab})
			case 'P':
				keys = append(keys, Key{Code: keyF1})
			case '~':
				switch params {
				case "1", "7":
					keys = append(keys, Key{Code: keyHome})
				case "4", "8":
					keys = append(keys, Key{Code: keyEnd})
				case "3":
					keys = append(keys, Key{Code: keyDelete})
				case "5":
					keys = append(keys, Key{Code: keyPgUp})
				case "6":
					keys = append(keys, Key{Code: keyPgDn})
				}
			}
			i = j
		case 0x03:
			keys = append(keys, Key{Code: keyCtrlC})
		case '\t':
			keys = append(keys, Key{Code: keyTab})
		case '\r', '\n':
			keys = append(keys, Key{Code: keyEnter})
		case 0x7f, 0x08:
			keys = append(keys, Key{Code: keyBackspace})
		default:
			if c >= 0x20 && c < 0x7f {
				keys = append(keys, Key{Code: keyChar, Rune: rune(c)})
			}
		}
	}
	return keys, nil
}
