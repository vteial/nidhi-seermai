package ui

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/i18n"
)

func TestToBillRowViewTags(t *testing.T) {
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatalf("i18n.New: %v", err)
	}
	tr := bundle.Translator("en")
	today := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

	cases := []struct {
		name string
		tags []bills.Tag
		want []string
	}{
		{
			name: "zero tags",
			tags: nil,
			want: nil,
		},
		{
			name: "one tag",
			tags: []bills.Tag{{ID: "t1", Name: "home"}},
			want: []string{"home"},
		},
		{
			name: "three tags preserving order",
			tags: []bills.Tag{
				{ID: "t1", Name: "office"},
				{ID: "t2", Name: "reimbursable"},
				{ID: "t3", Name: "utility"},
			},
			want: []string{"office", "reimbursable", "utility"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := bills.Bill{
				ID:           "b1",
				Name:         "Internet",
				AmountMinor:  99900,
				CategoryName: "Utilities",
				Cycle:        bills.CycleMonthly,
				DueDate:      today,
				Active:       true,
				Tags:         tc.tags,
			}
			rv := toBillRowView(tr, b, today, nil, false)
			if !reflect.DeepEqual(rv.Tags, tc.want) {
				t.Errorf("Tags = %#v, want %#v", rv.Tags, tc.want)
			}
			wantJoined := strings.Join(tc.want, ", ")
			if rv.TagsNames != wantJoined {
				t.Errorf("TagsNames = %q, want %q", rv.TagsNames, wantJoined)
			}
		})
	}
}
