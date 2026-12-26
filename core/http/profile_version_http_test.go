package http_test

import (
	"fmt"
	"net/http"
	"testing"
)

// TestCompanyProfileVersion (WEB-040): the later of two edits of the profile
// is refused; the language given with it is the company's default.
func TestCompanyProfileVersion(t *testing.T) {
	e := newProfileEnv(t)
	code, obj := e.patch(e.owner, "/profile", `{"name":"Books","language":"en"}`)
	v, _ := obj["Version"].(float64)
	if code != 200 || v == 0 || field(obj, "Language", "language") != "en" {
		t.Fatalf("first edit: %d %v", code, obj)
	}
	body := func(name string) string { return fmt.Sprintf(`{"name":%q,"version":%d}`, name, int64(v)) }
	if code, obj := e.patch(e.owner, "/profile", body("Mine")); code != 200 || field(obj, "Language", "language") != "en" {
		t.Fatalf("edit with the version: %d %v", code, obj)
	}
	if code, obj := e.patch(e.owner, "/profile", body("Theirs")); code != http.StatusConflict || obj["code"] != "company.version_conflict" {
		t.Errorf("second edit: %d %v, want 409 company.version_conflict", code, obj)
	}
	if code, obj := e.patch(e.owner, "/profile", `{"name":"Books","language":"fr"}`); code != 400 || obj["code"] != "company.invalid_language" {
		t.Errorf("language fr: %d %v", code, obj)
	}
}
