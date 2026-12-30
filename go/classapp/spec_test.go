package classapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// This file runs the shared test cases of spec/cases. Their format is described
// in spec/README.md.

const specDir = "../../spec"

type specCase struct {
	Name      string     `json:"name"`
	Token     string     `json:"token"`
	BatchSize int        `json:"batchSize"`
	Steps     []specStep `json:"steps"`
}

type specStep struct {
	Call      string          `json:"call"`
	Args      specArgs        `json:"args"`
	Exchanges []specExchange  `json:"exchanges"`
	Result    json.RawMessage `json:"result"`
	Error     *specError      `json:"error"`
}

type specExchange struct {
	Operation string         `json:"operation"`
	Variables map[string]any `json:"variables"`
	Response  struct {
		Status int             `json:"status"`
		Body   json.RawMessage `json:"body"`
		Text   string          `json:"text"`
	} `json:"response"`
}

type specError struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
	Status  int    `json:"status"`
}

type specArgs struct {
	EntityID     int64         `json:"entityId"`
	ID           int64         `json:"id"`
	IDs          []int64       `json:"ids"`
	Status       MessageStatus `json:"status"`
	Limit        int           `json:"limit"`
	Offset       int           `json:"offset"`
	Folder       MessageFolder `json:"folder"`
	Search       string        `json:"search"`
	LabelIDs     []int64       `json:"labelIds"`
	RecipientIDs []int64       `json:"recipientIds"`
	MessageID    int64         `json:"messageId"`
	PollID       int64         `json:"pollId"`
	OptionID     int64         `json:"optionId"`
	MomentID     int64         `json:"momentId"`
	Liked        bool          `json:"liked"`
	Password     string        `json:"password"`
	Code         string        `json:"code"`
	Contact      struct {
		Email string `json:"email"`
		Phone string `json:"phone"`
	} `json:"contact"`
}

func (a specArgs) listOptions() ListOptions {
	return ListOptions{
		EntityID: a.EntityID, Folder: a.Folder, LabelIDs: a.LabelIDs, RecipientIDs: a.RecipientIDs,
		Search: a.Search, Limit: a.Limit, Offset: a.Offset,
	}
}

func TestSpecCases(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join(specDir, "cases", "*.json"))
	assert.NilError(t, err)
	assert.Assert(t, len(paths) > 0, "no cases found")
	for _, path := range paths {
		var cases []specCase
		readJSON(t, path, &cases)
		t.Run(strings.TrimSuffix(filepath.Base(path), ".json"), func(t *testing.T) {
			for _, tc := range cases {
				t.Run(tc.Name, func(t *testing.T) { runSpecCase(t, tc) })
			}
		})
	}
}

func runSpecCase(t *testing.T, tc specCase) {
	srv := newSpecServer(t, tc.Token)
	opts := []Option{WithEndpoint(srv.url)}
	if tc.BatchSize > 0 {
		opts = append(opts, WithBatchSize(tc.BatchSize))
	}
	// newClient, unlike New, also accepts a case without a token.
	client, err := newClient(tc.Token, opts...)
	assert.NilError(t, err)
	auth, err := NewAuthenticator(opts...)
	assert.NilError(t, err)

	for i, step := range tc.Steps {
		srv.expect(step.Exchanges, slices.Contains(loginCalls, step.Call))
		result, err := callSpec(t.Context(), client, auth, step.Call, step.Args)
		assert.Check(t, cmp.Equal(srv.pending(), 0), "step %d: some requests were not sent", i)

		if step.Error != nil {
			assert.Assert(t, err != nil, "step %d: want a %s error", i, step.Error.Kind)
			assert.Check(t, cmp.Equal(errorKind(err), step.Error.Kind), "step %d: %v", i, err)
			if step.Error.Message != "" {
				assert.Check(t, cmp.ErrorContains(err, step.Error.Message))
			}
			var status *HTTPStatusError
			if step.Error.Status != 0 && assert.Check(t, errors.As(err, &status)) {
				assert.Check(t, cmp.Equal(status.StatusCode, step.Error.Status))
			}
			continue
		}
		assert.NilError(t, err, "step %d", i)
		if step.Result != nil {
			var want any
			assert.NilError(t, json.Unmarshal(step.Result, &want))
			for _, diff := range diffResult("result", want, toJSON(t, result)) {
				t.Errorf("step %d: %s", i, diff)
			}
		}
	}
}

// loginCalls are the calls that never carry a token.
var loginCalls = []string{"authenticationMethod", "loginWithPassword", "sendCode", "loginWithCode"}

// callSpec makes one call and returns its result in the shape spec/README.md
// describes, ready to be marshaled.
func callSpec(ctx context.Context, c *Client, auth *Authenticator, call string, a specArgs) (any, error) {
	contact := Contact(a.Contact)
	switch call {
	case "viewer":
		return c.Viewer(ctx)
	case "labels":
		return c.Labels(ctx, a.EntityID)
	case "messagesPage":
		messages, info, err := c.MessagesPage(ctx, a.listOptions())
		return map[string]any{"messages": messages, "pageInfo": info}, err
	case "messages":
		var all []Message
		for msg, err := range c.Messages(ctx, a.listOptions()) {
			if err != nil {
				return nil, err
			}
			all = append(all, msg)
		}
		return all, nil
	case "unreadMessageIds":
		return c.UnreadMessageIDs(ctx, a.EntityID)
	case "message":
		var (
			msg *MessageDetail
			err error
		)
		if a.EntityID == 0 {
			msg, err = c.Message(ctx, a.ID)
		} else {
			msg, err = c.MessageForEntity(ctx, a.EntityID, a.ID)
		}
		if err != nil {
			return nil, err
		}
		for i, report := range msg.Reports {
			msg.Reports[i].Results = report.ResultsForEntity(a.EntityID)
		}
		return withFields(msg, map[string]any{"body": msg.Body()})
	case "setMessagesStatus":
		return nil, c.SetMessagesStatus(ctx, a.EntityID, a.IDs, a.Status)
	case "polls":
		polls, err := c.Polls(ctx, a.EntityID, a.MessageID)
		out := make([]any, len(polls))
		for i, poll := range polls {
			var mergeErr error
			out[i], mergeErr = withFields(poll, map[string]any{"remaining": poll.Remaining()})
			err = errors.Join(err, mergeErr)
		}
		return out, err
	case "votePoll":
		return nil, c.VotePoll(ctx, a.EntityID, a.PollID, a.OptionID)
	case "momentsPage":
		moments, info, err := c.MomentsPage(ctx, MomentOptions{
			EntityID: a.EntityID, Search: a.Search, Limit: a.Limit, Offset: a.Offset,
		})
		return map[string]any{"moments": moments, "pageInfo": info}, err
	case "setMomentLiked":
		return nil, c.SetMomentLiked(ctx, a.EntityID, a.MomentID, a.Liked)
	case "authenticationMethod":
		res, err := auth.AuthenticationMethod(ctx, contact)
		if err != nil {
			return nil, err
		}
		return map[string]any{"method": res.Method, "isNewUser": res.IsNewUser}, nil
	case "loginWithPassword":
		return authResult(auth.LoginWithPassword(ctx, contact, a.Password))
	case "sendCode":
		return nil, auth.SendCode(ctx, contact)
	case "loginWithCode":
		return authResult(auth.LoginWithCode(ctx, contact, a.Code))
	}
	return nil, fmt.Errorf("the runner does not know the call %q", call)
}

func authResult(res *AuthResult, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"token": res.Token, "refreshToken": res.RefreshToken, "requiresOtp": res.RequiresOTP, "userId": res.User.ID,
	}, nil
}

// withFields returns v as a JSON object with extra fields.
func withFields(v any, extra map[string]any) (map[string]any, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	maps.Copy(out, extra)
	return out, nil
}

// errorKind names the kind of err as spec/README.md does. An error that nothing
// recognizes counts as a rejected argument, whose case also checks that nothing
// was sent.
func errorKind(err error) string {
	var (
		gql    GraphQLErrors
		status *HTTPStatusError
		decode *DecodeError
	)
	switch {
	case errors.Is(err, ErrUnauthorized):
		return "unauthorized"
	case errors.As(err, &gql):
		return "graphql"
	case errors.As(err, &status):
		return "httpStatus"
	case errors.Is(err, ErrInvalidResponse):
		return "invalidResponse"
	case errors.As(err, &decode):
		return "decode"
	case errors.Is(err, ErrNotFound):
		return "notFound"
	}
	return "invalidArgument"
}

// specServer answers the requests of a case in order, and checks each of them.
type specServer struct {
	t     *testing.T
	url   string
	token string

	mu    sync.Mutex
	queue []specExchange
	login bool
}

func newSpecServer(t *testing.T, token string) *specServer {
	s := &specServer{t: t, token: token}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

func (s *specServer) expect(exchanges []specExchange, login bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queue, s.login = exchanges, login
}

func (s *specServer) pending() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.queue)
}

// ServeHTTP runs on another goroutine, so it only uses checks that don't stop
// the test.
func (s *specServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, _ := io.ReadAll(r.Body)
	if len(s.queue) == 0 {
		s.t.Errorf("unexpected request: %s", raw)
		w.WriteHeader(http.StatusTeapot)
		return
	}
	ex := s.queue[0]
	s.queue = s.queue[1:]

	wantAuth := ""
	if s.token != "" && !s.login {
		wantAuth = "Bearer " + s.token
	}
	query := r.URL.Query()
	assert.Check(s.t, cmp.Equal(r.Method, http.MethodPost))
	assert.Check(s.t, cmp.Equal(r.Header.Get("Content-Type"), "application/json"))
	assert.Check(s.t, cmp.Equal(r.Header.Get("Authorization"), wantAuth))
	assert.Check(s.t, cmp.Equal(query.Get("client_id"), defaultClientID))
	assert.Check(s.t, cmp.Equal(query.Get("tz_offset"), "-180"))
	assert.Check(s.t, cmp.Equal(query.Get("locale"), "pt"))

	var body struct {
		OperationName string         `json:"operationName"`
		Query         string         `json:"query"`
		Variables     map[string]any `json:"variables"`
	}
	assert.Check(s.t, json.Unmarshal(raw, &body))
	document, name := readOperation(s.t, ex.Operation)
	assert.Check(s.t, cmp.Equal(body.OperationName, name))
	assert.Check(s.t, body.Query == document, "the request does not carry the document of %s:\n%s", ex.Operation, body.Query)
	if len(body.Variables)+len(ex.Variables) > 0 {
		assert.Check(s.t, cmp.DeepEqual(body.Variables, ex.Variables))
	}

	if ex.Response.Status != 0 {
		w.WriteHeader(ex.Response.Status)
	}
	if ex.Response.Body != nil {
		_, _ = w.Write(ex.Response.Body)
	} else {
		_, _ = io.WriteString(w, ex.Response.Text)
	}
}

// readOperation reads a document of spec/operations, without its leading
// comment, and the operation name it declares.
func readOperation(t *testing.T, file string) (document, name string) {
	data, err := os.ReadFile(filepath.Join(specDir, "operations", file+".graphql"))
	if !assert.Check(t, err) {
		return "", ""
	}
	lines := strings.Split(string(data), "\n")
	start := slices.IndexFunc(lines, func(line string) bool { return !strings.HasPrefix(line, "#") })
	document = strings.TrimSpace(strings.Join(lines[start:], "\n"))
	_, rest, _ := strings.Cut(document, " ")
	end := strings.IndexAny(rest, "( {")
	return document, rest[:end]
}

func readJSON(t *testing.T, path string, out any) {
	t.Helper()
	f, err := os.Open(path)
	assert.NilError(t, err)
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields() // a misspelled field must not weaken a case
	assert.NilError(t, dec.Decode(out), path)
}

func toJSON(t *testing.T, v any) any {
	t.Helper()
	data, err := json.Marshal(v)
	assert.NilError(t, err)
	var out any
	assert.NilError(t, json.Unmarshal(data, &out))
	return out
}

// diffResult compares a result as spec/README.md says: objects by the listed
// fields, lists whole, null as "absent" and timestamps as instants.
func diffResult(path string, want, got any) []string {
	switch want := want.(type) {
	case nil:
		if !isAbsent(got) {
			return []string{fmt.Sprintf("%s = %v, want nothing", path, got)}
		}
		return nil
	case map[string]any:
		obj, ok := got.(map[string]any)
		if !ok {
			return []string{fmt.Sprintf("%s = %v, want an object", path, got)}
		}
		var diffs []string
		for _, key := range slices.Sorted(maps.Keys(want)) {
			value, ok := obj[key]
			if !ok {
				diffs = append(diffs, fmt.Sprintf("%s.%s does not exist", path, key))
				continue
			}
			diffs = append(diffs, diffResult(path+"."+key, want[key], value)...)
		}
		return diffs
	case []any:
		list, _ := got.([]any)
		if len(list) != len(want) {
			return []string{fmt.Sprintf("%s has %d items, want %d: %v", path, len(list), len(want), got)}
		}
		var diffs []string
		for i := range want {
			diffs = append(diffs, diffResult(fmt.Sprintf("%s[%d]", path, i), want[i], list[i])...)
		}
		return diffs
	case string:
		if s, ok := got.(string); ok && sameInstant(want, s) {
			return nil
		}
	}
	if !reflect.DeepEqual(want, got) {
		return []string{fmt.Sprintf("%s = %v, want %v", path, got, want)}
	}
	return nil
}

func sameInstant(a, b string) bool {
	ta, errA := time.Parse(time.RFC3339, a)
	tb, errB := time.Parse(time.RFC3339, b)
	return errA == nil && errB == nil && ta.Equal(tb)
}

// isAbsent reports whether v is how this package says that a value is missing.
func isAbsent(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case string:
		return v == "" || v == "0001-01-01T00:00:00Z"
	case float64:
		return v == 0
	case bool:
		return !v
	case []any:
		return len(v) == 0
	case map[string]any:
		for _, field := range v {
			if !isAbsent(field) {
				return false
			}
		}
		return true
	}
	return false
}
