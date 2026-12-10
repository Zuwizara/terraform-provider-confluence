package confluence

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func dataSourceGroup() *schema.Resource {
	return &schema.Resource{
		Read: dataSourceGroupRead,
		Schema: map[string]*schema.Schema{
			"name": {
				Type: schema.TypeString, Required: true,
				ValidateFunc: validation.StringIsNotWhiteSpace,
				Description:  "Group name. Matched exactly, ignoring case.",
			},
			"usage_type": {Type: schema.TypeString, Computed: true, Description: "USERBASE_GROUP or TEAM_COLLABORATION."},
			"managed_by": {Type: schema.TypeString, Computed: true, Description: "Who manages the group membership."},
		},
	}
}

func dataSourceGroupRead(d *schema.ResourceData, m interface{}) error {
	group, err := m.(*Client).FindGroupByName(d.Get("name").(string))
	if err != nil {
		return err
	}
	d.SetId(group.ID)
	for key, value := range map[string]interface{}{
		"name": group.Name, "usage_type": group.UsageType, "managed_by": group.ManagedBy,
	} {
		if err := d.Set(key, value); err != nil {
			return err
		}
	}
	return nil
}

func dataSourceCurrentUser() *schema.Resource {
	return &schema.Resource{
		Read: dataSourceCurrentUserRead,
		Schema: map[string]*schema.Schema{
			"account_id":   {Type: schema.TypeString, Computed: true, Description: "Atlassian account ID of the API token's account."},
			"account_type": {Type: schema.TypeString, Computed: true, Description: "atlassian, app, or empty if unavailable."},
			"display_name": {Type: schema.TypeString, Computed: true, Description: "Display name, subject to profile visibility."},
			"public_name":  {Type: schema.TypeString, Computed: true, Description: "Public name."},
		},
	}
}

func dataSourceCurrentUserRead(d *schema.ResourceData, m interface{}) error {
	user, err := m.(*Client).GetCurrentUser()
	if err != nil {
		return err
	}
	d.SetId(user.AccountID)
	for key, value := range map[string]interface{}{
		"account_id": user.AccountID, "account_type": user.AccountType,
		"display_name": user.DisplayName, "public_name": user.PublicName,
	} {
		if err := d.Set(key, value); err != nil {
			return err
		}
	}
	return nil
}
