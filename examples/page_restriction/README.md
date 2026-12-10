# Page restrictions

Creates a page that only the Terraform service account can edit and that only
the listed groups can view.

Configure `CONFLUENCE_CLOUD_ID`, `CONFLUENCE_API_TOKEN`, and `TF_VAR_space_key`,
then run `terraform init`, `terraform plan`, and `terraform apply` with a
provider build that includes `confluence_page_restriction`. Optionally set
`TF_VAR_viewer_groups` to group names, for example `'["auditors"]'`.

The API token's account is looked up with `confluence_current_user` and kept as
the only editor, because Confluence rejects changes that would remove its edit
access. Group names are resolved to IDs with `confluence_group`, which needs the
`read:group:confluence` scope. Destroy removes the restrictions and deletes this
example page.

See the [resource documentation](../../docs/resources/confluence_page_restriction.md)
for state values, lockout protection, import, and lifecycle behavior.
