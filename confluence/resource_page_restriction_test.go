package confluence

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// fakeRestrictions simulates the v2 restriction-state and permissions
// endpoints of one page, including the self-lockout guard for the caller "me".
type fakeRestrictions struct {
	mu          sync.Mutex
	state       string
	permissions []ContentPermission
	pageDeleted bool
}

func (f *fakeRestrictions) callerCanEdit(state string, permissions []ContentPermission) bool {
	if state == RestrictionStateOpen {
		return true
	}
	for _, p := range permissions {
		if p.Operation == PermissionOperationUpdate && p.Principal == (ContentPrincipal{PrincipalTypeUser, "me"}) {
			return true
		}
	}
	return false
}

func (f *fakeRestrictions) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	prefix := "/ex/confluence/cloud-123/wiki/api/v2/pages/42/"
	if !strings.HasPrefix(r.URL.Path, prefix) || f.pageDeleted {
		http.NotFound(w, r)
		return
	}
	allowLockout := r.URL.Query().Get("allow-self-lockout") == "true"
	lockout := func(state string, permissions []ContentPermission) bool {
		if !allowLockout && !f.callerCanEdit(state, permissions) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"errors":[{"status":400,"code":"BAD_REQUEST","title":"This change would remove your own edit access to this content."}]}`))
			return true
		}
		return false
	}
	switch endpoint := strings.TrimPrefix(r.URL.Path, prefix); r.Method + " " + endpoint {
	case "GET restriction-state":
		_ = json.NewEncoder(w).Encode(RestrictionState{State: f.state})
	case "PUT restriction-state":
		var request RestrictionState
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.State == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if lockout(request.State, f.permissions) {
			return
		}
		f.state = request.State
		_ = json.NewEncoder(w).Encode(RestrictionState{State: f.state})
	case "GET permissions":
		// Serve one entry per page to exercise pagination.
		index := 0
		if cursor := r.URL.Query().Get("cursor"); cursor != "" {
			_, _ = fmt.Sscan(cursor, &index)
		}
		response := map[string]interface{}{"results": []ContentPermission{}, "_links": map[string]string{}}
		if index < len(f.permissions) {
			response["results"] = f.permissions[index : index+1]
		}
		if index+1 < len(f.permissions) {
			response["_links"] = map[string]string{"next": fmt.Sprintf("/wiki/api/v2/pages/42/permissions?cursor=%d", index+1)}
		}
		_ = json.NewEncoder(w).Encode(response)
	case "PUT permissions":
		var request contentPermissionsRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil || request.Permissions == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		permissions := []ContentPermission{}
		for _, group := range request.Permissions {
			for _, principal := range group.Principals {
				permissions = append(permissions, ContentPermission{Operation: group.Operation, Principal: principal})
			}
		}
		if lockout(f.state, permissions) {
			return
		}
		f.permissions = permissions
		_, _ = w.Write([]byte(`{"results":[],"_links":{}}`))
	case "DELETE permissions":
		if lockout(f.state, nil) {
			return
		}
		f.permissions = nil
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "unexpected request "+r.Method+" "+r.URL.Path, http.StatusMethodNotAllowed)
	}
}

func (f *fakeRestrictions) set(state string, permissions ...ContentPermission) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state, f.permissions = state, permissions
}

// Exercise Terraform's actual refresh, planning, import and apply behavior
// without requiring cloud credentials or making external API calls.
func TestPageRestrictionTerraformLifecycle(t *testing.T) {
	if _, err := exec.LookPath("terraform"); err != nil {
		t.Skip("Terraform CLI is required for the local lifecycle test")
	}
	fake := &fakeRestrictions{state: RestrictionStateOpen}
	server := httptest.NewServer(fake)
	defer server.Close()
	client := testClient(t, server)
	config := func(body string) string {
		return `provider "confluence" {
  cloud_id = "test"
  api_token = "test"
}
resource "confluence_page_restriction" "test" {
  page_id = "42"
  ` + body + "\n}\n"
	}
	name := "confluence_page_restriction.test"
	editRestricted := config(`state = "EDIT_RESTRICTED"
  edit_users = ["me", "u2"]
  edit_groups = ["g1"]`)
	viewRestricted := config(`state = "VIEW_RESTRICTED"
  edit_users = ["me"]
  view_users = ["u3"]
  view_groups = ["g2"]`)
	resource.UnitTest(t, resource.TestCase{
		ProviderFactories: map[string]func() (*schema.Provider, error){
			"confluence": func() (*schema.Provider, error) {
				p := Provider()
				p.ConfigureFunc = func(_ *schema.ResourceData) (interface{}, error) { return client, nil }
				return p, nil
			},
		},
		CheckDestroy: func(_ *terraform.State) error {
			fake.mu.Lock()
			defer fake.mu.Unlock()
			if fake.state != RestrictionStateOpen || len(fake.permissions) != 0 {
				return fmt.Errorf("restrictions were not removed: %s %v", fake.state, fake.permissions)
			}
			return nil
		},
		Steps: []resource.TestStep{
			{Config: editRestricted, Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(name, "id", "42"),
				resource.TestCheckResourceAttr(name, "state", "EDIT_RESTRICTED"),
				resource.TestCheckResourceAttr(name, "edit_users.#", "2"),
				resource.TestCheckTypeSetElemAttr(name, "edit_users.*", "u2"),
				resource.TestCheckTypeSetElemAttr(name, "edit_groups.*", "g1"),
				resource.TestCheckResourceAttr(name, "view_users.#", "0"),
			)},
			{ResourceName: name, ImportState: true, ImportStateVerify: true},
			{Config: viewRestricted, Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(name, "state", "VIEW_RESTRICTED"),
				resource.TestCheckResourceAttr(name, "edit_users.#", "1"),
				resource.TestCheckResourceAttr(name, "edit_groups.#", "0"),
				resource.TestCheckTypeSetElemAttr(name, "view_users.*", "u3"),
				resource.TestCheckTypeSetElemAttr(name, "view_groups.*", "g2"),
			)},
			{ResourceName: name, ImportState: true, ImportStateVerify: true},
			// Restrictions removed outside Terraform are restored.
			{PreConfig: func() { fake.set(RestrictionStateOpen) },
				Config: viewRestricted, Check: resource.TestCheckResourceAttr(name, "state", "VIEW_RESTRICTED")},
			// Principals added outside Terraform are removed (authoritative).
			{PreConfig: func() {
				fake.mu.Lock()
				fake.permissions = append(fake.permissions, ContentPermission{Operation: "read", Principal: ContentPrincipal{"user", "intruder"}})
				fake.mu.Unlock()
			}, Config: viewRestricted, Check: resource.TestCheckResourceAttr(name, "view_users.#", "1")},
			{Config: viewRestricted, PlanOnly: true},
			// Unsupported combinations fail during planning.
			{Config: config(`state = "EDIT_RESTRICTED"
  view_users = ["u3"]`), PlanOnly: true, ExpectError: regexp.MustCompile(`requires state = "VIEW_RESTRICTED"`)},
			{Config: config(`state = "VIEW_RESTRICTED"
  edit_users = ["me"]
  view_users = ["me"]`), PlanOnly: true, ExpectError: regexp.MustCompile(`both editor and viewer`)},
			// The caller cannot lock itself out unless explicitly allowed.
			{Config: config(`state = "EDIT_RESTRICTED"
  edit_users = ["u2"]`), ExpectError: regexp.MustCompile(`remove your own edit access`)},
			{Config: config(`state = "EDIT_RESTRICTED"
  edit_users = ["u2"]
  allow_self_lockout = true`), Check: resource.TestCheckResourceAttr(name, "edit_users.#", "1")},
			{Config: editRestricted, Check: resource.TestCheckResourceAttr(name, "edit_users.#", "2")},
			// A deleted page drops the resource from state and recreates it.
			{PreConfig: func() { fake.mu.Lock(); fake.pageDeleted = true; fake.mu.Unlock() },
				Config: editRestricted, PlanOnly: true, ExpectNonEmptyPlan: true},
			{PreConfig: func() { fake.mu.Lock(); fake.pageDeleted = false; fake.mu.Unlock() },
				Config: editRestricted, Check: resource.TestCheckResourceAttr(name, "state", "EDIT_RESTRICTED")},
		},
	})
}

func TestAccConfluencePageRestriction(t *testing.T) {
	name := "confluence_page_restriction.test"
	pageTitle := acctest.RandomWithPrefix("terraform-restriction-test")
	config := func(state string) string {
		return testAccConfluencePageConfig(pageTitle, "<p>Restriction test</p>") + fmt.Sprintf(`
data "confluence_current_user" "me" {}

resource "confluence_page_restriction" "test" {
  page_id    = confluence_page.default.id
  state      = %q
  edit_users = [data.confluence_current_user.me.account_id]
}
`, state)
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) }, Providers: testAccProviders,
		CheckDestroy: testAccCheckConfluenceDestroy,
		Steps: []resource.TestStep{
			{Config: config("EDIT_RESTRICTED"), Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(name, "state", "EDIT_RESTRICTED"),
				resource.TestCheckTypeSetElemAttrPair(name, "edit_users.*", "data.confluence_current_user.me", "account_id"),
			)},
			{Config: config("VIEW_RESTRICTED"), Check: resource.TestCheckResourceAttr(name, "state", "VIEW_RESTRICTED")},
			{ResourceName: name, ImportState: true, ImportStateVerify: true},
		},
	})
}
