# confluence_current_user

Returns the account that owns the provider's API token. Use it to keep that
account as an editor in `confluence_page_restriction`, so Terraform does not
lock itself out of the page.

```hcl
data "confluence_current_user" "me" {}

resource "confluence_page_restriction" "example" {
  page_id    = confluence_page.example.id
  state      = "EDIT_RESTRICTED"
  edit_users = [data.confluence_current_user.me.account_id]
}
```

## Attributes

- `id` - Same as `account_id`.
- `account_id` - Atlassian account ID, such as `712020:3f8b2c1e-...`.
- `account_type` - `atlassian`, `app`, or empty if unavailable.
- `display_name` - Display name, subject to profile visibility.
- `public_name` - Public name.

## Permissions

The token needs `read:content-details:confluence` (classic: `read:confluence-user`).
This uses the REST API v1
[current user endpoint](https://developer.atlassian.com/cloud/confluence/rest/v1/api-group-users/),
because REST API v2 has no equivalent. See also [Token Scopes](../index.md#token-scopes).
