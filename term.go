package main

import (
	"os"
	"syscall"
	"unsafe"
)

// Linux ioctl request numbers for termios handling (amd64/arm64/386).
const (
	tcgets     = 0x5401
	tcsets     = 0x5402
	tiocgwinsz = 0x5413
)

type winsize struct {
	Row    uint16
	Col    uint16
	Xpixel uint16
	Ypixel uint16
}

func ioctl(fd int, req uintptr, arg unsafe.Pointer) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(arg))
	if errno != 0 {
		return errno
	}
	return nil
}

// termState keeps the original terminal attributes so we can restore them.
type termState struct {
	fd  int
	old syscall.Termios
}

// makeRaw puts the terminal into raw mode: no line buffering, no echo,
// no signal generation (we handle Ctrl+C ourselves).
func makeRaw(fd int) (*termState, error) {
	var old syscall.Termios
	if err := ioctl(fd, tcgets, unsafe.Pointer(&old)); err != nil {
		return nil, err
	}
	raw := old
	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP |
		syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Oflag &^= syscall.OPOST
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cflag &^= syscall.CSIZE | syscall.PARENB
	raw.Cflag |= syscall.CS8
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0
	if err := ioctl(fd, tcsets, unsafe.Pointer(&raw)); err != nil {
		return nil, err
	}
	return &termState{fd: fd, old: old}, nil
}

// restore puts the terminal back to its original state.
func (t *termState) restore() {
	if t == nil {
		return
	}
	_ = ioctl(t.fd, tcsets, unsafe.Pointer(&t.old))
}

// termSize returns the terminal width and height in cells.
func termSize(fd int) (w, h int, err error) {
	var ws winsize
	if err := ioctl(fd, tiocgwinsz, unsafe.Pointer(&ws)); err != nil {
		return 0, 0, err
	}
	return int(ws.Col), int(ws.Row), nil
}

// isTTY reports whether f refers to a terminal.
func isTTY(f *os.File) bool {
	var buf [64]byte
	return ioctl(int(f.Fd()), tcgets, unsafe.Pointer(&buf[0])) == nil
}

// ANSI escape sequences used by the UI.
const (
	escReset  = "\x1b[0m"
	escAltOn  = "\x1b[?1049h"
	escAltOff = "\x1b[?1049l"
	escHideCu = "\x1b[?25l"
	escShowCu = "\x1b[?25h"
	escHome   = "\x1b[H"
	escClrEnd = "\x1b[K"
	escClrAll = "\x1b[2J"
)
