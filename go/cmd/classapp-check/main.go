// Command classapp-check runs the read operations of the classapp package
// against the real ClassApp server and reports whether they work. Apart from
// logging in, it changes nothing, and its report has no names, ids or message
// text.
//
// It asks for an email and a password, and for the code that ClassApp sends by
// email when the account needs one. It saves only the access token, in a file
// that the next run uses.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/rrgmc/classapp-lib/go/classapp"
	"github.com/rrgmc/classapp-lib/go/internal/livecheck"
)

func main() {
	scan := flag.Int("scan", 200, "how many messages of each inbox to look at")
	tokenFile := flag.String("token-file", filepath.Join("local", "classapp-token"), "where the access token is saved")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	// The prompts go to the standard error, so the standard output is the report.
	term := newTerminal(os.Stdin, os.Stderr)
	err := run(ctx, term, *tokenFile, func(token string) error {
		return livecheck.Run(ctx, os.Stdout, token, *scan)
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "classapp-check:", err)
		os.Exit(1)
	}
}

// run calls check with the saved token, or with a new one from a login when
// there is none or the server no longer accepts it.
func run(ctx context.Context, p prompter, tokenFile string, check func(token string) error, opts ...classapp.Option) error {
	token, err := loadToken(tokenFile)
	if err != nil {
		return err
	}
	if token != "" {
		err := check(token)
		if !errors.Is(err, classapp.ErrUnauthorized) {
			return err
		}
		p.say("The saved login has expired.")
	}

	if token, err = login(ctx, p, opts...); err != nil {
		return err
	}
	if err := saveToken(tokenFile, token); err != nil {
		return err
	}
	p.say("Logged in. The access token is saved in " + tokenFile + ".")
	return check(token)
}
