package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// terminal is the prompter of a real terminal.
type terminal struct {
	in    *os.File
	lines *bufio.Reader
	out   io.Writer
}

func newTerminal(in *os.File, out io.Writer) *terminal {
	return &terminal{in: in, lines: bufio.NewReader(in), out: out}
}

func (t *terminal) say(text string) { fmt.Fprintln(t.out, text) }

func (t *terminal) ask(ctx context.Context, label string) (string, error) {
	fmt.Fprint(t.out, label)
	type answer struct {
		line string
		err  error
	}
	// Reading can't be interrupted, so that Ctrl+C has to stop the waiting.
	read := make(chan answer, 1)
	go func() {
		line, err := t.lines.ReadString('\n')
		read <- answer{strings.TrimRight(line, "\r\n"), err}
	}()
	select {
	case <-ctx.Done():
		fmt.Fprintln(t.out)
		return "", errors.New("canceled")
	case a := <-read:
		if a.err != nil {
			return "", fmt.Errorf("read the answer: %w", a.err)
		}
		return a.line, nil
	}
}

func (t *terminal) askSecret(ctx context.Context, label string) (string, error) {
	// stty instead of golang.org/x/term, which would become a dependency of the
	// whole module.
	if err := t.stty("-echo"); err != nil {
		return "", errors.New("can't hide what you type: run this in a macOS or Linux terminal")
	}
	defer func() {
		_ = t.stty("echo")
		fmt.Fprintln(t.out)
	}()
	return t.ask(ctx, label)
}

func (t *terminal) stty(arg string) error {
	cmd := exec.Command("stty", arg)
	cmd.Stdin = t.in
	return cmd.Run()
}
