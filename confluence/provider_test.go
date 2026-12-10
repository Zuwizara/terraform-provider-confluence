package confluence

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

var testAccProviders map[string]*schema.Provider
var testAccProvider *schema.Provider

func init() {
	testAccProvider = Provider()
	testAccProviders = map[string]*schema.Provider{
		"confluence": testAccProvider,
	}
}

func TestProvider(t *testing.T) {
	if err := Provider().InternalValidate(); err != nil {
		t.Fatalf("err: %s", err)
	}
}

func TestProvider_impl(t *testing.T) {
	var _ *schema.Provider = Provider()
}

func testAccPreCheck(t *testing.T) {
	if v := os.Getenv("CONFLUENCE_CLOUD_ID"); v == "" {
		t.Fatal("CONFLUENCE_CLOUD_ID must be set for acceptance tests")
	}
	if v := os.Getenv("CONFLUENCE_API_TOKEN"); v == "" {
		t.Fatal("CONFLUENCE_API_TOKEN must be set for acceptance tests")
	}
	if v := os.Getenv("CONFLUENCE_SPACE"); v == "" {
		t.Fatal("CONFLUENCE_SPACE must be set for acceptance tests")
	}
}

func TestProviderCloudV2Schema(t *testing.T) {
	provider := Provider()
	if _, ok := provider.Schema["cloud_id"]; !ok {
		t.Fatal("cloud_id is not configured")
	}
	token, ok := provider.Schema["api_token"]
	if !ok || !token.Sensitive {
		t.Fatal("api_token must be configured as sensitive")
	}
	if _, ok := provider.DataSourcesMap["confluence_space"]; !ok {
		t.Fatal("confluence_space data source is not registered")
	}
	for _, name := range []string{"confluence_group", "confluence_current_user"} {
		if _, ok := provider.DataSourcesMap[name]; !ok {
			t.Fatalf("%s data source is not registered", name)
		}
	}
	if _, ok := provider.ResourcesMap["confluence_page"]; !ok {
		t.Fatal("confluence_page resource is not registered")
	}
	if _, ok := provider.ResourcesMap["confluence_page_property"]; !ok {
		t.Fatal("confluence_page_property resource is not registered")
	}
	if _, ok := provider.ResourcesMap["confluence_page_restriction"]; !ok {
		t.Fatal("confluence_page_restriction resource is not registered")
	}
	if _, ok := provider.ResourcesMap["confluence_content"]; ok {
		t.Fatal("legacy confluence_content resource must not be registered")
	}
	if _, ok := provider.ResourcesMap["confluence_file_attachment"]; ok {
		t.Fatal("attachments must be represented by the single confluence_attachment resource")
	}
}
func testAccCheckConfluenceDestroy(s *terraform.State) error {
	client := testAccProvider.Meta().(*Client)
	return confluenceDestroyHelper(s, client)
}

func testAccCheckConfluenceExists(n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		client := testAccProvider.Meta().(*Client)
		return confluenceExistsHelper(s, client)
	}
}

func confluenceDestroyHelper(s *terraform.State, client *Client) error {
	for address, r := range s.RootModule().Resources {
		// Data sources are read-only lookups; there is nothing to destroy or check.
		if strings.HasPrefix(address, "data.") {
			continue
		}
		id := r.Primary.ID
		switch r.Type {
		case "confluence_page_property":
			pageID, propertyID, err := parsePagePropertyID(id)
			if err != nil {
				return err
			}
			_, err = client.GetPageProperty(pageID, propertyID)
			if err == nil {
				return fmt.Errorf("page property still exists: %s", id)
			}
			if !isNotFound(err) {
				return err
			}
		case "confluence_page_restriction":
			state, err := client.GetPageRestrictionState(id)
			if isNotFound(err) {
				continue
			}
			if err != nil {
				return err
			}
			permissions, err := client.GetPagePermissions(id)
			if err != nil && !isNotFound(err) {
				return err
			}
			if state.State != RestrictionStateOpen || len(permissions) > 0 {
				return fmt.Errorf("page %s still has state %s and %d direct permissions", id, state.State, len(permissions))
			}
		case "confluence_page":
			page, err := client.GetPage(id)
			if err == nil && page.Status != "trashed" {
				return fmt.Errorf("page still exists with status %q, id: %s", page.Status, id)
			}
		case "confluence_attachment":
			attachment, err := client.GetAttachment(id)
			if err == nil && attachment.Status != "trashed" {
				return fmt.Errorf("attachment still exists with status %q, id: %s", attachment.Status, id)
			}
		default:
			return fmt.Errorf("Unknown resource: type = %s, id = %s", r.Type, id)
		}
	}
	return nil
}

func confluenceExistsHelper(s *terraform.State, client *Client) error {
	for address, r := range s.RootModule().Resources {
		// Data sources are read-only lookups; there is nothing to destroy or check.
		if strings.HasPrefix(address, "data.") {
			continue
		}
		id := r.Primary.ID
		switch r.Type {
		case "confluence_page_property":
			pageID, propertyID, err := parsePagePropertyID(id)
			if err != nil {
				return err
			}
			if _, err := client.GetPageProperty(pageID, propertyID); err != nil {
				return err
			}
		case "confluence_page_restriction":
			state, err := client.GetPageRestrictionState(id)
			if err != nil {
				return err
			}
			if state.State == RestrictionStateOpen {
				return fmt.Errorf("page %s has no direct restrictions", id)
			}
		case "confluence_page":
			page, err := client.GetPage(id)
			if err != nil {
				return fmt.Errorf("received an error retrieving page: %s", err)
			}
			if page.Status == "trashed" {
				return fmt.Errorf("page %s is trashed", id)
			}
		case "confluence_attachment":
			_, err := client.GetAttachment(id)
			if err != nil {
				return fmt.Errorf("Received an error retrieving attachment %s", err)
			}
		default:
			return fmt.Errorf("Unknown resource: type = %s, id = %s", r.Type, id)
		}
	}
	return nil
}
