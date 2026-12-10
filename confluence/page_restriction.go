package confluence

import (
	"fmt"
	"net/url"
	"strconv"
)

// Direct restriction states of a content item (REST API v2 Content Permissions).
const (
	RestrictionStateOpen           = "OPEN"
	RestrictionStateEditRestricted = "EDIT_RESTRICTED"
	RestrictionStateViewRestricted = "VIEW_RESTRICTED"
)

// Operations a direct content permission can grant. A principal holds at most
// one of them; "update" implies the ability to view.
const (
	PermissionOperationRead   = "read"
	PermissionOperationUpdate = "update"
)

// Principal types a direct content permission can be assigned to.
const (
	PrincipalTypeUser  = "user"
	PrincipalTypeGroup = "group"
)

// RestrictionState is the direct restriction state of a page. Inherited
// restrictions are not represented.
type RestrictionState struct {
	State     string `json:"state"`
	CreatedAt string `json:"createdAt,omitempty"`
	CreatedBy string `json:"createdBy,omitempty"`
}

// ContentPrincipal identifies a user (Atlassian account ID) or a group (group ID).
type ContentPrincipal struct {
	PrincipalType string `json:"principalType"`
	PrincipalID   string `json:"principalId"`
}

// ContentPermission is one direct permission entry on a content item.
type ContentPermission struct {
	Operation string           `json:"operation"`
	Principal ContentPrincipal `json:"principal"`
}

// OperationPermissions assigns one operation to a set of principals.
type OperationPermissions struct {
	Operation  string             `json:"operation"`
	Principals []ContentPrincipal `json:"principals"`
}

type contentPermissionsRequest struct {
	Permissions []OperationPermissions `json:"permissions"`
}

func pageRestrictionPath(pageID, endpoint string, allowSelfLockout bool) string {
	path := "/api/v2/pages/" + url.PathEscape(pageID) + "/" + endpoint
	if allowSelfLockout {
		path += "?" + url.Values{"allow-self-lockout": {strconv.FormatBool(true)}}.Encode()
	}
	return path
}

func (c *Client) GetPageRestrictionState(pageID string) (*RestrictionState, error) {
	var result RestrictionState
	if err := c.Get(pageRestrictionPath(pageID, "restriction-state", false), &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) SetPageRestrictionState(pageID, state string, allowSelfLockout bool) (*RestrictionState, error) {
	var result RestrictionState
	request := &RestrictionState{State: state}
	if err := c.Put(pageRestrictionPath(pageID, "restriction-state", allowSelfLockout), request, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// GetPagePermissions returns all direct permissions on a page, following
// cursor pagination.
func (c *Client) GetPagePermissions(pageID string) ([]ContentPermission, error) {
	query := url.Values{"limit": {"250"}}
	seen := map[string]bool{}
	permissions := []ContentPermission{}
	for {
		var result struct {
			Results []ContentPermission `json:"results"`
			Links   struct {
				Next string `json:"next"`
			} `json:"_links"`
		}
		if err := c.Get(pageRestrictionPath(pageID, "permissions", false)+"?"+query.Encode(), &result); err != nil {
			return nil, err
		}
		permissions = append(permissions, result.Results...)
		if result.Links.Next == "" {
			return permissions, nil
		}
		// Rebuild the request locally; never forward credentials to a next-link host.
		next, err := url.Parse(result.Links.Next)
		if err != nil {
			return nil, fmt.Errorf("invalid permission pagination link: %w", err)
		}
		cursor := next.Query().Get("cursor")
		if cursor == "" || seen[cursor] {
			return nil, fmt.Errorf("missing or repeated permission pagination cursor")
		}
		seen[cursor] = true
		query.Set("cursor", cursor)
	}
}

// SetPagePermissions replaces all direct permissions on a page.
func (c *Client) SetPagePermissions(pageID string, permissions []OperationPermissions, allowSelfLockout bool) error {
	if permissions == nil {
		permissions = []OperationPermissions{}
	}
	request := &contentPermissionsRequest{Permissions: permissions}
	return c.Put(pageRestrictionPath(pageID, "permissions", allowSelfLockout), request, nil)
}

// DeletePagePermissions removes all direct permissions from a page.
func (c *Client) DeletePagePermissions(pageID string, allowSelfLockout bool) error {
	return c.Delete(pageRestrictionPath(pageID, "permissions", allowSelfLockout))
}
