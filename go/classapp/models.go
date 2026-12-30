package classapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// MessageFolder filters messages by folder in ListOptions.
type MessageFolder string

const (
	// FolderUnreadByNotification holds what the logged-in user has not read.
	FolderUnreadByNotification MessageFolder = "UNREAD_BY_NTF"
	// FolderRead holds what the logged-in user has read.
	FolderRead     MessageFolder = "READ"
	FolderSent     MessageFolder = "SENT"
	FolderReceived MessageFolder = "RECEIVED"
	// FolderArchived holds the archived messages, which a listing without a
	// folder leaves out.
	FolderArchived MessageFolder = "ARCHIVE"
	FolderDeleted  MessageFolder = "DELETED"
)

// MessageStatus is the per-user status applied to messages with
// Client.SetMessagesStatus. Each value is sent through the mutation that
// accepts it; see status.go.
type MessageStatus string

const (
	StatusRead    MessageStatus = "READ"
	StatusUnread  MessageStatus = "UNREAD"
	StatusDeleted MessageStatus = "DELETED"
	// StatusArchived and StatusUnarchived are accepted by the schema but have
	// not been verified against the live API.
	StatusArchived   MessageStatus = "ARCHIVED"
	StatusUnarchived MessageStatus = "UNARCHIVED"
)

// MediaType classifies a message attachment.
type MediaType string

const (
	MediaFile  MediaType = "FILE"
	MediaImage MediaType = "IMAGE"
	MediaVideo MediaType = "VIDEO"
	MediaAudio MediaType = "AUDIO"
)

// Picture is an image reference (avatar, thumbnail, ...).
type Picture struct {
	ID  int64  `json:"id"`
	URI string `json:"uri"`
	Key string `json:"key"`
}

// Organization is a school/institution on ClassApp.
type Organization struct {
	ID       int64  `json:"id"`
	Fullname string `json:"fullname"`
}

// Entity is a participant in the platform (a student, staff member, ...).
type Entity struct {
	ID       int64    `json:"id"`
	Fullname string   `json:"fullname"`
	Disabled bool     `json:"disabled"`
	Picture  *Picture `json:"picture"`
}

// User is a ClassApp login account.
type User struct {
	ID       int64  `json:"id"`
	Fullname string `json:"fullname"`
}

// ToEntity is the recipient side of a message.
type ToEntity struct {
	ID       int64  `json:"id"`
	Fullname string `json:"fullname"`
	Status   int    `json:"status"`
}

// Label is a colored message tag configured by the organization.
type Label struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Color string `json:"color"`
}

// Tag is a recipient group/segment a message was sent to.
type Tag struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Media is a file, image, video or audio attached to a message.
type Media struct {
	ID   int64     `json:"id"`
	Type MediaType `json:"type"`
	// URI is the attachment itself. For an image it is a low-resolution
	// rendition, not the full-size file; use DisplayURI or Original instead.
	URI string `json:"uri"`
	// Original is uri(size: "w1280"), the 1280px-wide rendition the web app
	// displays for images. It is empty for a query that does not request it.
	Original  string `json:"original"`
	Filename  string `json:"filename"`
	Key       string `json:"key"`
	Size      int64  `json:"size"`
	Thumbnail string `json:"thumbnail"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
}

// DisplayURI returns the URI to show and to open. Images use the wider
// rendition in Original, because URI is a low-resolution one; every other type
// uses URI.
func (m Media) DisplayURI() string {
	if m.Type == MediaImage && m.Original != "" {
		return m.Original
	}
	return m.URI
}

// ViewerEntity is one of the entities linked to the logged-in user. Its ID is
// the entityId value used by the message operations.
type ViewerEntity struct {
	ID           int64        `json:"id"`
	Fullname     string       `json:"fullname"`
	Type         string       `json:"type"`
	Disabled     bool         `json:"disabled"`
	Organization Organization `json:"organization"`
}

// Viewer is the currently authenticated user.
type Viewer struct {
	ID       int64          `json:"id"`
	Fullname string         `json:"fullname"`
	Email    string         `json:"email"`
	Phone    string         `json:"phone"`
	Language string         `json:"language"`
	Created  time.Time      `json:"created"`
	Entities []ViewerEntity `json:"entities"`
}

// Message is a message as listed in an inbox. It carries metadata and counts;
// use Client.Message to fetch the full body and attachments (MessageDetail).
type Message struct {
	ID              int64     `json:"id"`
	Summary         string    `json:"summary"`
	StatusText      string    `json:"statusText"`
	Status          int       `json:"status"`
	Type            string    `json:"type"`
	Created         time.Time `json:"created"`
	SentAt          time.Time `json:"sentAt"`
	Pin             bool      `json:"pin"`
	Public          bool      `json:"public"`
	RecipientsCount int       `json:"recipientsCount"`
	ImagesCount     int       `json:"imagesCount"`
	VideosCount     int       `json:"videosCount"`
	AudiosCount     int       `json:"audiosCount"`
	FilesCount      int       `json:"filesCount"`
	Entity          Entity    `json:"entity"`
	User            User      `json:"user"`
	ToEntity        ToEntity  `json:"toEntity"`
	Label           Label     `json:"label"`

	// The fields below are undocumented extras the official app uses for its
	// row icons (docs/API.md 10.2). They are zero when the server rejected
	// them and MessagesPage fell back to the documented query.

	// Unread is not the viewer's read state, despite its name: like StatusText
	// and Status it is per recipient entity, so it is shared by every guardian
	// of a student. Use Client.UnreadMessageIDs instead.
	Unread           LenientBool `json:"unread"`
	SurveysCount     int         `json:"surveysCount"`
	ChargesCount     int         `json:"chargesCount"`
	ReportsCount     int         `json:"reportsCount"`
	FormsCount       int         `json:"formsCount"`
	CommitmentsCount int         `json:"commitmentsCount"`
}

// LenientBool is a flag the server may send in several shapes: a boolean, a
// number, a string or null. False, zero, null and the strings "", "0", "false"
// and "no" are false; everything else is true, such as the time at which
// something was deleted. An object or a list does not decode.
type LenientBool bool

func (b *LenientBool) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	switch {
	case len(data) == 0, bytes.Equal(data, []byte("null")):
		*b = false
		return nil
	case bytes.Equal(data, []byte("true")):
		*b = true
		return nil
	case bytes.Equal(data, []byte("false")):
		*b = false
		return nil
	}
	if data[0] == '"' {
		var str string
		if err := json.Unmarshal(data, &str); err != nil {
			return err
		}
		switch strings.ToLower(strings.TrimSpace(str)) {
		case "", "false", "no", "0":
			*b = false
		default:
			*b = true
		}
		return nil
	}
	f, err := strconv.ParseFloat(string(data), 64)
	if err != nil {
		return fmt.Errorf("classapp: cannot decode %s as a boolean", truncate(data, 32))
	}
	*b = f != 0
	return nil
}

// MessageDetail is the full contents of a single message.
type MessageDetail struct {
	ID              int64     `json:"id"`
	Subject         string    `json:"subject"`
	Content         string    `json:"content"`
	Summary         string    `json:"summary"`
	StatusText      string    `json:"statusText"`
	Pin             bool      `json:"pin"`
	Public          bool      `json:"public"`
	RecipientsCount int       `json:"recipientsCount"`
	Created         time.Time `json:"created"`
	SentAt          time.Time `json:"sentAt"`
	Entity          Entity    `json:"entity"`
	User            User      `json:"user"`
	ToEntity        ToEntity  `json:"toEntity"`
	Label           Label     `json:"label"`
	Tags            []Tag     `json:"tags"`
	Medias          []Media   `json:"medias"`
	// Links is only requested by the plain message query; it is always empty
	// on a detail fetched with Client.MessageForEntity.
	Links []any `json:"links"`
	// Rendered is the body as the server renders it to HTML, and is what the
	// official app displays. Only Client.MessageForEntity requests it.
	Rendered string `json:"rendered"`
	// Reports are the field/value cards attached to the message. Only
	// Client.MessageForEntity requests them.
	Reports []Report `json:"reports"`
}

// Body returns the message body to display: Rendered when the server supplied
// it, otherwise Content. Both are empty on a message that carries only a report
// (a daily menu, for example); show Reports in that case.
func (m MessageDetail) Body() string {
	if m.Rendered != "" {
		return m.Rendered
	}
	return m.Content
}

// Report is a card of answered fields attached to a message.
type Report struct {
	ID      int64          `json:"id"`
	Name    string         `json:"name"`
	Results []ReportResult `json:"results"`
}

// ResultsForEntity narrows the results to one recipient: those addressed to
// entityID plus the ones shared by every recipient. It returns every result
// when entityID is zero or when no result is addressed to it, so a report that
// is the same for everyone is never emptied out.
func (r Report) ResultsForEntity(entityID int64) []ReportResult {
	if entityID == 0 {
		return r.Results
	}
	found := false
	for _, res := range r.Results {
		if res.EntityID != nil && *res.EntityID == entityID {
			found = true
			break
		}
	}
	if !found {
		return r.Results
	}
	out := make([]ReportResult, 0, len(r.Results))
	for _, res := range r.Results {
		if res.EntityID == nil || *res.EntityID == 0 || *res.EntityID == entityID {
			out = append(out, res)
		}
	}
	return out
}

// ReportResult is one answered field of a Report.
type ReportResult struct {
	ReportFieldID int64 `json:"reportFieldId"`
	// EntityID is the recipient the answer belongs to. It is nil on a report
	// whose answers are the same for every recipient.
	EntityID *int64 `json:"entityId"`
	Name     string `json:"name"`
	// Type is the field kind: TEXT, SELECT, CHECK, ...
	Type  string      `json:"type"`
	Value ReportValue `json:"value"`
}

// ReportValue is a report answer. The server sends a plain string, a list of
// strings for SELECT and CHECK fields, or that same list JSON-encoded inside a
// string; all three decode to the same slice.
type ReportValue []string

// String joins the values with ", ", which is how the official app shows them.
func (v ReportValue) String() string { return strings.Join(v, ", ") }

func (v *ReportValue) UnmarshalJSON(data []byte) error {
	var out []string
	if err := appendReportValue(&out, data, 0); err != nil {
		return err
	}
	*v = out
	return nil
}

// maxReportValueDepth caps the recursion of appendReportValue, so a value that
// nests JSON-encoded arrays cannot loop.
const maxReportValueDepth = 3

// appendReportValue flattens one JSON value into out. A string that looks like
// a JSON array is decoded as one, falling back to the literal string when that
// fails; anything that is not a string or an array is appended verbatim.
func appendReportValue(out *[]string, data []byte, depth int) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		return nil
	}
	switch data[0] {
	case '"':
		var str string
		if err := json.Unmarshal(data, &str); err != nil {
			return err
		}
		if trimmed := strings.TrimSpace(str); strings.HasPrefix(trimmed, "[") && depth < maxReportValueDepth {
			nested := *out
			if err := appendReportValue(&nested, []byte(trimmed), depth+1); err == nil {
				*out = nested
				return nil
			}
		}
		if str != "" {
			*out = append(*out, str)
		}
	case '[':
		if depth >= maxReportValueDepth {
			*out = append(*out, string(data))
			return nil
		}
		var items []json.RawMessage
		if err := json.Unmarshal(data, &items); err != nil {
			return err
		}
		for _, item := range items {
			if err := appendReportValue(out, item, depth+1); err != nil {
				return err
			}
		}
	default:
		*out = append(*out, string(data))
	}
	return nil
}
