// Command classapp-check runs the read operations of the classapp package
// against the real ClassApp server and reports whether they work. It changes
// nothing, and its output has no names, ids or message text.
//
// It reads the access token from the environment variable CLASSAPP_TOKEN.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/rrgmc/classapp-lib/go/internal/livecheck"
)

func main() {
	scan := flag.Int("scan", 200, "how many messages of each inbox to look at")
	flag.Parse()

	token := os.Getenv("CLASSAPP_TOKEN")
	if token == "" {
		fmt.Fprintln(os.Stderr, "classapp-check: set CLASSAPP_TOKEN to your access token")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if !livecheck.Run(ctx, os.Stdout, token, *scan) {
		os.Exit(1)
	}
}
