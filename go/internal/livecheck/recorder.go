package livecheck

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// call is one GraphQL request and what came back.
type call struct {
	query  string
	errors []string
	data   json.RawMessage
}

// recorder sends GraphQL queries and remembers the responses. It refuses
// everything else, so that no check can change anything on the server.
type recorder struct {
	next  http.RoundTripper
	calls []call
}

var errNotQuery = errors.New("refused: only queries are allowed")

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	req.Body.Close()
	if err != nil {
		return nil, err
	}
	var request struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		return nil, fmt.Errorf("%w: %w", errNotQuery, err)
	}
	// A document holds one operation; looking for "mutation" anywhere also
	// covers one that holds several.
	if !strings.HasPrefix(request.Query, "query ") || strings.Contains(request.Query, "mutation") {
		return nil, errNotQuery
	}

	req = req.Clone(req.Context())
	req.Body = io.NopCloser(bytes.NewReader(body))
	resp, err := r.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(data))

	var envelope struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	// The client reports a response that is not JSON.
	_ = json.Unmarshal(data, &envelope)
	c := call{query: request.Query, data: envelope.Data}
	for _, e := range envelope.Errors {
		c.errors = append(c.errors, e.Message)
	}
	r.calls = append(r.calls, c)
	return resp, nil
}

// take returns the calls since the last take.
func (r *recorder) take() []call {
	calls := r.calls
	r.calls = nil
	return calls
}
