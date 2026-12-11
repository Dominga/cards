// Command cards is the Cards server: a family kanban board with a calendar and
// a read-only CalDAV feed for iPhone.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/Dominga/cards/internal/app"
	"github.com/Dominga/cards/internal/auth"
	"github.com/Dominga/cards/internal/backup"
	"github.com/Dominga/cards/internal/calcheck"
	"github.com/Dominga/cards/internal/config"
	"github.com/Dominga/cards/internal/store"
)

// version is set at build time with -ldflags "-X main.version=v1.2.3".
var version = "dev"

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		if errors.Is(err, errUsage) {
			fmt.Fprintln(os.Stderr, "Run `cards help` for usage.")
		} else {
			fmt.Fprintln(os.Stderr, "cards:", err)
		}
		os.Exit(1)
	}
}

var errUsage = errors.New("invalid usage")

func run(args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) == 0 {
		usage(stdout)
		return errUsage
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "serve":
		return serve()
	case "adduser":
		return addUser(rest, stdin, stdout)
	case "passwd":
		return passwd(rest, stdin, stdout)
	case "setup-token":
		return setupToken(stdout)
	case "caldav-check":
		return caldavCheck(rest, stdin, stdout)
	case "backup":
		return backupNow(stdout)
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
	fmt.Fprint(w, `Cards: family kanban board with a calendar and CalDAV for iPhone

Usage:
  cards serve         Run the server (configured by CARDS_* environment variables)
  cards adduser       Create a user:  -name NAME [-display NAME] [-admin] -password-stdin | -password PASS
  cards passwd        Set a password: -name NAME -password-stdin | -password PASS
  cards setup-token   Print the one-time token that creates the first admin
  cards caldav-check  Send the requests of a calendar application and report each answer:
                       -url URL -name NAME [-password-stdin | -password PASS]
  cards backup        Copy the database into the backup directory, keeping the last CARDS_BACKUP_KEEP
  cards version       Print the version
  cards help          Show this message

The password may also come from the CARDS_PASSWORD environment variable.
A server reads cards.env next to its binary for the variables the environment
does not carry, as systemd reads it for the service: a command run by hand
finds the data directory of the service.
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

	a, err := app.New(ctx, cfg, log, version)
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

// caldavCheck sends the requests a calendar application sends and says how
// each was answered. It makes a board of its own on the server and removes it.
func caldavCheck(args []string, stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("caldav-check", flag.ContinueOnError)
	site := fs.String("url", "", "address of the app, e.g. https://cards.example.com")
	account := fs.String("name", "", "user name")
	password := fs.String("password", "", "password (prefer -password-stdin)")
	passwordStdin := fs.Bool("password-stdin", false, "read the password from the first line of stdin")
	if err := fs.Parse(args); err != nil {
		return errUsage
	}
	secret := *password
	switch {
	case *passwordStdin:
		line, _ := bufio.NewReader(stdin).ReadString('\n')
		secret = strings.TrimRight(line, "\r\n")
	case secret == "":
		secret = os.Getenv("CARDS_PASSWORD")
	}
	address, err := url.Parse(*site)
	if err != nil || address.Scheme == "" || address.Host == "" || *account == "" || secret == "" {
		return errUsage
	}
	// Ctrl-C cancels the walk; the board of the check is still removed while
	// the server answers.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = calcheck.Run(ctx, calcheck.Options{URL: *site, Username: *account, Password: secret}, stdout)
	if errors.Is(err, calcheck.ErrFailed) {
		os.Exit(1)
	}
	return err
}

// backupNow copies the database once, the way the server does it every day.
// It may run while the server does: the database makes the copy itself.
func backupNow(stdout io.Writer) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	res, err := backup.Run(context.Background(), cfg.DBPath(), cfg.BackupDir(), cfg.BackupKeep)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, "Database copied to", res.Written)
	for _, name := range res.Removed {
		fmt.Fprintln(stdout, "Removed", name)
	}
	return nil
}

// userOptions are the flags shared by the user commands.
type userOptions struct {
	Username    string
	Password    string
	DisplayName string
	IsAdmin     bool
}

// parseUserFlags parses "-name", "-password", "-password-stdin", "-display"
// and "-admin". The password comes from -password, from the first line of
// stdin, or from the CARDS_PASSWORD environment variable, in that order.
func parseUserFlags(command string, args []string, stdin io.Reader) (userOptions, error) {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	name := fs.String("name", "", "user name")
	password := fs.String("password", "", "password (prefer -password-stdin)")
	passwordStdin := fs.Bool("password-stdin", false, "read the password from the first line of stdin")
	display := fs.String("display", "", "display name")
	admin := fs.Bool("admin", false, "make the user an administrator")
	if err := fs.Parse(args); err != nil {
		return userOptions{}, errUsage
	}

	opts := userOptions{
		Username:    auth.NormalizeUsername(*name),
		DisplayName: strings.TrimSpace(*display),
		IsAdmin:     *admin,
	}
	switch {
	case *passwordStdin:
		line, _ := bufio.NewReader(stdin).ReadString('\n')
		opts.Password = strings.TrimRight(line, "\r\n")
	case *password != "":
		opts.Password = *password
	default:
		opts.Password = os.Getenv("CARDS_PASSWORD")
	}
	return opts, nil
}

// withStore loads the configuration, opens storage and calls fn with it.
func withStore(fn func(ctx context.Context, cfg config.Config, st *store.Store) error) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	st, err := store.Open(context.Background(), cfg.DBPath())
	if err != nil {
		return err
	}
	defer st.Close()
	return fn(context.Background(), cfg, st)
}

// addUser creates a user from the command line, for installations and recoveries.
func addUser(args []string, stdin io.Reader, stdout io.Writer) error {
	opts, err := parseUserFlags("adduser", args, stdin)
	if err != nil {
		return err
	}
	if err := auth.ValidateUsername(opts.Username); err != nil {
		return err
	}
	hash, err := auth.HashPassword(opts.Password)
	if err != nil {
		return err
	}

	err = withStore(func(ctx context.Context, _ config.Config, st *store.Store) error {
		return st.CreateUser(ctx, &store.User{
			Username:       opts.Username,
			DisplayName:    opts.DisplayName,
			IsAdmin:        opts.IsAdmin,
			Locale:         store.DefaultLocale,
			RemindersScope: store.ScopeAll,
		}, hash)
	})
	if errors.Is(err, store.ErrConflict) {
		return fmt.Errorf("user %q already exists", opts.Username)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "User %q created.\n", opts.Username)
	return nil
}

// passwd sets the password of an existing user and ends their sessions.
func passwd(args []string, stdin io.Reader, stdout io.Writer) error {
	opts, err := parseUserFlags("passwd", args, stdin)
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(opts.Password)
	if err != nil {
		return err
	}

	return withStore(func(ctx context.Context, _ config.Config, st *store.Store) error {
		user, err := st.UserByUsername(ctx, opts.Username)
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("user %q does not exist", opts.Username)
		}
		if err != nil {
			return err
		}
		if err := st.SetPassword(ctx, user.ID, hash, ""); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Password of %q changed, their sessions are ended.\n", opts.Username)
		return nil
	})
}

// setupToken prints the token that creates the first admin, creating it when needed.
func setupToken(stdout io.Writer) error {
	return withStore(func(ctx context.Context, cfg config.Config, st *store.Store) error {
		required, err := st.SetupRequired(ctx)
		if err != nil {
			return err
		}
		if !required {
			fmt.Fprintln(stdout, "Setup is complete: an admin already exists.")
			return nil
		}
		token, err := st.EnsureSetupToken(ctx, cfg.SetupToken)
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, token)
		return nil
	})
}
