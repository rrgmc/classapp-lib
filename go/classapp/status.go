package classapp

import (
	"context"
	"fmt"
	"slices"
)

// createMessageStatusInBatchInput is the input payload for the batch status
// mutation. It carries deletion (and archiving); read and unread go through
// updateRecipientInBatchInput instead.
type createMessageStatusInBatchInput struct {
	EntityID   int64   `json:"entityId"`
	MessagesID []int64 `json:"messagesId"`
	Status     string  `json:"status"`
}

// updateRecipientInBatchInput is the input payload for the recipient status
// mutation, which carries read, unread, archive and unarchive. The two boolean
// fields are always sent, with the values the web app uses; omitting them is
// not known to work.
type updateRecipientInBatchInput struct {
	EntityID           int64   `json:"entityId"`
	MessagesID         []int64 `json:"messagesId"`
	Status             string  `json:"status"`
	DeleteNotification bool    `json:"deleteNotification"`
	LegacyMode         bool    `json:"legacyMode"`
}

// statusRoute maps a status to the mutation that accepts it and to the value
// that mutation expects. recipient selects updateRecipientInBatch over
// createMessageStatusInBatch.
//
// The two mutations do not overlap: createMessageStatusInBatch rejects READ and
// UNREAD ("Expected type \"MessageStatusEnum\"") and updateRecipientInBatch has
// no DELETED. Its unread value is also spelled AS_UNREAD (docs/API.md 5.5).
func statusRoute(status MessageStatus) (recipient bool, wire string, ok bool) {
	switch status {
	case StatusRead:
		return true, "READ", true
	case StatusUnread:
		return true, "AS_UNREAD", true
	case StatusArchived:
		return true, "ARCHIVED", true
	case StatusUnarchived:
		return true, "UNARCHIVED", true
	case StatusDeleted:
		return false, "DELETED", true
	}
	return false, "", false
}

// SetMessagesStatus applies status to a batch of messages in the given inbox.
// It is a no-op when ids is empty.
//
// Large batches are split into requests of at most the client's batch size (see
// WithBatchSize), as the web app does. The requests are not a transaction: when
// one fails, the chunks before it have already been applied.
func (c *Client) SetMessagesStatus(ctx context.Context, entityID int64, ids []int64, status MessageStatus) error {
	if len(ids) == 0 {
		return nil
	}
	recipient, wire, ok := statusRoute(status)
	if !ok {
		return fmt.Errorf("classapp: unsupported message status %q", status)
	}
	if entityID == 0 {
		return errEntityRequired
	}
	for chunk := range slices.Chunk(ids, c.batchSize) {
		var (
			op   operation
			vars map[string]any
		)
		if recipient {
			op = opUpdateRecipientInBatch
			vars = map[string]any{
				"input": updateRecipientInBatchInput{
					EntityID:           entityID,
					MessagesID:         chunk,
					Status:             wire,
					DeleteNotification: true,
					LegacyMode:         false,
				},
			}
		} else {
			op = opCreateMessageStatusInBatch
			vars = map[string]any{
				"input": createMessageStatusInBatchInput{
					EntityID:   entityID,
					MessagesID: chunk,
					Status:     wire,
				},
			}
		}
		if err := c.execute(ctx, op, vars, nil); err != nil {
			return fmt.Errorf("classapp: set status %s on %d message(s) starting at id %d: %w",
				status, len(chunk), chunk[0], err)
		}
	}
	return nil
}

// DeleteMessages marks the given messages as deleted for the current user.
//
// The web app undoes this with a deleteMessageStatusInBatch mutation
// ("recoverForMe"); only its name is known, so this client does not implement
// it. A deleted message can still be listed with FolderDeleted.
func (c *Client) DeleteMessages(ctx context.Context, entityID int64, ids []int64) error {
	return c.SetMessagesStatus(ctx, entityID, ids, StatusDeleted)
}

// MarkMessagesRead marks the given messages as read.
func (c *Client) MarkMessagesRead(ctx context.Context, entityID int64, ids []int64) error {
	return c.SetMessagesStatus(ctx, entityID, ids, StatusRead)
}

// MarkMessagesUnread marks the given messages as unread.
func (c *Client) MarkMessagesUnread(ctx context.Context, entityID int64, ids []int64) error {
	return c.SetMessagesStatus(ctx, entityID, ids, StatusUnread)
}
