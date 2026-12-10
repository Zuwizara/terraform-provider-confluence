## Unreleased

## 0.0.3 (2026-12-10)

FEATURES:

- Added `confluence_page_restriction` to manage a page's direct view and edit
  restrictions for users and groups through the REST API v2 content
  permissions endpoints, with self-lockout protection and import.
- Added `confluence_group` to look up a group ID by name and
  `confluence_current_user` to look up the API token's account ID, for use in
  page restrictions.

BUG FIXES:

- `confluence_attachment`: changing `data` failed with HTTP 500 because the
  content was sent to the attachment-properties endpoint. It is now uploaded
  as a new version, like `file_path` changes.
- `confluence_attachment`: an attachment deleted outside Terraform stays
  readable in the trash and was treated as present. It is now recreated.

DOCUMENTATION:

- Added a table of the Atlassian token scopes each resource and data source
  needs, including `delete:page:confluence` for destroying pages.

## 0.0.2 (2026-10-02)

FEATURES:

- Added `confluence_page_property` for Cloud page JSON properties, including
  plain string values, structured JSON, explicit adoption of existing keys,
  import, and a full-width layout example.

## 0.0.1 (2026-09-25)

BREAKING CHANGES:

- This fork is a fresh start and does not migrate state from the original
  provider or earlier versions of this fork.
- Replaced `confluence_content` with the Cloud v2-oriented
  `confluence_page` resource.
- Consolidated inline and file uploads into `confluence_attachment`. Exactly
  one of `data` or `file_path` is required; file hashes are calculated by the
  provider.
- Updated provider authentication and configuration for Confluence Cloud.

FEATURES:

- Added a Confluence Cloud space data source.
- Added page and attachment support based on the Confluence Cloud REST API v2.
