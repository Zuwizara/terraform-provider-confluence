# confluence_group

Looks up a Confluence Cloud group by name, mainly to get the group ID that
`confluence_page_restriction` needs.

```hcl
data "confluence_group" "auditors" {
  name = "auditors"
}

resource "confluence_page_restriction" "example" {
  page_id     = confluence_page.example.id
  state       = "VIEW_RESTRICTED"
  edit_users  = [data.confluence_current_user.me.account_id]
  view_groups = [data.confluence_group.auditors.id]
}
```

The REST API only offers a partial-match group search, so the provider pages
through its results and keeps the group whose name matches exactly, ignoring
case. A missing group, or several groups whose names differ only in case,
produce an error.

## Arguments

- `name` - (Required) Group name.

## Attributes

- `id` - Group ID, a UUID such as `a5c2d8f1-4b3e-4f7a-9c6d-2e8b1f0a7d34`.
- `name` - Group name as stored in Confluence.
- `usage_type` - `USERBASE_GROUP` or `TEAM_COLLABORATION`.
- `managed_by` - `ADMINS`, `EXTERNAL`, `TEAM_MEMBERS` or `OPEN`.

## Permissions

The token needs `read:group:confluence` (classic: `read:confluence-groups`), and
its account must be able to use the Confluence site. This uses the REST API v1
[group search](https://developer.atlassian.com/cloud/confluence/rest/v1/api-group-group/),
because REST API v2 has no group endpoints. See also [Token Scopes](../index.md#token-scopes).
