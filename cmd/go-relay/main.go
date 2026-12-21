// Command go-relay runs the relay and makes namespace keys.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	relay "github.com/Raphexion/go-relay"
	"github.com/Raphexion/go-relay/server"
)

// version is set at build time with -ldflags "-X main.version=v1.2.3".
var version = "dev"

const usage = `usage: go-relay <command> [flags]

commands:
  serve     run the relay
  keygen    make a key for a namespace
  version   print the version
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "serve":
		return runServe(args[1:], stderr)
	case "keygen":
		return runKeygen(args[1:], stdout, stderr)
	case "version":
		fmt.Fprintln(stdout, "go-relay", version)
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "go-relay: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

func runServe(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(stderr)
	listen := flags.String("listen", ":8080", "address to listen on")
	nsPath := flags.String("namespaces", "", "file with one \"namespace key-hash\" line per namespace (required)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	log := slog.New(slog.NewTextHandler(stderr, nil))
	if *nsPath == "" {
		log.Error("--namespaces is required")
		return 2
	}
	namespaces, err := server.LoadNamespaces(*nsPath)
	if err != nil {
		log.Error("load namespaces", "err", err)
		return 1
	}
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Error("listen", "addr", *listen, "err", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := &http.Server{Handler: server.New(log, namespaces).Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		srv.Close() // relayed sessions end; clients reconnect
	}()
	names := make([]string, 0, len(namespaces))
	for ns := range namespaces {
		names = append(names, ns)
	}
	slices.Sort(names)
	log.Info("relay started", "version", version, "addr", ln.Addr().String(), "namespaces", names)
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		log.Error("serve", "err", err)
		return 1
	}
	log.Info("relay stopped")
	return 0
}

// runKeygen writes a new key to a file only the user can read and prints the
// namespaces-file line, which holds only the key's hash.
func runKeygen(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("keygen", flag.ContinueOnError)
	flags.SetOutput(stderr)
	ns := flags.String("namespace", "", "namespace the key is for (required)")
	out := flags.String("out", "", "file to write the key to; must not exist (required)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if !relay.ValidNamespace(*ns) || *out == "" {
		fmt.Fprintln(stderr, "go-relay keygen: need -namespace (a-z, 0-9, -; at most 32) and -out")
		return 2
	}
	key, err := relay.NewKey()
	if err != nil {
		fmt.Fprintf(stderr, "go-relay keygen: %v\n", err)
		return 1
	}
	f, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		fmt.Fprintf(stderr, "go-relay keygen: %v\n", err)
		return 1
	}
	if _, err := fmt.Fprintln(f, key); err != nil {
		f.Close()
		fmt.Fprintf(stderr, "go-relay keygen: %v\n", err)
		return 1
	}
	if err := f.Close(); err != nil {
		fmt.Fprintf(stderr, "go-relay keygen: %v\n", err)
		return 1
	}
	fmt.Fprintf(stderr, "wrote the key for %q to %s; give it to the app, keep it out of git\n", *ns, *out)
	fmt.Fprintln(stderr, "add this line to the relay's namespaces file:")
	fmt.Fprintf(stdout, "%s %s\n", *ns, relay.HashKey(key))
	return 0
}
