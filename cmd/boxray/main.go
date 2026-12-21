// Command boxray scans a Linux machine and writes what runs on it as JSON.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/ArthurTab/boxray/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	context.AfterFunc(ctx, stop) // a second Ctrl-C kills boxray at once
	os.Exit(cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}
