package livecheck

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"

	"github.com/rrgmc/classapp-lib/go/classapp"
)

const (
	viewer = `{"viewer":{"id":123456789,"fullname":"Ana Private","email":"ana@example.com","entities":{"nodes":[{"id":555000111,"fullname":"Ana Private"}]}}}`
	labels = `{"node":{"organization":{"labels":{"nodes":[{"id":31,"title":"Private label"}]}}}}`
	// 1001 is unread, so the check must not open it.
	inbox = `{"node":{"messages":{"nodes":[
		{"id":1001,"created":"2026-01-03T10:00:00.000Z","summary":"Private","surveysCount":1},
		{"id":1002,"created":"2026-01-02T10:00:00.000Z","summary":"Private","surveysCount":1,"imagesCount":1,"reportsCount":1,"label":{"id":31}}
	],"pageInfo":{"hasNextPage":false}}}}`
	labeled = `{"node":{"messages":{"nodes":[{"id":1002,"created":"2026-01-02T10:00:00.000Z","label":{"id":31}}],"pageInfo":{}}}}`
	unread  = `{"node":{"messages":{"nodes":[{"id":1001}],"pageInfo":{}}}}`
	empty   = `{"node":{"messages":{"nodes":[],"pageInfo":{}}}}`
	content = `"id":1002,"rendered":"<p>Private</p><img src=\"https://example.com/private.png\">",
		"medias":{"nodes":[{"id":1,"type":"IMAGE","uri":"https://example.com/private.jpg"}]}`
	report = `"reports":{"nodes":[{"id":1,"name":"Menu","results":{"nodes":[{"entityId":555000111,"name":"Lunch","value":"Private"}]}}]}`
	polls  = `{"node":{"message":{"surveys":{"nodes":[{"id":9,"name":"Private?","expired":false,"deleted":null,
		"dateLimit":"2026-02-03T18:00:00.000Z","optionNumber":1,"summary":{"nodes":[{"id":1,"value":"Private"}]},
		"results":{"nodes":[{"entityId":555000111,"surveyOptionId":1}]}}]}}}}`
	moments = `{"node":{"moments":{"nodes":[{"id":8,"created":"2026-01-02T10:00:00.000Z","content":"Private","reaction":{"type":"LIKE"},
		"medias":{"nodes":[{"id":1,"mimetype":"image/jpeg","uri":"https://example.com/private.jpg"}]}}],"pageInfo":{}}}}`
)

// server answers the queries of one check run. Fields that are set replace the
// default answers.
type server struct {
	t           *testing.T
	inbox       string
	report      string
	polls       string
	moments     string
	unreadAfter string
	rejectRich  bool
	breakRich   bool
	status      int

	unreadCalls int
}

func or(s, fallback string) string {
	if s != "" {
		return s
	}
	return fallback
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OperationName string `json:"operationName"`
		Query         string `json:"query"`
		Variables     struct {
			ID        json.Number   `json:"id"`
			MessageID json.Number   `json:"messageId"`
			Folder    string        `json:"folder"`
			LabelIDs  []json.Number `json:"labelIds"`
		} `json:"variables"`
	}
	assert.Check(s.t, json.NewDecoder(r.Body).Decode(&req))
	assert.Check(s.t, cmp.Equal(r.Header.Get("Authorization"), "Bearer tok-test"))
	v := req.Variables
	assert.Check(s.t, v.ID != "1001" && v.MessageID != "1001", "an unread message was opened")

	if s.status != 0 {
		w.WriteHeader(s.status)
		_, _ = w.Write([]byte("Private 123456789"))
		return
	}
	var data string
	switch {
	case strings.Contains(req.Query, "viewer"):
		data = viewer
	case strings.Contains(req.Query, "surveys("):
		data = or(s.polls, polls)
	case strings.Contains(req.Query, "moments("):
		data = or(s.moments, moments)
	case strings.Contains(req.Query, "labels("):
		data = labels
	case strings.Contains(req.Query, "message(id"):
		data = `{"node":{"message":{` + content + "," + or(s.report, report) + `}}}`
	case strings.Contains(req.Query, "messages("):
		switch {
		case s.rejectRich && strings.Contains(req.Query, "surveysCount"):
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"errors":[{"message":"Cannot query 123456789 of ana@example.com"}]}`))
			return
		case v.Folder == "UNREAD_BY_NTF":
			data = unread
			if s.unreadCalls++; s.unreadCalls > 1 {
				data = or(s.unreadAfter, unread)
			}
		case v.Folder != "":
			data = empty
		case len(v.LabelIDs) > 0:
			data = labeled
		default:
			data = or(s.inbox, inbox)
			if s.breakRich && strings.Contains(req.Query, "surveysCount") {
				data = strings.Replace(data, `"surveysCount":1`, `"surveysCount":"one"`, 1)
			}
		}
	default:
		data = `{"node":{` + content + `}}`
	}
	_, _ = w.Write([]byte(`{"data":` + data + `}`))
}

func run(t *testing.T, s *server) (string, error) {
	t.Helper()
	s.t = t
	ts := httptest.NewServer(s)
	defer ts.Close()
	var out bytes.Buffer
	err := Run(context.Background(), &out, "tok-test", 200, classapp.WithEndpoint(ts.URL))
	report := out.String()
	for _, private := range []string{"Private", "example.com", "123456789", "555000111", "1002", "tok-test"} {
		assert.Check(t, !strings.Contains(report, private), "the report has %q:\n%s", private, report)
	}
	return report, err
}

func TestRun(t *testing.T) {
	report, err := run(t, &server{})
	assert.Check(t, err, report)
	for _, want := range []string{
		"ok    unread messages: 1 unread",
		"ok    messages: 2 messages, 0 without an id or a date, 0 repeated",
		"ok    label filter: 1 messages, 0 with another label",
		"ok    message (poll): text: yes, pictures in the text: 1 https:, images: 1, files: 0, report answers: 1",
		"ok    message without an inbox: opened",
		"ok    poll message 1: 1 polls, 1 open, 1 answered, 0 incomplete",
		"note  poll field dateLimit: time 0000-00-00T00:00:00.000Z",
		"note  poll field deleted: null",
		"note  poll field expired: boolean false",
		"ok    moments: 1 moments, 1 liked, 1 photos, 0 videos (0 with a thumbnail), 0 incomplete, types: image/jpeg",
		"ok    nothing changed: the unread messages are still unread",
	} {
		assert.Check(t, cmp.Contains(report, want+"\n"))
	}
}

func TestRunFindsProblems(t *testing.T) {
	for _, tt := range []struct {
		name   string
		server server
		want   string
	}{
		{"gateway error", server{status: 502}, "FAIL  viewer: HTTP status 502\n"},
		{"rejected fields", server{rejectRich: true}, "FAIL  extra message fields: the server rejected the query: Cannot query <number> of <email>"},
		{"unreadable fields", server{breakRich: true}, "FAIL  fields of listed messages: the client could not read the response"},
		{"missing report", server{report: `"reports":{"nodes":[]}`}, "FAIL  message (report): its report is missing or empty"},
		{"missing poll", server{polls: `{"node":{"message":{"surveys":{"nodes":[]}}}}`}, "FAIL  poll message 1: 0 polls"},
		{"wrong poll type", server{polls: strings.Replace(polls, `"dateLimit":"2026-02-03T18:00:00.000Z"`, `"dateLimit":12`, 1)}, "FAIL  poll message 1: classapp: decode data"},
		{"moment without an address", server{moments: strings.Replace(moments, `"uri":"https://example.com/private.jpg"`, `"uri":""`, 1)}, "FAIL  moments:"},
		{"repeated message", server{inbox: strings.Replace(inbox, `"id":1001`, `"id":1002`, 1)}, "FAIL  messages: 2 messages, 0 without an id or a date, 1 repeated"},
		{"changed read state", server{unreadAfter: empty}, "FAIL  nothing changed: 1 messages are no longer unread"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			report, err := run(t, &tt.server)
			assert.Check(t, cmp.ErrorIs(err, ErrFailed))
			assert.Check(t, cmp.Contains(report, tt.want))
		})
	}
}

func TestRunWithAnExpiredToken(t *testing.T) {
	report, err := run(t, &server{status: 401})
	assert.Check(t, cmp.ErrorIs(err, classapp.ErrUnauthorized))
	assert.Check(t, cmp.Equal(report, ""))
}

func TestOnlyQueriesAreSent(t *testing.T) {
	requests := 0
	ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	defer ts.Close()
	client, err := classapp.New("tok-test", classapp.WithEndpoint(ts.URL),
		classapp.WithHTTPClient(&http.Client{Transport: &recorder{next: http.DefaultTransport}}))
	assert.NilError(t, err)
	ctx := context.Background()
	assert.Check(t, cmp.ErrorIs(client.MarkMessagesRead(ctx, 7, []int64{1}), errNotQuery))
	assert.Check(t, cmp.ErrorIs(client.DeleteMessages(ctx, 7, []int64{1}), errNotQuery))
	assert.Check(t, cmp.ErrorIs(client.VotePoll(ctx, 7, 1, 2), errNotQuery))
	assert.Check(t, cmp.ErrorIs(client.SetMomentLiked(ctx, 7, 1, true), errNotQuery))
	assert.Check(t, cmp.Equal(requests, 0))
}
