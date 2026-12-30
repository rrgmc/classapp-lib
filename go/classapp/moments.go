package classapp

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"strings"
	"time"
)

// defaultMomentsLimit is the page size of the moments feed.
const defaultMomentsLimit = 20

// Moment is a post of the school's photo and video feed.
type Moment struct {
	ID      int64     `json:"id"`
	Created time.Time `json:"created"`
	// Content is the caption, which may be HTML.
	Content string `json:"content"`
	// Entity is the author.
	Entity Entity `json:"entity"`
	// Liked reports whether the inbox entity liked the moment.
	Liked  bool          `json:"liked"`
	Likes  int           `json:"likes"`
	Medias []MomentMedia `json:"medias"`
}

// MomentMedia is a photo or video of a Moment.
type MomentMedia struct {
	ID int64 `json:"id"`
	// MimeType is, for example, "image/jpeg" or "video/mp4".
	MimeType string `json:"mimetype"`
	// URI is the file. For a photo it is a low-resolution rendition; use
	// DisplayURI instead.
	URI string `json:"uri"`
	// Original is the 1280px-wide rendition the web app displays for photos.
	Original  string `json:"original"`
	Thumbnail string `json:"thumbnail"`
	OrigName  string `json:"origName"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
}

// IsVideo reports whether m is a video.
func (m MomentMedia) IsVideo() bool { return strings.HasPrefix(m.MimeType, "video/") }

// DisplayURI returns the URI to show and to open: the wider rendition of a
// photo, or the video itself.
func (m MomentMedia) DisplayURI() string {
	if !m.IsVideo() && m.Original != "" {
		return m.Original
	}
	return m.URI
}

// MomentOptions selects, filters and paginates the moments feed.
type MomentOptions struct {
	// EntityID is the inbox to read: the ID of one of Viewer.Entities. Required.
	EntityID int64
	// Search optionally filters by hashtag.
	Search string
	// Limit is the page size. Defaults to 20 when 0.
	Limit int
	// Offset is the number of moments to skip.
	Offset int
}

// momentNode mirrors a moment as the server sends it.
type momentNode struct {
	ID       int64     `json:"id"`
	Created  time.Time `json:"created"`
	Content  string    `json:"content"`
	Entity   Entity    `json:"entity"`
	Reaction *struct {
		Type string `json:"type"`
	} `json:"reaction"`
	Reactions struct {
		TotalCount int `json:"totalCount"`
	} `json:"reactions"`
	Medias struct {
		Nodes []MomentMedia `json:"nodes"`
	} `json:"medias"`
}

func (n momentNode) moment() Moment {
	return Moment{
		ID:      n.ID,
		Created: n.Created,
		Content: n.Content,
		Entity:  n.Entity,
		Liked:   n.Reaction != nil && n.Reaction.Type != "",
		Likes:   n.Reactions.TotalCount,
		Medias:  n.Medias.Nodes,
	}
}

// MomentsPage fetches a single page of the moments feed, newest first. Unlike
// the web app, it does not mark the listed moments read.
func (c *Client) MomentsPage(ctx context.Context, opts MomentOptions) ([]Moment, PageInfo, error) {
	if opts.EntityID == 0 {
		return nil, PageInfo{}, errEntityRequired
	}
	var data struct {
		Node *struct {
			Moments struct {
				Nodes    []momentNode `json:"nodes"`
				PageInfo PageInfo     `json:"pageInfo"`
			} `json:"moments"`
		} `json:"node"`
	}
	vars := map[string]any{
		"entityId": opts.EntityID,
		"limit":    pageSize(opts.Limit, defaultMomentsLimit),
		"offset":   opts.Offset,
		"search":   opts.Search,
		"orderBy":  []map[string]any{{"column": "CREATED", "direction": "DESC"}},
	}
	if err := c.execute(ctx, opEntityMoments, vars, &data); err != nil {
		return nil, PageInfo{}, err
	}
	if data.Node == nil {
		return nil, PageInfo{}, fmt.Errorf("%w: entity %d", ErrNotFound, opts.EntityID)
	}
	moments := make([]Moment, 0, len(data.Node.Moments.Nodes))
	for _, n := range data.Node.Moments.Nodes {
		moments = append(moments, n.moment())
	}
	return moments, data.Node.Moments.PageInfo, nil
}

// Moments returns an iterator over all moments matching opts, transparently
// fetching successive pages. It works like Messages.
func (c *Client) Moments(ctx context.Context, opts MomentOptions) iter.Seq2[Moment, error] {
	limit := pageSize(opts.Limit, defaultMomentsLimit)
	return paginate(opts.Offset, limit, func(offset int) ([]Moment, PageInfo, error) {
		page := opts
		page.Limit, page.Offset = limit, offset
		return c.MomentsPage(ctx, page)
	})
}

// SetMomentLiked likes a moment as the inbox entityID, or takes the like back.
//
// The mutations are copied from the web client and have not been verified
// against the live API (docs/API.md 10.5).
func (c *Client) SetMomentLiked(ctx context.Context, entityID, momentID int64, liked bool) error {
	if entityID == 0 {
		return errEntityRequired
	}
	if momentID == 0 {
		return errors.New("classapp: moment ID is required")
	}
	input := map[string]any{"messageId": momentID, "entityId": entityID}
	op := opDeleteReaction
	if liked {
		input["type"] = "LIKE"
		op = opCreateReaction
	}
	return c.execute(ctx, op, map[string]any{"input": input}, nil)
}

// MomentsWebURL returns the address of the moments feed of the inbox entityID in
// the ClassApp web app.
func MomentsWebURL(entityID int64) string {
	return fmt.Sprintf("%s/entities/%d/moments", WebAppURL, entityID)
}
