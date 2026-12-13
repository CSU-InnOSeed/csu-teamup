package application

import (
	"strings"
	"testing"
)

func TestFeedbackInput(t *testing.T) {
	for _, tc := range []struct {
		name   string
		text   string
		assets []string
		ok     bool
	}{
		{"empty", " \n\t", nil, false},
		{"text", "  建议  ", nil, true},
		{"photo", "", []string{"42"}, true},
		{"both", strings.Repeat("麓", 1000), []string{"1", "2", "3"}, true},
		{"too long", strings.Repeat("麓", 1001), nil, false},
		{"too many", "图片", []string{"1", "2", "3", "4"}, false},
		{"invalid photo", "图片", []string{"0"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			message, ids, err := (FeedbackInput{Message: tc.text, Assets: tc.assets}).validate()
			if (err == nil) != tc.ok || (tc.ok && (len(ids) != len(tc.assets) || message != strings.TrimSpace(tc.text))) {
				t.Fatalf("unexpected validation result: %q, %v, %v", message, ids, err)
			}
		})
	}
}
