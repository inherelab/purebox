package naming

import (
	"strings"
	"testing"
)

func TestUserContainerName_UUIDPrefix(t *testing.T) {
	got := UserContainerName("3ad579b6-cbeb-4eb3-8021-04087b3dd8a8")
	if got != "purebox-user3ad579" {
		t.Fatalf("UserContainerName = %q, want purebox-user3ad579", got)
	}
	if len(UserContainerPrefix)+6 != len(got) {
		t.Fatalf("unexpected container name length: %q", got)
	}
}

func TestUserContainerName_DeterministicAndShort(t *testing.T) {
	a := UserContainerName("my-host")
	b := UserContainerName("my-host")
	if a != b {
		t.Fatalf("UserContainerName not deterministic: %q != %q", a, b)
	}
	if a != "purebox-usermyhost" {
		t.Fatalf("UserContainerName(my-host) = %q, want purebox-usermyhost", a)
	}
	if len(strings.TrimPrefix(a, UserContainerPrefix)) != 6 {
		t.Fatalf("short hash should be 6 chars: %q", a)
	}
}

func TestUserContainerName_ShortIDFallbackAlwaysSixChars(t *testing.T) {
	got := UserContainerName("h-1")
	suffix := strings.TrimPrefix(got, UserContainerPrefix)
	if len(suffix) != 6 {
		t.Fatalf("short hash suffix = %q, want 6 chars", suffix)
	}
	// Different short host IDs must still produce distinct names.
	if UserContainerName("h-2") == got {
		t.Fatalf("different host IDs collided: %q", got)
	}
}

func TestLegacyUserContainerName(t *testing.T) {
	got := LegacyUserContainerName("3ad579b6-cbeb-4eb3-8021-04087b3dd8a8")
	want := "cloudproxy-3ad579b6-cbeb-4eb3-8021-04087b3dd8a8"
	if got != want {
		t.Fatalf("LegacyUserContainerName = %q, want %q", got, want)
	}
}
