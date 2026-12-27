// Package cmd is lurk's command line.
package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/julien-blanchon/lurk/internal/discord"
	"github.com/julien-blanchon/lurk/internal/render"
	"github.com/julien-blanchon/lurk/internal/token"
	"github.com/spf13/cobra"
)

// Exit codes, so a caller can tell failures apart without parsing text.
const (
	exitError       = 1
	exitUsage       = 2
	exitAuth        = 3
	exitNotFound    = 4
	exitRateLimited = 5
	exitInterrupted = 130
)

var asJSON bool

var root = &cobra.Command{
	Use:   "lurk",
	Short: "Read Discord as your own account: servers, channels, messages, search",
	Long: `lurk reads Discord as your own account. It only reads: it has no command
that posts, reacts, edits, deletes or marks anything as read.

A channel is named by its id, a Discord link, "server/channel", or "@name" for
a direct message. A server is named by its id or its name. Names match without regard to
case, and a unique part of a name is enough.

Output is compact text; --json gives a stable structure with every id.
Sign in once: with discordo (its QR login) where there is a system keychain,
or with "lurk login" from a browser where you are logged into Discord.`,
	SilenceUsage:  true,
	SilenceErrors: true,
}

func init() {
	root.PersistentFlags().BoolVar(&asJSON, "json", false, "print JSON")
	root.CompletionOptions.DisableDefaultCmd = true
	if info, ok := debug.ReadBuildInfo(); ok {
		root.Version = info.Main.Version
	}
}

// Execute runs lurk and returns its exit code.
func Execute() int {
	// Catching the signals lets a command stop cleanly and remove its scratch files.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := root.ExecuteContext(ctx)
	switch {
	case err == nil:
		return 0
	case ctx.Err() != nil:
		return exitInterrupted
	}
	kind, code := classify(err)
	if asJSON {
		_ = render.JSON(os.Stderr, map[string]any{"error": map[string]string{"kind": kind, "message": err.Error()}})
	} else {
		fmt.Fprintln(os.Stderr, "lurk:", err)
	}
	return code
}

// usageError is a mistake in how lurk was called. Errors cobra raises itself
// (unknown command, wrong number of arguments) count as usage errors too.
type usageError struct{ error }

// runError is a failure while carrying out a valid command.
type runError struct{ error }

func (e runError) Unwrap() error { return e.error }

func usagef(format string, args ...any) error { return usageError{fmt.Errorf(format, args...)} }

func classify(err error) (kind string, code int) {
	var api *discord.APIError
	var notFound *discord.NotFoundError
	var usage usageError
	var ran runError
	switch {
	case !errors.As(err, &ran) || errors.As(err, &usage):
		return "usage", exitUsage
	case errors.Is(err, token.ErrNotSignedIn):
		return "auth", exitAuth
	case errors.As(err, &api) && api.Status == 401:
		return "auth", exitAuth
	case discord.NoAccess(err), errors.As(err, &notFound):
		return "not_found", exitNotFound
	case errors.Is(err, discord.ErrRateLimited):
		return "rate_limited", exitRateLimited
	}
	return "error", exitError
}

func client() (*discord.Client, error) {
	tok, err := token.Load()
	if err != nil {
		return nil, err
	}
	return discord.New(tok)
}

// emit writes v as JSON, or calls text for the readable form.
func emit(v any, text func()) error {
	if asJSON {
		return render.JSON(os.Stdout, v)
	}
	text()
	return nil
}
