package internal

import (
	"reflect"
	"testing"
)

func TestBuildVersionNextCLIArgs(t *testing.T) {
	f := false
	got := buildVersionNextCLIArgs("84", CreateComponentVersionRequest{
		SetVersion:      "1.0",
		BaseTitle:       "Конвейер разработки",
		CopyInvitations: &f,
	})
	want := []string{
		"version", "next", "84", "--json",
		"--set", "1.0",
		"--base-title", "Конвейер разработки",
		"--no-invite",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	gotMajor := buildVersionNextCLIArgs("79", CreateComponentVersionRequest{Mode: "major"})
	wantMajor := []string{"version", "next", "79", "--json", "--major"}
	if !reflect.DeepEqual(gotMajor, wantMajor) {
		t.Fatalf("got %v, want %v", gotMajor, wantMajor)
	}
}

func TestExtractLastJSONLine(t *testing.T) {
	raw := "info line\n{\"ok\":false,\"code\":\"VERSION_MISMATCH\",\"message\":\"bad\"}\n"
	got := extractLastJSONLine(raw)
	if got != `{"ok":false,"code":"VERSION_MISMATCH","message":"bad"}` {
		t.Fatalf("unexpected json line: %q", got)
	}
}
