package classapp

import (
	"encoding/json"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestReportValueUnmarshal(t *testing.T) {
	for _, tc := range []struct {
		name    string
		raw     string
		want    []string
		display string
	}{
		{"plain string", `"Juice"`, []string{"Juice"}, "Juice"},
		{"array", `["Rice","Beans"]`, []string{"Rice", "Beans"}, "Rice, Beans"},
		{"json encoded array", `"[\"Rice\",\"Beans\"]"`, []string{"Rice", "Beans"}, "Rice, Beans"},
		{"null", `null`, nil, ""},
		{"empty string", `""`, nil, ""},
		{"empty array", `[]`, nil, ""},
		{"unparseable array", `"[not json"`, []string{"[not json"}, "[not json"},
		{"nested and empty", `["a","",["b"]]`, []string{"a", "b"}, "a, b"},
		{"number", `42`, []string{"42"}, "42"},
		{"bool", `true`, []string{"true"}, "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out struct {
				Value ReportValue `json:"value"`
			}
			assert.NilError(t, json.Unmarshal([]byte(`{"value":`+tc.raw+`}`), &out))
			assert.DeepEqual(t, []string(out.Value), tc.want)
			assert.Check(t, cmp.Equal(out.Value.String(), tc.display))
		})
	}
}

func TestLenientBoolUnmarshal(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want bool
	}{
		{`true`, true},
		{`false`, false},
		{`1`, true},
		{`0`, false},
		{`2`, true},
		{`null`, false},
		{`"yes"`, true},
		{`"no"`, false},
		{`"true"`, true},
		{`""`, false},
		{`"0"`, false},
		{`"2026-12-01T10:00:00Z"`, true},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			var out struct {
				Unread LenientBool `json:"unread"`
			}
			assert.NilError(t, json.Unmarshal([]byte(`{"unread":`+tc.raw+`}`), &out))
			assert.Check(t, cmp.Equal(bool(out.Unread), tc.want))
		})
	}

	var out struct {
		Unread LenientBool `json:"unread"`
	}
	assert.ErrorContains(t, json.Unmarshal([]byte(`{"unread":{}}`), &out), "cannot decode")
}

func TestReportResultsForEntity(t *testing.T) {
	entity := func(id int64) *int64 { return &id }
	report := Report{
		Results: []ReportResult{
			{Name: "mine", EntityID: entity(5)},
			{Name: "theirs", EntityID: entity(6)},
			{Name: "shared nil", EntityID: nil},
			{Name: "shared zero", EntityID: entity(0)},
		},
	}
	names := func(results []ReportResult) []string {
		out := []string{}
		for _, r := range results {
			out = append(out, r.Name)
		}
		return out
	}

	assert.DeepEqual(t, names(report.ResultsForEntity(5)),
		[]string{"mine", "shared nil", "shared zero"})

	// Nothing addressed to this entity: keep everything rather than return an
	// empty report.
	assert.DeepEqual(t, names(report.ResultsForEntity(99)), names(report.Results))
	assert.DeepEqual(t, names(report.ResultsForEntity(0)), names(report.Results))
}

func TestMediaDisplayURI(t *testing.T) {
	for _, tc := range []struct {
		name  string
		media Media
		want  string
	}{
		{"image prefers the wider rendition",
			Media{Type: MediaImage, URI: "low.jpg", Original: "w1280.jpg"}, "w1280.jpg"},
		{"image without one falls back",
			Media{Type: MediaImage, URI: "low.jpg"}, "low.jpg"},
		{"non-image keeps the plain uri",
			Media{Type: MediaFile, URI: "doc.pdf", Original: "w1280.pdf"}, "doc.pdf"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Check(t, cmp.Equal(tc.media.DisplayURI(), tc.want))
		})
	}
}

func TestMessageDetailBody(t *testing.T) {
	assert.Check(t, cmp.Equal(MessageDetail{Rendered: "<p>r</p>", Content: "c"}.Body(), "<p>r</p>"))
	assert.Check(t, cmp.Equal(MessageDetail{Content: "c"}.Body(), "c"))
	// A report-only message has neither.
	assert.Check(t, cmp.Equal(MessageDetail{}.Body(), ""))
}

func TestMomentMediaDisplayURI(t *testing.T) {
	photo := MomentMedia{MimeType: "image/jpeg", URI: "low.jpg", Original: "w1280.jpg"}
	assert.Check(t, !photo.IsVideo())
	assert.Check(t, cmp.Equal(photo.DisplayURI(), "w1280.jpg"))
	video := MomentMedia{MimeType: "video/mp4", URI: "v.mp4", Original: "w1280.jpg"}
	assert.Check(t, video.IsVideo())
	assert.Check(t, cmp.Equal(video.DisplayURI(), "v.mp4"))
}

func TestPollCanChoose(t *testing.T) {
	poll := Poll{MaxChoices: 2, Chosen: []int64{11}}
	assert.Check(t, poll.CanChoose(12))
	assert.Check(t, !poll.CanChoose(11), "already chosen")

	poll.Chosen = []int64{11, 12}
	assert.Check(t, !poll.CanChoose(13), "no choice left")

	assert.Check(t, !Poll{MaxChoices: 1, Expired: true}.CanChoose(11))
	assert.Check(t, !Poll{MaxChoices: 1, Deleted: true}.CanChoose(11))
}

func TestWebURLs(t *testing.T) {
	assert.Check(t, cmp.Equal(MessageWebURL(7, 42), "https://classapp.com.br/entities/7/messages/42"))
	assert.Check(t, cmp.Equal(MomentsWebURL(7), "https://classapp.com.br/entities/7/moments"))
}
