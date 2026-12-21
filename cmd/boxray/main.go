// Command boxray scans a Linux machine and writes what runs on it as JSON.
package main

import (
	"context"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/ArthurTab/boxray/internal/cli"
)

func main() {
	// net/http logs there what a server sent out of turn. Nothing from the target
	// may reach the terminal unchecked.
	log.SetOutput(io.Discard)

	signals := []os.Signal{os.Interrupt, syscall.SIGTERM}
	if !signal.Ignored(syscall.SIGHUP) { // catching it would defeat nohup
		signals = append(signals, syscall.SIGHUP)
	}
	ctx, stop := signal.NotifyContext(context.Background(), signals...)
	context.AfterFunc(ctx, stop) // a second Ctrl-C kills boxray at once
	os.Exit(cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}
