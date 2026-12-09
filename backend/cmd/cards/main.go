// Command cards is the Cards server: a family kanban board with a calendar and
// a read-only CalDAV feed for iPhone.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"cards/internal/app"
	"cards/internal/config"
)

// version is set at build time with -ldflags "-X main.version=v1.2.3".
var version = "dev"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		if errors.Is(err, errUsage) {
			fmt.Fprintln(os.Stderr, "Run `cards help` for usage.")
		} else {
			fmt.Fprintln(os.Stderr, "cards:", err)
		}
		os.Exit(1)
	}
}

var errUsage = errors.New("invalid usage")

func run(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		usage(stdout)
		return errUsage
	}
	cmd := args[0]
	switch cmd {
	case "serve":
		return serve()
	case "version", "-v", "--version":
		fmt.Fprintf(stdout, "cards %s\n", version)
		return nil
	case "help", "-h", "--help":
		usage(stdout)
		return nil
	}
	fmt.Fprintf(os.Stderr, "cards: unknown command %q\n", cmd)
	return errUsage
}

func usage(w io.Writer) {
	fmt.Fprint(w, `Cards — family kanban board with calendar and CalDAV for iPhone

Usage:
  cards serve    Run the server (configured by CARDS_* environment variables)
  cards version  Print the version
  cards help     Show this message
`)
}

// serve runs the HTTP server until SIGINT or SIGTERM arrives.
func serve() error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	if err := fs.Parse(os.Args[2:]); err != nil {
		return errUsage
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := app.NewLogger(cfg.LogLevel, cfg.LogFormat)

	// signal.NotifyContext cancels the context on the first termination signal.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	a, err := app.New(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer a.Close()

	if err := a.Run(ctx); err != nil {
		log.Error("server stopped with an error", "err", err)
		return err
	}
	log.Info("server stopped")
	return nil
}
