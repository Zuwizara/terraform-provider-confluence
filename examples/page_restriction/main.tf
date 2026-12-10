terraform {
  required_providers {
    confluence = {
      source = "zuwizara/confluence"
    }
  }
}

# Uses CONFLUENCE_CLOUD_ID and CONFLUENCE_API_TOKEN.
provider "confluence" {}

variable "space_key" {
  type        = string
  description = "Key of the Confluence space for the example page."
}

variable "viewer_groups" {
  type        = set(string)
  default     = []
  description = "Names of groups that may view, but not edit, the page."
}

# The API token's account must keep edit access to the page.
data "confluence_current_user" "me" {}

data "confluence_group" "viewers" {
  for_each = var.viewer_groups
  name     = each.value
}

data "confluence_space" "example" {
  key = var.space_key
}

resource "confluence_page" "example" {
  space_id = data.confluence_space.example.id
  title    = "Page restrictions example"
  body     = "<p>Only the Terraform service account can edit this page.</p>"
}

resource "confluence_page_restriction" "example" {
  page_id     = confluence_page.example.id
  state       = "VIEW_RESTRICTED"
  edit_users  = [data.confluence_current_user.me.account_id]
  view_groups = [for group in data.confluence_group.viewers : group.id]
}
