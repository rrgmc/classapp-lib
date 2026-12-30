package classapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// The behavior every language shares is tested by spec_test.go. The tests here
// cover what the shared cases can't express.

// newStub returns the URL of a server that sends every request the same body.
func newStub(t *testing.T, body string, seen func(*http.Request)) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seen != nil {
			seen(r)
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestNewRequiresToken(t *testing.T) {
	_, err := New("")
	assert.ErrorContains(t, err, "token is required")
}

func TestNewRejectsInvalidEndpoint(t *testing.T) {
	_, err := New("tok-test", WithEndpoint("http://[::1"))
	assert.ErrorContains(t, err, "invalid endpoint")
}

func TestOptions(t *testing.T) {
	var got *http.Request
	url := newStub(t, `{"data":{"viewer":{"id":1}}}`, func(r *http.Request) { got = r })
	client, err := New("tok-test", WithEndpoint(url+"/graphql?extra=1"), WithClientID("id"), WithLocale("en"),
		WithTimezoneOffset(60), WithUserAgent("test-agent"))
	assert.NilError(t, err)

	_, err = client.Viewer(t.Context())
	assert.NilError(t, err)
	assert.Check(t, cmp.Equal(got.URL.Path, "/graphql"))
	assert.Check(t, cmp.Equal(got.URL.RawQuery, "client_id=id&extra=1&locale=en&tz_offset=60"))
	assert.Check(t, cmp.Equal(got.Header.Get("User-Agent"), "test-agent"))
}

// A transport failure says nothing about whether the server accepts the extra
// fields, so it must not disable them.
func TestTransportFailureKeepsExtraFields(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	client, err := New("tok-test", WithEndpoint(srv.URL))
	assert.NilError(t, err)

	_, _, err = client.MessagesPage(t.Context(), ListOptions{EntityID: 7})
	assert.ErrorContains(t, err, "do request")
	assert.Check(t, client.richMessages.Load())
}

func TestCanceledCallDoesNotFallBack(t *testing.T) {
	requests := 0
	url := newStub(t, `{"data":{"node":null}}`, func(*http.Request) { requests++ })
	client, err := New("tok-test", WithEndpoint(url))
	assert.NilError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = client.MessageForEntity(ctx, 5, 42)
	assert.ErrorIs(t, err, context.Canceled)
	assert.Check(t, cmp.Equal(requests, 0))
}

func TestUnauthorizedKeepsServerMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"errors":[{"message":"Not authorized","name":"GraphQLError"}]}`)
	}))
	t.Cleanup(srv.Close)
	client, err := New("tok-test", WithEndpoint(srv.URL))
	assert.NilError(t, err)

	_, err = client.Viewer(t.Context())
	assert.ErrorIs(t, err, ErrUnauthorized)
	var gqlErr GraphQLErrors
	assert.Assert(t, errors.As(err, &gqlErr), "expected GraphQLErrors, got %T", err)
	assert.Check(t, cmp.DeepEqual(gqlErr, GraphQLErrors{{Message: "Not authorized", Name: "GraphQLError"}}))
}

func TestUnsupportedStatus(t *testing.T) {
	client, err := New("tok-test", WithEndpoint("http://127.0.0.1:0"))
	assert.NilError(t, err)
	err = client.SetMessagesStatus(t.Context(), 7, []int64{1}, MessageStatus("SEEN"))
	assert.ErrorContains(t, err, `unsupported message status "SEEN"`)
}

// Leaving the loop early must not fetch another page.
func TestMessagesStopsWithTheLoop(t *testing.T) {
	requests := 0
	url := newStub(t, `{"data":{"node":{"messages":{"nodes":[{"id":1},{"id":2}],"pageInfo":{"hasNextPage":true}}}}}`,
		func(*http.Request) { requests++ })
	client, err := New("tok-test", WithEndpoint(url))
	assert.NilError(t, err)

	for msg, err := range client.Messages(t.Context(), ListOptions{EntityID: 7}) {
		assert.NilError(t, err)
		if msg.ID == 2 {
			break
		}
	}
	assert.Check(t, cmp.Equal(requests, 1))
}

func TestLoginReturnsErrOTPRequired(t *testing.T) {
	url := newStub(t, `{"data":{"passwordAuthenticate":{"requiresOtp":true,"user":{"id":1}}}}`, nil)
	res, err := Login(t.Context(), Contact{Email: "ana@example.com"}, "example-pw", WithEndpoint(url))
	assert.ErrorIs(t, err, ErrOTPRequired)
	assert.Assert(t, res != nil)
	assert.Check(t, res.RequiresOTP)
}
