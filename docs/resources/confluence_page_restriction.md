# confluence_page_restriction

Manages the direct view and edit restrictions of a Confluence Cloud page using
the REST API v2 content permissions endpoints. It can reference either a
managed page or an existing page ID. The page itself is not modified.

This resource is authoritative: it owns **all** direct restrictions of the
page. Users and groups added outside Terraform are removed on the next apply.
Use one `confluence_page_restriction` per page.

## Only some people can edit

```hcl
data "confluence_current_user" "me" {}

data "confluence_group" "platform" {
  name = "platform-team"
}

resource "confluence_page_restriction" "edit" {
  page_id     = confluence_page.example.id
  state       = "EDIT_RESTRICTED"
  edit_users  = [data.confluence_current_user.me.account_id, var.owner_account_id]
  edit_groups = [data.confluence_group.platform.id]
}
```

## Only some people can view or edit

```hcl
data "confluence_group" "auditors" {
  name = "auditors"
}

resource "confluence_page_restriction" "private" {
  page_id     = confluence_page.example.id
  state       = "VIEW_RESTRICTED"
  edit_users  = [data.confluence_current_user.me.account_id]
  edit_groups = [data.confluence_group.platform.id]
  view_groups = [data.confluence_group.auditors.id]
}
```

## Arguments

- `page_id` - (Required, Forces new resource) Positive numeric Confluence page ID.
- `state` - (Required) `EDIT_RESTRICTED`: anyone who can see the page can view
  it, only listed principals can edit. `VIEW_RESTRICTED`: only listed
  principals can view it; editors can also view.
- `edit_users` - (Optional) Atlassian account IDs that can view and edit.
- `edit_groups` - (Optional) Group IDs whose members can view and edit.
- `view_users` - (Optional) Atlassian account IDs that can only view.
  Requires `state = "VIEW_RESTRICTED"`.
- `view_groups` - (Optional) Group IDs whose members can only view.
  Requires `state = "VIEW_RESTRICTED"`.
- `allow_self_lockout` - (Optional, default `false`) Allow changes that remove
  the API token account's own edit access. See [Self-lockout](#self-lockout).

Groups are identified by group **ID** (a UUID), not by name; use the
[`confluence_group`](../data-sources/confluence_group.md) data source to look one
up. Users are identified by Atlassian account ID, such as
`712020:3f8b2c1e-9a4d-4e6b-8c2f-1d5e7a9b0c3d`. A user or group must not be listed
as both editor and viewer; edit access already includes viewing.

## Attributes

- `id` - The page ID.

## Self-lockout

Confluence rejects any change that removes the calling account's own edit
access, unless `allow_self_lockout = true`. Keep the API token's account in
`edit_users` (see [`confluence_current_user`](../data-sources/confluence_current_user.md)),
or in a group listed in `edit_groups`. If Terraform loses edit
access, it can no longer update or remove the restrictions; a space admin must
then repair them in Confluence.

## Lifecycle

Apply first replaces the page's direct permissions, then sets its restriction
state. Refresh detects external changes to the state and to the listed users
and groups, and apply corrects them. A page that was opened outside Terraform
shows `state = "OPEN"` until the next apply.

Restrictions inherited from parent pages are not managed or reported. They
still apply even after this resource is destroyed.

Destroy sets the page to `OPEN` and deletes all its direct permissions. The page
is retained. A deleted page during refresh or destroy is treated as already
gone.

## Import

```sh
terraform import confluence_page_restriction.private 123456
```

The import ID is the page ID. `allow_self_lockout` is a local setting and
imports as `false`.

## Permissions

The token needs `read:page:confluence` and `write:page:confluence`, and its account
must be able to edit the page or administer the space. See the
[Confluence Cloud content permissions API](https://developer.atlassian.com/cloud/confluence/rest/v2/api-group-content-permissions/). See also [Token Scopes](../index.md#token-scopes).
