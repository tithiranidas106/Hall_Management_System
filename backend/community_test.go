package main

import "testing"

func TestValidateCommunityPost(t *testing.T) {
	cases := []struct {
		name      string
		req       CommunityPostRequest
		wantError bool
	}{
		{"general text", CommunityPostRequest{Type: "General", Text: "Hello"}, false},
		{"image only", CommunityPostRequest{Type: "General", Image: "/uploads/community/a.jpg"}, false},
		{"invalid type", CommunityPostRequest{Type: "Other", Text: "Hello"}, true},
		{"empty", CommunityPostRequest{Type: "General"}, true},
		{"negative price", CommunityPostRequest{Type: "Buy & Sell", Text: "Item", Price: ptrInt(-1)}, true},
		{"price on general", CommunityPostRequest{Type: "General", Text: "Hello", Price: ptrInt(10)}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := validateCommunityPost(tc.req) != ""
			if got != tc.wantError {
				t.Fatalf("validateCommunityPost() error=%v, want %v", got, tc.wantError)
			}
		})
	}
}
func ptrInt(v int) *int { return &v }

func TestCommunityReactionAllowlist(t *testing.T) {
	for _, emoji := range []string{"👍", "❤️", "😂", "😮"} {
		if !communityReactions[emoji] {
			t.Errorf("expected %q to be allowed", emoji)
		}
	}
	if communityReactions["🔥"] {
		t.Fatal("unexpected reaction accepted")
	}
}
