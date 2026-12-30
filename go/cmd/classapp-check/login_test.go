package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"

	"github.com/rrgmc/classapp-lib/go/classapp"
)

// script answers the prompts in order.
type script struct {
	t       *testing.T
	answers []string
	said    []string
	secrets []string // labels
}

func (s *script) say(text string) { s.said = append(s.said, text) }

func (s *script) ask(_ context.Context, label string) (string, error) {
	assert.Assert(s.t, len(s.answers) > 0, "unexpected prompt %q", label)
	answer := s.answers[0]
	s.answers = s.answers[1:]
	return answer, nil
}

func (s *script) askSecret(ctx context.Context, label string) (string, error) {
	s.secrets = append(s.secrets, label)
	return s.ask(ctx, label)
}

// loginServer accepts the password "secret" and the code "4321".
func loginServer(t *testing.T, requiresOTP bool) (classapp.Option, *[]string) {
	t.Helper()
	var operations []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			OperationName string `json:"operationName"`
			Variables     struct {
				Email string `json:"email"`
				Input struct{ Email, Password, Code, Address string }
			} `json:"variables"`
		}
		assert.Check(t, json.NewDecoder(r.Body).Decode(&req))
		operations = append(operations, req.OperationName)
		in := req.Variables.Input
		user := `"user":{"id":1,"oauthProvider":{"accessToken":"tok-new"}}`
		body := `{"errors":[{"message":"rejected"}]}`
		switch req.OperationName {
		case "passwordAuthenticate":
			if in.Email == "ana@example.com" && in.Password == "secret" {
				otp, _ := json.Marshal(requiresOTP)
				body = `{"data":{"passwordAuthenticate":{"requiresOtp":` + string(otp) + `,` + user + `}}}`
			}
		case "sendCode":
			assert.Check(t, cmp.Equal(req.Variables.Email, "ana@example.com"))
			body = `{"data":{"sendCode":{}}}`
		case "codeAuthenticate":
			if in.Code == "4321" && in.Address == "ana@example.com" {
				body = `{"data":{"codeAuthenticate":{` + user + `}}}`
			}
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(ts.Close)
	return classapp.WithEndpoint(ts.URL), &operations
}

func TestLogin(t *testing.T) {
	for _, tt := range []struct {
		name       string
		otp        bool
		answers    []string
		operations string
		err        string
	}{
		{"password only", false, []string{" ana@example.com ", "secret"}, "passwordAuthenticate", ""},
		{"code by email", true, []string{"ana@example.com", "secret", "4321 "}, "passwordAuthenticate sendCode codeAuthenticate", ""},
		{"mistyped code", true, []string{"ana@example.com", "secret", "1", "4321"}, "passwordAuthenticate sendCode codeAuthenticate codeAuthenticate", ""},
		{"wrong password", true, []string{"ana@example.com", "wrong"}, "passwordAuthenticate", "log in: "},
		{"wrong codes", true, []string{"ana@example.com", "secret", "1", "2", "3"}, "passwordAuthenticate sendCode codeAuthenticate codeAuthenticate codeAuthenticate", "log in with the code: "},
	} {
		t.Run(tt.name, func(t *testing.T) {
			endpoint, operations := loginServer(t, tt.otp)
			p := &script{t: t, answers: tt.answers}
			token, err := login(context.Background(), p, endpoint)
			if tt.err != "" {
				assert.Check(t, cmp.ErrorContains(err, tt.err))
				assert.Check(t, cmp.Equal(token, ""))
			} else {
				assert.Check(t, err)
				assert.Check(t, cmp.Equal(token, "tok-new"))
			}
			assert.Check(t, cmp.Equal(strings.Join(*operations, " "), tt.operations))
			assert.Check(t, cmp.Len(p.answers, 0))
			assert.Check(t, cmp.DeepEqual(p.secrets, []string{"Password (hidden): "}))
		})
	}
}

func TestRunSavesAndReusesTheToken(t *testing.T) {
	endpoint, operations := loginServer(t, false)
	file := filepath.Join(t.TempDir(), "local", "classapp-token")
	var checked []string
	check := func(token string) error {
		checked = append(checked, token)
		if token != "tok-new" {
			return classapp.ErrUnauthorized
		}
		return nil
	}
	p := &script{t: t, answers: []string{"ana@example.com", "secret"}}
	assert.NilError(t, run(context.Background(), p, file, check, endpoint))
	data, err := os.ReadFile(file)
	assert.NilError(t, err)
	assert.Check(t, cmp.Equal(string(data), "tok-new\n"), "only the token is saved")
	info, err := os.Stat(file)
	assert.NilError(t, err)
	assert.Check(t, cmp.Equal(info.Mode().Perm(), os.FileMode(0o600)))
	files, err := os.ReadDir(filepath.Dir(file))
	assert.NilError(t, err)
	assert.Check(t, cmp.Len(files, 1))

	// The second run asks nothing.
	assert.NilError(t, run(context.Background(), p, file, check, endpoint))
	assert.Check(t, cmp.DeepEqual(checked, []string{"tok-new", "tok-new"}))
	assert.Check(t, cmp.Len(*operations, 1))

	// An expired token leads to a new login, also when others could read the file.
	assert.NilError(t, os.WriteFile(file, []byte("tok-old"), 0o644))
	assert.NilError(t, os.Chmod(file, 0o644))
	checked, p.answers = nil, []string{"ana@example.com", "secret"}
	assert.NilError(t, run(context.Background(), p, file, check, endpoint))
	assert.Check(t, cmp.DeepEqual(checked, []string{"tok-old", "tok-new"}))
	info, err = os.Stat(file)
	assert.NilError(t, err)
	assert.Check(t, cmp.Equal(info.Mode().Perm(), os.FileMode(0o600)))
}

func TestRunKeepsTheTokenWhenAnotherCheckFails(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token")
	assert.NilError(t, os.WriteFile(file, []byte("tok"), 0o600))
	failed := errors.New("failed")
	err := run(context.Background(), &script{t: t}, file, func(string) error { return failed })
	assert.Check(t, cmp.ErrorIs(err, failed))
}
