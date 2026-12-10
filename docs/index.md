---
layout: "confluence"
page_title: "Provider: Confluence"
sidebar_current: "docs-confluence-index"
description: |-
  The Confluence provider is used to interact with Confluence.
  It can automate the publishing of content and is often used to publish
  information about other resources created in terraform.
---

# Confluence Provider

The Confluence provider is used to interact with Confluence Cloud. Confluence
Data Center and Confluence Server are not supported. The provider needs to be
configured with the proper credentials before it can be used.

Use the navigation to the left to read about the available data sources.

## Example Usage

```hcl
provider "confluence" {
	cloud_id = "00000000-0000-0000-0000-000000000000"
	api_token = var.confluence_api_token
}

data "confluence_space" "docs" {
	key = "MYSPACE"
}

resource "confluence_page" "default" {
	space_id = data.confluence_space.docs.id
	title    = "Example Page"
	body     = "<p>This page was built with Terraform</p>"
}
```

## Authentication

Use a scoped Atlassian service-account API token. The provider sends it as a
Bearer token to `https://api.atlassian.com/ex/confluence/{cloud_id}/wiki`.

The token's account also needs Confluence access on the site and the matching
space and page permissions. Scopes only limit what the token may do; they do
not grant access by themselves.

The Cloud ID of a site is published at
`https://<site>.atlassian.net/_edge/tenant_info`.

## Token Scopes

Create the token with the granular scopes of every resource and data source
you use. Missing scopes fail with `HTTP 401 ... scope does not match`.

| Resource / data source | Required scopes |
|---|---|
| `confluence_space` (data) | `read:space:confluence` |
| `confluence_page` | `read:page:confluence`, `write:page:confluence`, `delete:page:confluence` |
| `confluence_page_property` | `read:page:confluence`, `write:page:confluence` |
| `confluence_page_restriction` | `read:page:confluence`, `write:page:confluence` |
| `confluence_attachment` | `read:attachment:confluence`, `write:attachment:confluence`, `delete:attachment:confluence`, `read:content-details:confluence`, `readonly:content.attachment:confluence` |
| `confluence_group` (data) | `read:group:confluence` |
| `confluence_current_user` (data) | `read:content-details:confluence` |

For the full provider, combine all of them:

```text
read:space:confluence
read:page:confluence
write:page:confluence
delete:page:confluence
read:attachment:confluence
write:attachment:confluence
delete:attachment:confluence
read:content-details:confluence
readonly:content.attachment:confluence
read:group:confluence
```

Notes:

- `confluence_page` needs `delete:page:confluence` only for destroy, which
  moves the page to the space's trash.
- `confluence_attachment`, `confluence_group` and `confluence_current_user` also
  call REST API v1 endpoints, because REST API v2 has no equivalent. With
  classic scopes, use `write:confluence-file` for attachment uploads, `read:confluence-groups` for groups and `read:confluence-user`
  for the current user.
- Downloading attachment content for drift detection uses the attachment's
  download link, which is not part of the REST API reference. Its scope is
  `readonly:content.attachment:confluence` ("Download attachments").
- Scopes are taken from Atlassian's REST API v1 and v2 references. An Atlassian
  API token's scopes cannot be changed after creation; create a new token to
  add one.

## Argument Reference

- `cloud_id` - (Required) Atlassian Cloud ID. It can also be set with
  `CONFLUENCE_CLOUD_ID`.
- `api_token` - (Required, Sensitive) Scoped Atlassian service-account token.
  It can also be set with `CONFLUENCE_API_TOKEN`.
