package cli

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"github.com/ArthurTab/boxray/internal/store"
	"github.com/ArthurTab/boxray/internal/ui"
)

func runUI(ctx context.Context, args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("boxray ui", flag.ContinueOnError)
	fs.SetOutput(stderr)
	noOpen := fs.Bool("no-open", false, "only print the address, do not open a browser")
	port := fs.Uint("port", 0, "listen on this `port` of 127.0.0.1; 0 picks a free one")
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return exitOK
	} else if err != nil {
		return exitUsage
	}
	if fs.NArg() > 1 || *port > 65535 {
		logf(stderr, "usage: boxray ui [flags] [result.json]")
		return exitUsage
	}
	var scan []byte
	if fs.NArg() == 1 {
		var err error
		if scan, err = readScan(fs.Arg(0)); err != nil {
			logf(stderr, "%v", err)
			return exitNoResult
		}
	}

	saved, err := store.Open()
	if err != nil {
		logf(stderr, "%v", err)
		return exitNoResult
	}

	listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.FormatUint(uint64(*port), 10)))
	if err != nil {
		logf(stderr, "%v", err)
		return exitNoResult
	}
	// The scans that the page started end with the server.
	ctx, cancel := context.WithCancel(ctx)
	page := ui.New(ctx, ui.Options{Token: rand.Text(), Scan: scan, Store: saved, Run: scanMachine})
	defer page.Wait()
	defer cancel()
	address := "http://" + listener.Addr().String()
	logf(stderr, "listening at %s/%s/ (Ctrl-C to stop)", address, page.Token)
	if !*noOpen && os.Geteuid() != 0 { // a browser must not run as root
		openBrowser(address + page.OpenPath())
	}

	server := &http.Server{Handler: page, ReadHeaderTimeout: 5 * time.Second}
	stop := context.AfterFunc(ctx, func() { _ = server.Close() })
	defer stop()
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		logf(stderr, "%v", err)
		return exitNoResult
	}
	return exitOK
}

// scanMachine runs "boxray scan --save" as a person would. Nobody can answer a
// question there, so it has no terminal: ssh and sudo fail instead of asking.
func scanMachine(ctx context.Context, name, host string, sudo bool, stderr io.Writer) error {
	program, err := os.Executable()
	if err != nil {
		return err
	}
	args := []string{"scan", "--save", name, "--sudo=" + strconv.FormatBool(sudo)}
	if host != "" {
		args = append(args, "--host", host)
	}
	c := exec.CommandContext(ctx, program, args...)
	c.Env = append(os.Environ(), "SSH_ASKPASS_REQUIRE=never") // no window either
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	c.Stderr = stderr
	// The scan then closes its connection, which it does within 5 seconds.
	c.Cancel = func() error { return c.Process.Signal(syscall.SIGTERM) }
	c.WaitDelay = 10 * time.Second
	return c.Run()
}

// readScan checks just enough to refuse the wrong file here and not in a browser.
func readScan(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, store.MaxScan+1))
	if err != nil {
		return nil, err
	}
	if len(data) > store.MaxScan {
		return nil, fmt.Errorf("%s is %w", path, store.ErrNotScan)
	}
	if err := store.Check(data); err != nil {
		return nil, fmt.Errorf("%s is %w", path, err)
	}
	return data, nil
}

// openBrowser is a convenience: the address is printed anyway.
func openBrowser(url string) {
	program := "xdg-open"
	if runtime.GOOS == "darwin" {
		program = "open"
	}
	cmd := exec.Command(program, url)
	if cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
	}
}
