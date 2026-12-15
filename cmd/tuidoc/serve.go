package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/ChrAlpha/tuidoc/internal/session"
)

// cmdServe runs the console: every session's program on its terminal, an HTTP
// API and the page.
func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	stateDir := fs.String("state-dir", defaultStateDir(), "session records, row logs and the console's session metadata")
	listen := fs.String("listen", "127.0.0.1:8787", "loopback address of the console (it has no authentication)")
	cwd := fs.String("cwd", ".", "the working directory the page offers a new session")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !loopbackAddr(*listen) {
		return fmt.Errorf("--listen %s is not a loopback address: the console has no authentication and runs commands as you", *listen)
	}
	return serveConsole(*stateDir, *listen, *cwd)
}

// defaultStateDir is $XDG_STATE_HOME/tuidoc, else ~/.local/state/tuidoc.
func defaultStateDir() string {
	if d := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, "tuidoc")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "tuidoc-state"
	}
	return filepath.Join(home, ".local", "state", "tuidoc")
}

// serveConsole runs the console until SIGINT or SIGTERM, then terminates
// every program. A second signal ends the process at once; the next serve
// sweeps what that leaves behind.
func serveConsole(stateDir, listen, cwd string) error {
	cwd, err := filepath.Abs(cwd)
	if err != nil {
		return err
	}
	c, err := newConsole(stateDir, cwd)
	if err != nil {
		return err
	}
	host, err := session.New(session.Config{StateDir: stateDir, Sink: c.sink})
	if err != nil {
		return err
	}
	c.host = host
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return errors.Join(err, host.Close())
	}
	srv := &http.Server{Handler: guard(c.routes())}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		stop()
		srv.Close() // the event streams never end by themselves
	}()
	fmt.Fprintf(os.Stderr, "tuidoc: console on http://%s\n", ln.Addr())
	err = srv.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return errors.Join(err, host.Close())
}

// guard admits only requests that a page of this console can make. The
// console drives programs that run commands as the user, so a request whose
// Host is not a loopback name is refused (a DNS-rebinding page names its own
// host), and so is an unsafe cross-origin request (a page of any other site
// can post to 127.0.0.1).
func guard(h http.Handler) http.Handler {
	h = http.NewCrossOriginProtection().Handler(h)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !loopbackAddr(r.Host) {
			http.Error(w, "the console answers only on a loopback host name", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// loopbackAddr reports whether hostport, with or without a port, names this
// machine only: localhost or a loopback IP.
func loopbackAddr(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
