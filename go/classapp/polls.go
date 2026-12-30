package classapp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

// PollOption is one of the answers a Poll offers.
type PollOption struct {
	ID    int64  `json:"id"`
	Value string `json:"value"`
}

// Poll is a poll attached to a message, as one inbox sees it. The API calls it a
// survey.
type Poll struct {
	ID int64 `json:"id"`
	// Name is the question.
	Name string `json:"name"`
	// Options are the answers to choose from, sorted by ID.
	Options []PollOption `json:"options"`
	// MaxChoices is how many options one entity may choose in total.
	MaxChoices int `json:"maxChoices"`
	// Deadline is zero when there is none. It holds the sender's wall-clock time
	// marked as UTC: show it as it is, without converting it to a local time.
	Deadline time.Time `json:"deadline"`
	Expired  bool      `json:"expired"`
	Deleted  bool      `json:"deleted"`
	// Chosen are the IDs of the options this inbox already chose. An answer is
	// final.
	Chosen []int64 `json:"chosen"`
}

// Open reports whether the poll still takes answers.
func (p Poll) Open() bool { return !p.Expired && !p.Deleted }

// Remaining returns how many more options the inbox can choose now.
func (p Poll) Remaining() int {
	if !p.Open() {
		return 0
	}
	return max(p.MaxChoices-len(p.Chosen), 0)
}

// CanChoose reports whether the inbox can choose the option now.
func (p Poll) CanChoose(optionID int64) bool {
	return p.Remaining() > 0 && !slices.Contains(p.Chosen, optionID)
}

// surveyNode mirrors a poll as the server sends it.
type surveyNode struct {
	ID           int64       `json:"id"`
	Name         string      `json:"name"`
	Expired      LenientBool `json:"expired"`
	DateLimit    time.Time   `json:"dateLimit"`
	OptionNumber *int        `json:"optionNumber"`
	Deleted      LenientBool `json:"deleted"`
	Summary      struct {
		Nodes []PollOption `json:"nodes"`
	} `json:"summary"`
	Results struct {
		Nodes []struct {
			EntityID       *int64 `json:"entityId"`
			SurveyOptionID int64  `json:"surveyOptionId"`
		} `json:"nodes"`
	} `json:"results"`
}

func (n surveyNode) poll(entityID int64) Poll {
	p := Poll{
		ID:         n.ID,
		Name:       n.Name,
		Options:    n.Summary.Nodes,
		MaxChoices: 1,
		Deadline:   n.DateLimit,
		Expired:    bool(n.Expired),
		Deleted:    bool(n.Deleted),
	}
	if n.OptionNumber != nil {
		p.MaxChoices = *n.OptionNumber
	}
	slices.SortStableFunc(p.Options, func(a, b PollOption) int { return cmp.Compare(a.ID, b.ID) })
	for _, res := range n.Results.Nodes {
		if res.EntityID == nil || *res.EntityID == entityID {
			p.Chosen = append(p.Chosen, res.SurveyOptionID)
		}
	}
	return p
}

// Polls returns the polls attached to a message, as the inbox entityID sees
// them. Message.SurveysCount tells whether a listed message has any.
//
// The values have not been verified against the live API (docs/API.md 5.4.2).
func (c *Client) Polls(ctx context.Context, entityID, messageID int64) ([]Poll, error) {
	if entityID == 0 {
		return nil, errEntityRequired
	}
	var data struct {
		Node *struct {
			Message *struct {
				Surveys struct {
					Nodes []surveyNode `json:"nodes"`
				} `json:"surveys"`
			} `json:"message"`
		} `json:"node"`
	}
	vars := map[string]any{"entityId": entityID, "messageId": messageID}
	if err := c.execute(ctx, opEntityMessageSurveys, vars, &data); err != nil {
		return nil, err
	}
	if data.Node == nil || data.Node.Message == nil {
		return nil, fmt.Errorf("%w: message %d", ErrNotFound, messageID)
	}
	nodes := data.Node.Message.Surveys.Nodes
	polls := make([]Poll, 0, len(nodes))
	for _, n := range nodes {
		polls = append(polls, n.poll(entityID))
	}
	return polls, nil
}

// VotePoll answers a poll with one option, as the inbox entityID.
//
// An answer can't be undone, so ask the user to confirm it first. When VotePoll
// fails, call Polls to find out whether the answer arrived before sending it
// again.
func (c *Client) VotePoll(ctx context.Context, entityID, pollID, optionID int64) error {
	if entityID == 0 {
		return errEntityRequired
	}
	if pollID == 0 || optionID == 0 {
		return errors.New("classapp: poll ID and option ID are required")
	}
	vars := map[string]any{
		"input": map[string]any{
			"entityId":       entityID,
			"surveyId":       pollID,
			"surveyOptionId": optionID,
		},
	}
	return c.execute(ctx, opCreateSurveyResult, vars, nil)
}
