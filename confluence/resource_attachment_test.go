package confluence

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestAccConfluenceAttachment_Created(t *testing.T) {
	rName := acctest.RandomWithPrefix("resource-attachment-test")
	resourceName := "confluence_attachment.default"

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		Providers:    testAccProviders,
		CheckDestroy: testAccCheckConfluenceDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccCheckConfluenceAttachmentConfigRequired(rName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckConfluenceExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "title", "file.txt"),
					resource.TestCheckResourceAttr(resourceName, "data", rName),
					resource.TestCheckResourceAttr(resourceName, "version", "1"),
				),
			},
		},
	})
}

// Covers content updates, file uploads and an attachment deleted outside
// Terraform, which Confluence keeps readable in the trash.
func TestAccConfluenceAttachment_Lifecycle(t *testing.T) {
	rName := acctest.RandomWithPrefix("resource-attachment-lifecycle")
	inline := "confluence_attachment.inline"
	file := "confluence_attachment.file"
	filePath := filepath.Join(t.TempDir(), "report.txt")
	writeFile := func(content string) {
		if err := os.WriteFile(filePath, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("file content v1\n")
	config := func(data string) string {
		return testAccConfluencePageConfig(rName, "<p>Attachment lifecycle test</p>") + fmt.Sprintf(`
resource "confluence_attachment" "inline" {
  page_id = confluence_page.default.id
  title   = "inline.txt"
  data    = %q
}

resource "confluence_attachment" "file" {
  page_id    = confluence_page.default.id
  title      = "report.txt"
  file_path  = %q
  media_type = "text/plain"
}
`, data, filePath)
	}
	var inlineID string
	captureID := func(s *terraform.State) error {
		inlineID = s.RootModule().Resources[inline].Primary.ID
		return nil
	}
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		Providers:    testAccProviders,
		CheckDestroy: testAccCheckConfluenceDestroy,
		Steps: []resource.TestStep{
			{
				Config: config("inline content v1"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(inline, "data", "inline content v1"),
					resource.TestCheckResourceAttr(inline, "version", "1"),
					resource.TestCheckResourceAttr(file, "version", "1"),
					resource.TestCheckResourceAttr(file, "file_sha256", attachmentSHA256([]byte("file content v1\n"))),
				),
			},
			{
				PreConfig: func() { writeFile("file content v2\n") },
				Config:    config("inline content v2"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(inline, "data", "inline content v2"),
					resource.TestCheckResourceAttr(inline, "version", "2"),
					resource.TestCheckResourceAttr(file, "version", "2"),
					resource.TestCheckResourceAttr(file, "file_sha256", attachmentSHA256([]byte("file content v2\n"))),
					captureID,
				),
			},
			{Config: config("inline content v2"), PlanOnly: true},
			{
				// Deleted outside Terraform: the attachment is trashed and must be uploaded again.
				PreConfig: func() {
					if err := testAccProvider.Meta().(*Client).DeleteAttachment(inlineID); err != nil {
						t.Fatal(err)
					}
				},
				Config: config("inline content v2"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(inline, "data", "inline content v2"),
					func(s *terraform.State) error {
						if id := s.RootModule().Resources[inline].Primary.ID; id == inlineID {
							return fmt.Errorf("trashed attachment %s was not replaced", id)
						}
						return nil
					},
				),
			},
		},
	})
}

func testAccCheckConfluenceAttachmentConfigRequired(rName string) string {
	time.Sleep(time.Second)
	return fmt.Sprintf(`
data "confluence_space" "test" {
  key = %q
}

resource "confluence_page" "default" {
  space_id = data.confluence_space.test.id
  title    = %q
  body     = "Original value"
}

resource "confluence_attachment" "default" {
  title = "file.txt"
  data  = %q
  page_id = confluence_page.default.id
}
`, os.Getenv("CONFLUENCE_SPACE"), rName, rName)
}
