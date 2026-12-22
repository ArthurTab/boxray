package cli

import (
	"context"
	"crypto/rand"
	"encoding/json"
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
	"strings"
	"time"

	"github.com/ArthurTab/boxray/internal/ui"
)

const maxScan = 64 << 20 // as in frontend/src/stores/scan.ts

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

	listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.FormatUint(uint64(*port), 10)))
	if err != nil {
		logf(stderr, "%v", err)
		return exitNoResult
	}
	token := rand.Text()
	url := fmt.Sprintf("http://%s/%s/", listener.Addr(), token)
	logf(stderr, "showing the result at %s (Ctrl-C to stop)", url)
	if !*noOpen && os.Geteuid() != 0 { // a browser must not run as root
		openBrowser(url)
	}

	server := &http.Server{Handler: ui.Handler(token, scan), ReadHeaderTimeout: 5 * time.Second}
	stop := context.AfterFunc(ctx, func() { _ = server.Close() })
	defer stop()
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		logf(stderr, "%v", err)
		return exitNoResult
	}
	return exitOK
}

// readScan checks just enough to refuse the wrong file here and not in a browser.
func readScan(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxScan+1))
	if err != nil {
		return nil, err
	}
	var result struct {
		Version string `json:"schema_version"`
	}
	if len(data) > maxScan || json.Unmarshal(data, &result) != nil || result.Version == "" {
		return nil, fmt.Errorf("%s is not a result of boxray scan", path)
	}
	if !strings.HasPrefix(result.Version, "1.") {
		return nil, fmt.Errorf("%s has the format %q, this boxray reads format 1", path, result.Version)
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
