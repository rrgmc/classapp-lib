package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/rrgmc/classapp-lib/go/classapp"
)

// maxCodeAttempts is how often a mistyped code can be corrected.
const maxCodeAttempts = 3

// prompter talks to the user.
type prompter interface {
	say(text string)
	ask(ctx context.Context, label string) (string, error)
	// askSecret is ask without showing what the user types.
	askSecret(ctx context.Context, label string) (string, error)
}

// login asks for an email and a password, and for the code sent by email when
// the account needs one. It returns the access token.
func login(ctx context.Context, p prompter, opts ...classapp.Option) (string, error) {
	auth, err := classapp.NewAuthenticator(opts...)
	if err != nil {
		return "", err
	}
	email, err := p.ask(ctx, "Email: ")
	if err != nil {
		return "", err
	}
	contact := classapp.Contact{Email: strings.TrimSpace(email)}
	password, err := p.askSecret(ctx, "Password (hidden): ")
	if err != nil {
		return "", err
	}
	result, err := auth.LoginWithPassword(ctx, contact, password)
	if err != nil {
		return "", fmt.Errorf("log in: %w", err)
	}
	if !result.RequiresOTP {
		return result.Token, nil
	}

	if err := auth.SendCode(ctx, contact); err != nil {
		return "", fmt.Errorf("request a code: %w", err)
	}
	p.say("ClassApp is sending a code to your email.")
	for attempt := 1; ; attempt++ {
		code, err := p.ask(ctx, "Code: ")
		if err != nil {
			return "", err
		}
		result, err := auth.LoginWithCode(ctx, contact, strings.TrimSpace(code))
		if err == nil {
			return result.Token, nil
		}
		var rejected classapp.GraphQLErrors
		if !errors.As(err, &rejected) || attempt == maxCodeAttempts {
			return "", fmt.Errorf("log in with the code: %w", err)
		}
		p.say("ClassApp did not accept the code: " + rejected.Error())
	}
}

// loadToken returns the saved token, or "" when there is none.
func loadToken(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read the saved token: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

// saveToken writes the token to a file that only the user can read.
func saveToken(path, token string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("save the token: %w", err)
	}
	// A new file, because writing to an existing one keeps its permissions.
	f, err := os.CreateTemp(filepath.Dir(path), ".classapp-token-*") // mode 0600
	if err != nil {
		return fmt.Errorf("save the token: %w", err)
	}
	defer os.Remove(f.Name()) // does nothing after the rename
	_, err = f.WriteString(token + "\n")
	if err := errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("save the token: %w", err)
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return fmt.Errorf("save the token: %w", err)
	}
	return nil
}
