package confluence

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Group is a Confluence user group (REST API v1).
type Group struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	UsageType string `json:"usageType,omitempty"`
	ManagedBy string `json:"managedBy,omitempty"`
}

// User is a Confluence user (REST API v1).
type User struct {
	AccountID   string `json:"accountId"`
	AccountType string `json:"accountType,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	PublicName  string `json:"publicName,omitempty"`
	Email       string `json:"email,omitempty"`
}

const groupSearchPageSize = 100

// maxGroupSearchPages bounds pagination against a misbehaving server.
const maxGroupSearchPages = 100

// FindGroupByName returns the group whose name matches exactly, ignoring case
// as Atlassian group names do. The API only offers a partial-match search, so
// every result page is inspected and ambiguous matches are rejected.
func (c *Client) FindGroupByName(name string) (*Group, error) {
	var found *Group
	start := 0
	for page := 0; page < maxGroupSearchPages; page++ {
		query := url.Values{
			"query": {name},
			"start": {strconv.Itoa(start)},
			"limit": {strconv.Itoa(groupSearchPageSize)},
		}
		var result struct {
			Results []Group `json:"results"`
			Links   struct {
				Next string `json:"next"`
			} `json:"_links"`
		}
		if err := c.Get("/rest/api/group/picker?"+query.Encode(), &result); err != nil {
			return nil, err
		}
		for i := range result.Results {
			group := result.Results[i]
			if !strings.EqualFold(group.Name, name) {
				continue
			}
			if found != nil && found.ID != group.ID {
				return nil, fmt.Errorf("multiple Confluence groups are named %q", name)
			}
			found = &group
		}
		if result.Links.Next == "" || len(result.Results) == 0 {
			if found == nil {
				return nil, fmt.Errorf("Confluence group %q was not found", name)
			}
			if found.ID == "" {
				return nil, fmt.Errorf("Confluence returned group %q without an ID", name)
			}
			return found, nil
		}
		start += len(result.Results)
	}
	return nil, fmt.Errorf("too many results while searching for Confluence group %q", name)
}

// GetCurrentUser returns the account that owns the API token.
func (c *Client) GetCurrentUser() (*User, error) {
	var user User
	if err := c.Get("/rest/api/user/current", &user); err != nil {
		return nil, err
	}
	if user.AccountID == "" {
		return nil, fmt.Errorf("Confluence returned the current user without an account ID")
	}
	return &user, nil
}
