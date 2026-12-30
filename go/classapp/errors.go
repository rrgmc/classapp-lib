package classapp

import (
	"errors"
	"fmt"
)

var (
	// ErrUnauthorized reports that the server answered an authenticated request
	// with HTTP 401, which means the session token has expired. Errors returned
	// by a login operation (auth.go) never wrap it: there a 401 is an ordinary
	// credential rejection.
	ErrUnauthorized = errors.New("classapp: unauthorized")

	// ErrNotFound reports that the requested entity or message does not exist,
	// or that the logged-in user has no access to it.
	ErrNotFound = errors.New("classapp: not found")

	// ErrInvalidResponse reports a successful HTTP response that is not a
	// GraphQL response, such as the sign-in page of a public network.
	ErrInvalidResponse = errors.New("classapp: invalid response")

	// ErrOTPRequired is returned by Login when password authentication succeeds
	// but the account additionally requires a one-time code. Complete the flow
	// with an Authenticator: call SendCode, then LoginWithCode with the code the
	// user received by email or SMS.
	ErrOTPRequired = errors.New("classapp: one-time code required")

	// errEntityRequired rejects a call without an entity ID before it is sent.
	errEntityRequired = errors.New("classapp: entity ID is required")
)

// GraphQLError is a single error entry returned by the GraphQL server.
type GraphQLError struct {
	// Message is readable text in the language of the locale (see WithLocale).
	Message string `json:"message"`
	// Name is the error class, such as "GraphQLError". It may be empty.
	Name string `json:"name"`
}

// GraphQLErrors is returned when the response body contains a non-empty "errors"
// array. ClassApp usually sends those with a non-200 HTTP status.
type GraphQLErrors []GraphQLError

func (e GraphQLErrors) Error() string {
	switch len(e) {
	case 0:
		return "classapp: graphql error"
	case 1:
		return "classapp: graphql error: " + e[0].Message
	default:
		return fmt.Sprintf("classapp: graphql errors: %s (and %d more)", e[0].Message, len(e)-1)
	}
}

// HTTPStatusError is returned for an HTTP status other than 200 whose body holds
// no GraphQL errors, such as a gateway error.
type HTTPStatusError struct {
	StatusCode int
	// Body is the start of the response body.
	Body string
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("classapp: unexpected status %d: %s", e.StatusCode, e.Body)
}

// DecodeError reports that the data of a response did not match the shape the
// operation expected.
type DecodeError struct {
	Err error
}

func (e *DecodeError) Error() string { return "classapp: decode data: " + e.Err.Error() }

func (e *DecodeError) Unwrap() error { return e.Err }

// retryWithoutExtras reports whether err means the server rejected an optional
// form of a query (undocumented fields, a query shape it does not implement),
// so the caller should retry with the documented one. Transport failures,
// cancellation and an expired session must propagate instead: retrying would
// hide them and, for the message list, would wrongly disable the optional
// fields for the rest of the client's life.
func retryWithoutExtras(err error) bool {
	// Checked first: a 401 also carries a GraphQL errors body.
	if errors.Is(err, ErrUnauthorized) {
		return false
	}
	var gql GraphQLErrors
	var dec *DecodeError
	return errors.As(err, &gql) || errors.As(err, &dec)
}
