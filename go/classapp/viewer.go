package classapp

import (
	"context"
	"fmt"
	"time"
)

// Viewer returns the currently authenticated user together with the entities
// they are linked to. Each ViewerEntity.ID is the entityId value the message
// operations expect.
func (c *Client) Viewer(ctx context.Context) (*Viewer, error) {
	var data struct {
		Viewer struct {
			ID       int64     `json:"id"`
			Fullname string    `json:"fullname"`
			Email    string    `json:"email"`
			Phone    string    `json:"phone"`
			Language string    `json:"language"`
			Created  time.Time `json:"created"`
			Entities struct {
				Nodes []ViewerEntity `json:"nodes"`
			} `json:"entities"`
		} `json:"viewer"`
	}
	if err := c.execute(ctx, opViewer, nil, &data); err != nil {
		return nil, err
	}
	v := data.Viewer
	return &Viewer{
		ID:       v.ID,
		Fullname: v.Fullname,
		Email:    v.Email,
		Phone:    v.Phone,
		Language: v.Language,
		Created:  v.Created,
		Entities: v.Entities.Nodes,
	}, nil
}

// Labels returns the message labels configured for the organization the given
// entity belongs to.
func (c *Client) Labels(ctx context.Context, entityID int64) ([]Label, error) {
	if entityID == 0 {
		return nil, errEntityRequired
	}
	var data struct {
		Node *struct {
			Organization struct {
				Labels struct {
					Nodes []Label `json:"nodes"`
				} `json:"labels"`
			} `json:"organization"`
		} `json:"node"`
	}
	vars := map[string]any{
		"entityId": entityID,
		"limit":    100,
	}
	if err := c.execute(ctx, opEntityLabels, vars, &data); err != nil {
		return nil, err
	}
	if data.Node == nil {
		return nil, fmt.Errorf("%w: entity %d", ErrNotFound, entityID)
	}
	return data.Node.Organization.Labels.Nodes, nil
}
