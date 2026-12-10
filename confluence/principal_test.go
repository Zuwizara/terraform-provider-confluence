package confluence

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestFindGroupByNamePagination(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		q := r.URL.Query()
		if r.Method != http.MethodGet || r.URL.Path != "/ex/confluence/cloud-123/wiki/rest/api/group/picker" ||
			q.Get("query") != "Platform & Ops" || q.Get("limit") != "100" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		if r.Header.Get("Authorization") != "Bearer secret-token" {
			t.Error("missing bearer token")
		}
		switch q.Get("start") {
		case "0":
			// Partial matches must be skipped.
			_, _ = w.Write([]byte(`{"results":[{"id":"g-1","name":"platform & ops-admins"},{"id":"g-2","name":"old platform & ops"}],` +
				`"_links":{"next":"https://untrusted.invalid/next"}}`))
		case "2":
			_, _ = w.Write([]byte(`{"results":[{"id":"g-3","name":"platform & ops","usageType":"USERBASE_GROUP","managedBy":"EXTERNAL"}],"_links":{}}`))
		default:
			t.Errorf("unexpected start: %s", r.URL)
		}
	}))
	defer server.Close()
	group, err := testClient(t, server).FindGroupByName("Platform & Ops")
	if err != nil || group.ID != "g-3" || group.ManagedBy != "EXTERNAL" || requests != 2 {
		t.Fatalf("unexpected lookup: %#v, %v, %d requests", group, err, requests)
	}
}

func TestFindGroupByNameErrors(t *testing.T) {
	for name, tc := range map[string]struct{ body, err string }{
		"not found":  {`{"results":[{"id":"g-1","name":"platform-admins"}],"_links":{}}`, "was not found"},
		"ambiguous":  {`{"results":[{"id":"g-1","name":"platform"},{"id":"g-2","name":"Platform"}],"_links":{}}`, "multiple"},
		"missing id": {`{"results":[{"name":"platform"}],"_links":{}}`, "without an ID"},
		"endless":    {`{"results":[{"id":"g-1","name":"other"}],"_links":{"next":"/more"}}`, "too many results"},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(tc.body)) }))
			defer server.Close()
			if _, err := testClient(t, server).FindGroupByName("platform"); err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Fatalf("expected error containing %q, got %v", tc.err, err)
			}
		})
	}
}

func TestGetCurrentUser(t *testing.T) {
	for body, wantErr := range map[string]bool{
		`{"type":"known","accountId":"712020:abc","accountType":"app","displayName":"Terraform"}`: false,
		`{"type":"anonymous"}`: true,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/ex/confluence/cloud-123/wiki/rest/api/user/current" {
				t.Errorf("unexpected request: %s", r.URL)
			}
			_, _ = w.Write([]byte(body))
		}))
		user, err := testClient(t, server).GetCurrentUser()
		server.Close()
		if (err != nil) != wantErr || (!wantErr && (user.AccountID != "712020:abc" || user.AccountType != "app")) {
			t.Fatalf("%s: unexpected result %#v, %v", body, user, err)
		}
	}
}

// Look up principals and feed them into a page restriction through Terraform.
func TestPrincipalDataSourcesTerraform(t *testing.T) {
	if _, err := exec.LookPath("terraform"); err != nil {
		t.Skip("Terraform CLI is required for the local data source test")
	}
	fake := &fakeRestrictions{state: RestrictionStateOpen}
	mux := http.NewServeMux()
	mux.Handle("/ex/confluence/cloud-123/wiki/api/v2/", fake)
	mux.HandleFunc("/ex/confluence/cloud-123/wiki/rest/api/user/current", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"type":"known","accountId":"me","accountType":"app","displayName":"Terraform","publicName":"terraform"}`))
	})
	mux.HandleFunc("/ex/confluence/cloud-123/wiki/rest/api/group/picker", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("query") == "auditors" {
			_, _ = w.Write([]byte(`{"results":[{"id":"g-aud","name":"auditors","usageType":"USERBASE_GROUP","managedBy":"ADMINS"}],"_links":{}}`))
			return
		}
		_, _ = w.Write([]byte(`{"results":[],"_links":{}}`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	client := testClient(t, server)
	config := func(group string) string {
		return fmt.Sprintf(`provider "confluence" {
  cloud_id = "test"
  api_token = "test"
}
data "confluence_current_user" "me" {}
data "confluence_group" "auditors" {
  name = %q
}
resource "confluence_page_restriction" "test" {
  page_id     = "42"
  state       = "VIEW_RESTRICTED"
  edit_users  = [data.confluence_current_user.me.account_id]
  view_groups = [data.confluence_group.auditors.id]
}
`, group)
	}
	resource.UnitTest(t, resource.TestCase{
		ProviderFactories: map[string]func() (*schema.Provider, error){
			"confluence": func() (*schema.Provider, error) {
				p := Provider()
				p.ConfigureFunc = func(_ *schema.ResourceData) (interface{}, error) { return client, nil }
				return p, nil
			},
		},
		Steps: []resource.TestStep{
			{Config: config("auditors"), Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("data.confluence_current_user.me", "account_id", "me"),
				resource.TestCheckResourceAttr("data.confluence_current_user.me", "account_type", "app"),
				resource.TestCheckResourceAttr("data.confluence_group.auditors", "id", "g-aud"),
				resource.TestCheckResourceAttr("data.confluence_group.auditors", "managed_by", "ADMINS"),
				resource.TestCheckTypeSetElemAttr("confluence_page_restriction.test", "edit_users.*", "me"),
				resource.TestCheckTypeSetElemAttr("confluence_page_restriction.test", "view_groups.*", "g-aud"),
			)},
			{Config: config("missing"), ExpectError: regexp.MustCompile(`group "missing" was not found`)},
		},
	})
}
