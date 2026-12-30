// Package livecheck runs the read operations of the classapp package against a
// server and reports whether they work. The report has no names, ids or message
// text, so it can be shared.
package livecheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/rrgmc/classapp-lib/go/classapp"
)

const (
	pageSize   = 50
	maxPolls   = 5
	maxMoments = 40
)

type checker struct {
	w      io.Writer
	client *classapp.Client
	rec    *recorder
	scan   int
	failed int
}

// ErrFailed reports that at least one check failed. The report says which.
var ErrFailed = errors.New("some checks failed")

// Run checks every inbox of the user of token, looking at up to scan messages of
// each, and writes the report to w. When the server rejects the token, it returns
// classapp.ErrUnauthorized and writes nothing.
func Run(ctx context.Context, w io.Writer, token string, scan int, opts ...classapp.Option) error {
	rec := &recorder{next: http.DefaultTransport}
	opts = append(slices.Clone(opts),
		classapp.WithHTTPClient(&http.Client{Transport: rec, Timeout: 30 * time.Second}))
	client, err := classapp.New(token, opts...)
	if err != nil {
		return err
	}
	c := &checker{w: w, client: client, rec: rec, scan: scan}

	viewer, err := client.Viewer(ctx)
	if errors.Is(err, classapp.ErrUnauthorized) {
		return classapp.ErrUnauthorized
	}
	if err != nil {
		c.fail("viewer", err)
		return ErrFailed
	}
	c.expect("viewer", viewer.ID != 0 && len(viewer.Entities) > 0, "%d inboxes", len(viewer.Entities))
	for i, entity := range viewer.Entities {
		fmt.Fprintf(w, "\nInbox %d\n", i+1)
		c.inbox(ctx, entity.ID)
	}

	if c.failed > 0 {
		fmt.Fprintf(w, "\nChecks that failed: %d.\n", c.failed)
		return ErrFailed
	}
	fmt.Fprintln(w, "\nEvery check passed. A note is something this account could not confirm.")
	return nil
}

func (c *checker) inbox(ctx context.Context, entityID int64) {
	labels, err := c.client.Labels(ctx, entityID)
	if err != nil {
		c.fail("labels", err)
	} else {
		c.expect("labels", !slices.ContainsFunc(labels, func(l classapp.Label) bool { return l.ID == 0 || l.Title == "" }),
			"%d labels", len(labels))
	}

	c.rec.take()
	before, err := c.client.UnreadMessageIDs(ctx, entityID)
	// The first list of messages: it decides which fields the client asks for.
	c.fallback("extra message fields", c.rec.take())
	if err != nil {
		// Without it, an unread message can't be told from a read one.
		c.fail("unread messages", err)
		return
	}
	c.expect("unread messages", !slices.Contains(before, 0), "%d unread", len(before))

	msgs := c.messages(ctx, entityID)
	c.folders(ctx, entityID)
	c.labelFilter(ctx, entityID, msgs)

	// Opening a message is not known to mark it read, but be careful.
	read := slices.DeleteFunc(msgs, func(m classapp.Message) bool { return slices.Contains(before, m.ID) })
	c.details(ctx, entityID, read)
	c.polls(ctx, entityID, read)
	c.moments(ctx, entityID)

	after, err := c.client.UnreadMessageIDs(ctx, entityID)
	if err != nil {
		c.fail("nothing changed", err)
		return
	}
	lost := 0
	for _, id := range before {
		if !slices.Contains(after, id) {
			lost++
		}
	}
	if lost > 0 {
		c.expect("nothing changed", false, "%d messages are no longer unread; did you read them elsewhere meanwhile?", lost)
		return
	}
	c.expect("nothing changed", true, "the unread messages are still unread")
}

func (c *checker) messages(ctx context.Context, entityID int64) []classapp.Message {
	var msgs []classapp.Message
	for offset := 0; offset < c.scan; offset += pageSize {
		page, info, err := c.client.MessagesPage(ctx, classapp.ListOptions{
			EntityID: entityID, Limit: min(pageSize, c.scan-offset), Offset: offset,
		})
		if err != nil {
			c.fail("messages", err)
			return msgs
		}
		msgs = append(msgs, page...)
		if !info.HasNextPage || len(page) == 0 {
			break
		}
	}
	c.fallback("fields of listed messages", c.rec.take())

	seen := map[int64]bool{}
	incomplete, repeated := 0, 0
	for _, m := range msgs {
		if m.ID == 0 || m.Created.IsZero() {
			incomplete++
		}
		if seen[m.ID] {
			repeated++
		}
		seen[m.ID] = true
	}
	c.expect("messages", incomplete == 0 && repeated == 0,
		"%d messages, %d without an id or a date, %d repeated", len(msgs), incomplete, repeated)
	return msgs
}

// folders lists one message of the folders that have no check of their own.
func (c *checker) folders(ctx context.Context, entityID int64) {
	for _, folder := range []classapp.MessageFolder{
		classapp.FolderRead, classapp.FolderReceived, classapp.FolderSent, classapp.FolderArchived, classapp.FolderDeleted,
	} {
		name := "folder " + string(folder)
		page, _, err := c.client.MessagesPage(ctx, classapp.ListOptions{EntityID: entityID, Folder: folder, Limit: 1})
		if err != nil {
			c.fail(name, err)
			continue
		}
		c.expect(name, len(page) <= 1, "accepted")
	}
}

func (c *checker) labelFilter(ctx context.Context, entityID int64, msgs []classapp.Message) {
	i := slices.IndexFunc(msgs, func(m classapp.Message) bool { return m.Label.ID != 0 })
	if i < 0 {
		c.note("label filter", "no message has a label")
		return
	}
	label := msgs[i].Label.ID
	page, _, err := c.client.MessagesPage(ctx, classapp.ListOptions{EntityID: entityID, LabelIDs: []int64{label}, Limit: 10})
	if err != nil {
		c.fail("label filter", err)
		return
	}
	other := 0
	for _, m := range page {
		if m.Label.ID != label {
			other++
		}
	}
	c.expect("label filter", len(page) > 0 && other == 0, "%d messages, %d with another label", len(page), other)
}

func (c *checker) details(ctx context.Context, entityID int64, msgs []classapp.Message) {
	if len(msgs) == 0 {
		c.note("message", "no message that is already read")
		return
	}
	kinds := []struct {
		name string
		has  func(classapp.Message) bool
	}{
		{"any", func(classapp.Message) bool { return true }},
		{"images", func(m classapp.Message) bool { return m.ImagesCount > 0 }},
		{"files", func(m classapp.Message) bool { return m.FilesCount > 0 }},
		{"report", func(m classapp.Message) bool { return m.ReportsCount > 0 }},
		{"poll", func(m classapp.Message) bool { return m.SurveysCount > 0 }},
	}
	for _, kind := range kinds {
		name := "message (" + kind.name + ")"
		i := slices.IndexFunc(msgs, kind.has)
		if i < 0 {
			c.note(name, "no such message that is already read")
			continue
		}
		c.rec.take()
		m, err := c.client.MessageForEntity(ctx, entityID, msgs[i].ID)
		if err != nil {
			c.fail(name, err)
			continue
		}
		c.fallback(name+" as the inbox sees it", c.rec.take())
		c.detail(name, entityID, msgs[i], m)
	}

	m, err := c.client.Message(ctx, msgs[0].ID)
	if err != nil {
		c.fail("message without an inbox", err)
		return
	}
	c.expect("message without an inbox", m.ID == msgs[0].ID, "opened")
}

func (c *checker) detail(name string, entityID int64, listed classapp.Message, m *classapp.MessageDetail) {
	var problems []string
	if m.ID != listed.ID {
		problems = append(problems, "it is another message")
	}
	images, files, unusable := 0, 0, 0
	for _, media := range m.Medias {
		switch media.Type {
		case classapp.MediaImage:
			images++
		case classapp.MediaFile:
			files++
		}
		if media.DisplayURI() == "" {
			unusable++
		}
	}
	if images < listed.ImagesCount || files < listed.FilesCount {
		problems = append(problems, "it has fewer attachments than the list says")
	}
	if unusable > 0 {
		problems = append(problems, "an attachment has no address")
	}
	answers := 0
	for _, r := range m.Reports {
		answers += len(r.ResultsForEntity(entityID))
	}
	if listed.ReportsCount > 0 && answers == 0 {
		problems = append(problems, "its report is missing or empty")
	}
	text := fmt.Sprintf("text: %s, pictures in the text: %s, images: %d, files: %d, report answers: %d",
		yesNo(m.Body() != ""), pictures(m.Body()), images, files, answers)
	if len(problems) > 0 {
		text = strings.Join(problems, "; ") + " (" + text + ")"
	}
	c.expect(name, len(problems) == 0, "%s", text)
}

func (c *checker) polls(ctx context.Context, entityID int64, msgs []classapp.Message) {
	types := map[string]map[string]bool{}
	checked := 0
	for _, m := range msgs {
		if m.SurveysCount == 0 {
			continue
		}
		if checked++; checked > maxPolls {
			break
		}
		name := fmt.Sprintf("poll message %d", checked)
		c.rec.take()
		polls, err := c.client.Polls(ctx, entityID, m.ID)
		surveyTypes(types, c.rec.take())
		if err != nil {
			c.fail(name, err)
			continue
		}
		incomplete, open, answered := 0, 0, 0
		for _, p := range polls {
			unknown := slices.ContainsFunc(p.Chosen, func(id int64) bool {
				return !slices.ContainsFunc(p.Options, func(o classapp.PollOption) bool { return o.ID == id })
			})
			if p.ID == 0 || p.Name == "" || len(p.Options) == 0 || p.MaxChoices < 1 || unknown {
				incomplete++
			}
			if !p.Expired && !p.Deleted {
				open++
			}
			if len(p.Chosen) > 0 {
				answered++
			}
		}
		c.expect(name, len(polls) > 0 && incomplete == 0,
			"%d polls, %d open, %d answered, %d incomplete", len(polls), open, answered, incomplete)
	}
	if checked == 0 {
		c.note("polls", "no message with a poll that is already read")
		return
	}
	for _, field := range slices.Sorted(maps.Keys(types)) {
		c.note("poll field "+field, strings.Join(slices.Sorted(maps.Keys(types[field])), ", "))
	}
}

func (c *checker) moments(ctx context.Context, entityID int64) {
	moments, _, err := c.client.MomentsPage(ctx, classapp.MomentOptions{EntityID: entityID, Limit: maxMoments})
	var rejected classapp.GraphQLErrors
	if errors.As(err, &rejected) && !errors.Is(err, classapp.ErrUnauthorized) {
		c.note("moments", "the server refused; the school may not use them: "+describe(err))
		return
	}
	if err != nil {
		c.fail("moments", err)
		return
	}
	incomplete, liked, photos, videos, thumbnails := 0, 0, 0, 0, 0
	types := map[string]bool{}
	for _, m := range moments {
		if m.ID == 0 || m.Created.IsZero() {
			incomplete++
		}
		if m.Liked {
			liked++
		}
		for _, media := range m.Medias {
			types[media.MimeType] = true
			if media.DisplayURI() == "" {
				incomplete++
			}
			if !strings.HasPrefix(media.MimeType, "video/") {
				photos++
				continue
			}
			videos++
			if media.Thumbnail != "" {
				thumbnails++
			}
		}
	}
	c.expect("moments", incomplete == 0, "%d moments, %d liked, %d photos, %d videos (%d with a thumbnail), %d incomplete, types: %s",
		len(moments), liked, photos, videos, thumbnails, incomplete, strings.Join(slices.Sorted(maps.Keys(types)), " "))
}

// fallback reports whether the server accepted the first form of a query. The
// client hides a rejection, because it then sends another form.
func (c *checker) fallback(name string, calls []call) {
	for _, call := range calls {
		if len(call.errors) > 0 {
			c.expect(name, false, "the server rejected the query: %s", redact(strings.Join(call.errors, "; ")))
			return
		}
		if call.query != calls[0].query {
			c.expect(name, false, "the client could not read the response and sent another query")
			return
		}
	}
}

func (c *checker) fail(name string, err error) { c.expect(name, false, "%s", describe(err)) }

func (c *checker) note(name, text string) { c.result("note", name, text) }

func (c *checker) expect(name string, ok bool, format string, args ...any) {
	status := "ok"
	if !ok {
		status = "FAIL"
		c.failed++
	}
	c.result(status, name, fmt.Sprintf(format, args...))
}

func (c *checker) result(status, name, text string) {
	fmt.Fprintf(c.w, "%-4s  %s: %s\n", status, name, text)
}

// describe returns err without anything that could be private.
func describe(err error) string {
	var status *classapp.HTTPStatusError
	if errors.As(err, &status) {
		return fmt.Sprintf("HTTP status %d", status.StatusCode) // without the body
	}
	return redact(err.Error())
}

var (
	longNumber = regexp.MustCompile(`[0-9]{4,}`)
	email      = regexp.MustCompile(`[^\s"'<>]+@[^\s"'<>]+`)
)

// redact hides ids, phone numbers and emails in the text of an error.
func redact(s string) string {
	return longNumber.ReplaceAllString(email.ReplaceAllString(s, "<email>"), "<number>")
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

var imageSource = regexp.MustCompile(`(?i)<img\b[^>]*?\bsrc\s*=\s*["']?\s*([a-z]+:|//)?`)

// pictures counts the pictures inside a message's HTML by the start of their address.
func pictures(html string) string {
	counts := map[string]int{}
	total := 0
	for _, m := range imageSource.FindAllStringSubmatch(html, -1) {
		scheme := strings.ToLower(m[1])
		if scheme == "" {
			scheme = "other"
		}
		counts[scheme]++
		total++
	}
	if total == 0 {
		return "0"
	}
	var parts []string
	for _, scheme := range slices.Sorted(maps.Keys(counts)) {
		parts = append(parts, fmt.Sprintf("%d %s", counts[scheme], scheme))
	}
	return strings.Join(parts, " + ")
}

// surveyTypes adds the JSON types of the poll fields that docs/API.md §5.4.2 does
// not know for every kind of poll.
func surveyTypes(types map[string]map[string]bool, calls []call) {
	for _, call := range calls {
		var data struct {
			Node struct {
				Message struct {
					Surveys struct {
						Nodes []map[string]json.RawMessage `json:"nodes"`
					} `json:"surveys"`
				} `json:"message"`
			} `json:"node"`
		}
		if json.Unmarshal(call.data, &data) != nil {
			continue
		}
		for _, survey := range data.Node.Message.Surveys.Nodes {
			for _, field := range []string{"expired", "deleted", "dateLimit", "optionNumber"} {
				if types[field] == nil {
					types[field] = map[string]bool{}
				}
				types[field][jsonType(survey[field])] = true
			}
		}
	}
}

var timestamp = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}[T ][0-9:.]+(Z|[+-][0-9:]+)?$`)

// jsonType names the type of a JSON value. A time shows its format, in zeros.
func jsonType(raw json.RawMessage) string {
	var v any
	if raw == nil || json.Unmarshal(raw, &v) != nil {
		return "missing"
	}
	switch v := v.(type) {
	case nil:
		return "null"
	case bool:
		return fmt.Sprintf("boolean %t", v)
	case float64:
		return "number"
	case string:
		if timestamp.MatchString(v) {
			return "time " + regexp.MustCompile(`[0-9]`).ReplaceAllString(v, "0")
		}
		return "string"
	default:
		return "object or list"
	}
}
