package confluence

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestPageRestrictionValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		inputs map[string]interface{}
		valid  bool
	}{
		{"edit restricted", map[string]interface{}{"state": "EDIT_RESTRICTED", "edit_users": []interface{}{"557058:abc"}}, true},
		{"view restricted", map[string]interface{}{"state": "VIEW_RESTRICTED", "view_groups": []interface{}{"g-1"}}, true},
		{"no principals", map[string]interface{}{"state": "VIEW_RESTRICTED"}, true},
		{"missing state", nil, false},
		{"open is not configurable", map[string]interface{}{"state": "OPEN"}, false},
		{"lowercase state", map[string]interface{}{"state": "view_restricted"}, false},
		{"blank principal", map[string]interface{}{"state": "EDIT_RESTRICTED", "edit_users": []interface{}{" "}}, false},
		{"invalid page ID", map[string]interface{}{"state": "EDIT_RESTRICTED", "page_id": "../42"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := map[string]interface{}{"page_id": "42"}
			for key, value := range tc.inputs {
				config[key] = value
			}
			diags := Provider().ValidateResource("confluence_page_restriction", terraform.NewResourceConfigRaw(config))
			if diags.HasError() == tc.valid {
				t.Fatalf("unexpected validation diagnostics: %#v", diags)
			}
		})
	}
}

func TestPageRestrictionPermissions(t *testing.T) {
	values := func(m map[string][]string) func(string) []string {
		return func(key string) []string { return m[key] }
	}
	permissions, err := pageRestrictionPermissions(RestrictionStateViewRestricted, values(map[string][]string{
		"edit_users": {"a"}, "edit_groups": {"g1"}, "view_users": {"b"}, "view_groups": {"g2"},
	}))
	want := []OperationPermissions{
		{Operation: "update", Principals: []ContentPrincipal{{"user", "a"}, {"group", "g1"}}},
		{Operation: "read", Principals: []ContentPrincipal{{"user", "b"}, {"group", "g2"}}},
	}
	if err != nil || !reflect.DeepEqual(permissions, want) {
		t.Fatalf("unexpected permissions: %#v, %v", permissions, err)
	}
	// A user and a group may share an ID; only the same principal conflicts.
	if _, err := pageRestrictionPermissions(RestrictionStateViewRestricted, values(map[string][]string{
		"edit_users": {"x"}, "view_groups": {"x"},
	})); err != nil {
		t.Fatalf("user and group with the same ID were rejected: %v", err)
	}
	for name, input := range map[string]map[string][]string{
		"editor and viewer": {"edit_users": {"a"}, "view_users": {"a"}},
		"group both roles":  {"edit_groups": {"g"}, "view_groups": {"g"}},
	} {
		if _, err := pageRestrictionPermissions(RestrictionStateViewRestricted, values(input)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if _, err := pageRestrictionPermissions(RestrictionStateEditRestricted, values(map[string][]string{"view_users": {"a"}})); err == nil {
		t.Error("viewers must require VIEW_RESTRICTED")
	}
	permissions, err = pageRestrictionPermissions(RestrictionStateEditRestricted, values(nil))
	if err != nil || permissions == nil || len(permissions) != 0 {
		t.Fatalf("empty permissions must be an empty list: %#v, %v", permissions, err)
	}
}

func TestPageRestrictionClientRequests(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.RequestURI())
		if r.Header.Get("Authorization") != "Bearer secret-token" {
			t.Error("missing bearer token")
		}
		switch r.Method {
		case http.MethodPut:
			if r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("unexpected content type %q", r.Header.Get("Content-Type"))
			}
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if strings.HasSuffix(r.URL.Path, "/permissions") {
				if got := string(body["permissions"]); got != `[{"operation":"update","principals":[{"principalType":"user","principalId":"a"}]}]` && got != `[]` {
					t.Errorf("unexpected permissions body %s", got)
				}
				_, _ = w.Write([]byte(`{"results":[],"_links":{}}`))
			} else {
				if string(body["state"]) != `"VIEW_RESTRICTED"` {
					t.Errorf("unexpected state body %s", body["state"])
				}
				_, _ = w.Write([]byte(`{"state":"VIEW_RESTRICTED","createdBy":"a"}`))
			}
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"state":"EDIT_RESTRICTED"}`))
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()
	c := testClient(t, server)
	if state, err := c.GetPageRestrictionState("42"); err != nil || state.State != "EDIT_RESTRICTED" {
		t.Fatalf("unexpected state: %#v, %v", state, err)
	}
	if state, err := c.SetPageRestrictionState("42", "VIEW_RESTRICTED", true); err != nil || state.CreatedBy != "a" {
		t.Fatalf("unexpected state: %#v, %v", state, err)
	}
	if err := c.SetPagePermissions("42", []OperationPermissions{{Operation: "update", Principals: []ContentPrincipal{{"user", "a"}}}}, false); err != nil {
		t.Fatal(err)
	}
	if err := c.SetPagePermissions("42", nil, false); err != nil {
		t.Fatal(err)
	}
	if err := c.DeletePagePermissions("42", true); err != nil {
		t.Fatal(err)
	}
	prefix := "/ex/confluence/cloud-123/wiki/api/v2/pages/42/"
	want := []string{
		"GET " + prefix + "restriction-state",
		"PUT " + prefix + "restriction-state?allow-self-lockout=true",
		"PUT " + prefix + "permissions",
		"PUT " + prefix + "permissions",
		"DELETE " + prefix + "permissions?allow-self-lockout=true",
	}
	if !reflect.DeepEqual(requests, want) {
		t.Fatalf("unexpected requests:\n%s", strings.Join(requests, "\n"))
	}
}

func TestGetPagePermissionsPagination(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Method != http.MethodGet || r.URL.Path != "/ex/confluence/cloud-123/wiki/api/v2/pages/42/permissions" || r.URL.Query().Get("limit") != "250" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		switch requests {
		case 1:
			_, _ = w.Write([]byte(`{"results":[{"operation":"update","principal":{"principalType":"user","principalId":"a"}}],` +
				`"_links":{"next":"https://untrusted.invalid/wiki/api/v2/pages/42/permissions?cursor=a%2Bb"}}`))
		case 2:
			if r.URL.Query().Get("cursor") != "a+b" || r.Host == "untrusted.invalid" {
				t.Errorf("incorrect next request: %s", r.URL)
			}
			_, _ = w.Write([]byte(`{"results":[{"operation":"read","principal":{"principalType":"group","principalId":"g"}}],"_links":{}}`))
		default:
			t.Error("unexpected extra request")
		}
	}))
	defer server.Close()
	permissions, err := testClient(t, server).GetPagePermissions("42")
	want := []ContentPermission{
		{Operation: "update", Principal: ContentPrincipal{"user", "a"}},
		{Operation: "read", Principal: ContentPrincipal{"group", "g"}},
	}
	if err != nil || !reflect.DeepEqual(permissions, want) || requests != 2 {
		t.Fatalf("unexpected permissions: %#v, %v, %d requests", permissions, err, requests)
	}
}

func TestGetPagePermissionsInvalidPagination(t *testing.T) {
	for _, body := range []string{
		`{"results":[],"_links":{"next":"?cursor=repeated"}}`,
		`{"results":[],"_links":{"next":"/no-cursor"}}`,
	} {
		t.Run(body, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
			defer server.Close()
			if _, err := testClient(t, server).GetPagePermissions("42"); err == nil {
				t.Fatal("expected pagination error")
			}
		})
	}
}
