package main

import (
	"os"
	"os/signal"
	"syscall"
)

// notifyQuit wires SIGINT/SIGTERM into the given channel (kept separate so
// runPlain stays testable and small).
func notifyQuit(ch chan os.Signal) {
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
}
