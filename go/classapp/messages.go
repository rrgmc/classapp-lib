package classapp

import (
	"context"
	"fmt"
	"iter"
)

// defaultMessagesLimit is the page size of a message listing, as used by the web
// client.
const defaultMessagesLimit = 25

// ListOptions selects, filters and paginates a message listing.
type ListOptions struct {
	// EntityID is the inbox to read: the ID of one of Viewer.Entities. Required.
	EntityID int64
	// Folder optionally restricts the listing to a folder.
	Folder MessageFolder
	// LabelIDs optionally restricts the listing to messages with any of these
	// labels.
	LabelIDs []int64
	// RecipientIDs optionally restricts the listing to these recipients.
	RecipientIDs []int64
	// Search optionally filters by a free-text search term.
	Search string
	// Limit is the page size. Defaults to 25 when 0.
	Limit int
	// Offset is the number of messages to skip.
	Offset int
}

func (o ListOptions) variables() map[string]any {
	labelIDs := o.LabelIDs
	if labelIDs == nil {
		labelIDs = []int64{}
	}
	vars := map[string]any{
		"entityId": o.EntityID,
		"limit":    pageSize(o.Limit, defaultMessagesLimit),
		"offset":   o.Offset,
		"labelIds": labelIDs,
		"search":   o.Search,
	}
	if o.Folder != "" {
		vars["folder"] = string(o.Folder)
	}
	if o.RecipientIDs != nil {
		vars["recipientIds"] = o.RecipientIDs
	}
	return vars
}

// MessagesPage fetches a single page of messages for the given options.
//
// It first asks for the undocumented extra fields the official app uses (see
// Message); if the server rejects them it retries with the documented query and
// leaves them zero for the rest of the client's life. A network failure or an
// expired session is returned as-is and does not disable them.
func (c *Client) MessagesPage(ctx context.Context, opts ListOptions) ([]Message, PageInfo, error) {
	if opts.EntityID == 0 {
		return nil, PageInfo{}, errEntityRequired
	}
	if c.richMessages.Load() {
		messages, info, err := c.messagesPage(ctx, opEntityMessagesRich, opts)
		if err == nil {
			return messages, info, nil
		}
		if !retryWithoutExtras(err) {
			return nil, PageInfo{}, err
		}
		c.richMessages.Store(false)
	}
	return c.messagesPage(ctx, opEntityMessages, opts)
}

func (c *Client) messagesPage(ctx context.Context, op operation, opts ListOptions) ([]Message, PageInfo, error) {
	var data struct {
		Node *struct {
			Messages struct {
				Nodes    []Message `json:"nodes"`
				PageInfo PageInfo  `json:"pageInfo"`
			} `json:"messages"`
		} `json:"node"`
	}
	if err := c.execute(ctx, op, opts.variables(), &data); err != nil {
		return nil, PageInfo{}, err
	}
	if data.Node == nil {
		return nil, PageInfo{}, fmt.Errorf("%w: entity %d", ErrNotFound, opts.EntityID)
	}
	return data.Node.Messages.Nodes, data.Node.Messages.PageInfo, nil
}

// Messages returns an iterator over all messages matching opts, transparently
// fetching successive pages. Iteration stops on the first error (yielded with an
// empty message) or when the caller stops ranging.
//
// The Limit field of opts controls the page size; Offset sets the starting
// point. Ranging over the sequence walks every remaining page.
func (c *Client) Messages(ctx context.Context, opts ListOptions) iter.Seq2[Message, error] {
	limit := pageSize(opts.Limit, defaultMessagesLimit)
	return paginate(opts.Offset, limit, func(offset int) ([]Message, PageInfo, error) {
		page := opts
		page.Limit, page.Offset = limit, offset
		return c.MessagesPage(ctx, page)
	})
}

// messageNode mirrors the shape of a message in both detail queries. The
// connection wrappers shadow the flat slices of the embedded MessageDetail;
// they are flattened into it by detail.
type messageNode struct {
	MessageDetail
	Tags struct {
		Nodes []Tag `json:"nodes"`
	} `json:"tags"`
	Medias struct {
		Nodes []Media `json:"nodes"`
	} `json:"medias"`
	Reports struct {
		Nodes []struct {
			ID      int64  `json:"id"`
			Name    string `json:"name"`
			Results struct {
				Nodes []ReportResult `json:"nodes"`
			} `json:"results"`
		} `json:"nodes"`
	} `json:"reports"`
}

func (n *messageNode) detail() *MessageDetail {
	msg := n.MessageDetail
	msg.Tags = n.Tags.Nodes
	msg.Medias = n.Medias.Nodes
	if len(n.Reports.Nodes) > 0 {
		msg.Reports = make([]Report, 0, len(n.Reports.Nodes))
		for _, r := range n.Reports.Nodes {
			msg.Reports = append(msg.Reports, Report{ID: r.ID, Name: r.Name, Results: r.Results.Nodes})
		}
	}
	return &msg
}

// Message fetches the full contents of a single message by its ID, including
// its body (Content), attachments and tags.
//
// This is the plain form of the query, which does not carry the rendered body
// or attached reports. Use MessageForEntity when the inbox is known.
func (c *Client) Message(ctx context.Context, id int64) (*MessageDetail, error) {
	var data struct {
		Node *messageNode `json:"node"`
	}
	vars := map[string]any{"id": id}
	if err := c.execute(ctx, opMessage, vars, &data); err != nil {
		return nil, err
	}
	if data.Node == nil {
		return nil, fmt.Errorf("%w: message %d", ErrNotFound, id)
	}
	return data.Node.detail(), nil
}

// MessageForEntity fetches a message the way the web app reads it for a
// recipient: through the inbox entityID, which also yields the server-rendered
// body (MessageDetail.Rendered, preferred over Content by Body) and the reports
// attached to it (MessageDetail.Reports). It falls back to Message when the
// server rejects that form of the query.
//
// MessageDetail.Links is always empty on this path; the query does not request
// it. The report results are returned as the server sent them, which on a
// message sent to many recipients includes other recipients' answers; narrow
// them with Report.ResultsForEntity(entityID).
func (c *Client) MessageForEntity(ctx context.Context, entityID, id int64) (*MessageDetail, error) {
	if entityID == 0 {
		return nil, errEntityRequired
	}
	var data struct {
		Node *struct {
			Message *messageNode `json:"message"`
		} `json:"node"`
	}
	vars := map[string]any{"entityId": entityID, "id": id}
	err := c.execute(ctx, opEntityMessage, vars, &data)
	switch {
	case err == nil && data.Node != nil && data.Node.Message != nil:
		return data.Node.Message.detail(), nil
	case err != nil && !retryWithoutExtras(err):
		return nil, err
	}
	return c.Message(ctx, id)
}

// UnreadMessageIDs returns the IDs of the messages the official app shows as
// unread for the logged-in user, in the inbox of entityID.
//
// Listing the UNREAD_BY_NTF folder is the only reliable per-user read state:
// Message.StatusText, Message.Status and Message.Unread are all per recipient
// entity, so they are shared by every guardian of a student (docs/API.md 10.1).
func (c *Client) UnreadMessageIDs(ctx context.Context, entityID int64) ([]int64, error) {
	var ids []int64
	opts := ListOptions{
		EntityID: entityID,
		Folder:   FolderUnreadByNotification,
		Limit:    50,
	}
	for msg, err := range c.Messages(ctx, opts) {
		if err != nil {
			return nil, err
		}
		ids = append(ids, msg.ID)
	}
	return ids, nil
}

// WebAppURL is the base URL of the ClassApp web app, which serves the pages a
// message can be opened in. It is not the API endpoint (see WithEndpoint).
const WebAppURL = "https://classapp.com.br"

// MessageWebURL returns the address of a message's page in the ClassApp web
// app, as read by the inbox entityID. Taken from the web client's routes and
// not verified against the live site.
func MessageWebURL(entityID, messageID int64) string {
	return fmt.Sprintf("%s/entities/%d/messages/%d", WebAppURL, entityID, messageID)
}
