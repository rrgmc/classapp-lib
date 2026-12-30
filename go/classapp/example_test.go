package classapp_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/rrgmc/classapp-lib/go/classapp"
)

// List the inbox of the first entity, and read each message in full.
func Example() {
	ctx := context.Background()
	client, err := classapp.New(os.Getenv("CLASSAPP_TOKEN"))
	if err != nil {
		log.Fatal(err)
	}
	viewer, err := client.Viewer(ctx)
	if err != nil {
		log.Fatal(err)
	}
	inbox := viewer.Entities[0].ID
	for msg, err := range client.Messages(ctx, classapp.ListOptions{EntityID: inbox}) {
		if err != nil {
			log.Fatal(err)
		}
		detail, err := client.MessageForEntity(ctx, inbox, msg.ID)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(detail.Subject, detail.Body())
	}
}

// Log in with a password, and with a one-time code when the account needs one.
func ExampleLogin() {
	ctx := context.Background()
	contact := classapp.Contact{Email: os.Getenv("CLASSAPP_EMAIL")}
	res, err := classapp.Login(ctx, contact, os.Getenv("CLASSAPP_PASSWORD"))
	if errors.Is(err, classapp.ErrOTPRequired) {
		auth, authErr := classapp.NewAuthenticator()
		if authErr != nil {
			log.Fatal(authErr)
		}
		if err := auth.SendCode(ctx, contact); err != nil {
			log.Fatal(err)
		}
		var code string
		fmt.Print("Code: ")
		fmt.Scanln(&code)
		res, err = auth.LoginWithCode(ctx, contact, code)
	}
	if err != nil {
		log.Fatal(err)
	}
	client, err := classapp.New(res.Token)
	_, _ = client, err
}
