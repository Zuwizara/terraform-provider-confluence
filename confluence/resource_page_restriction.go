package confluence

import (
	"context"
	"fmt"
	"sort"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// pageRestrictionPrincipalFields maps each set attribute to the permission it grants.
var pageRestrictionPrincipalFields = []struct {
	attribute, operation, principalType string
}{
	{"edit_users", PermissionOperationUpdate, PrincipalTypeUser},
	{"edit_groups", PermissionOperationUpdate, PrincipalTypeGroup},
	{"view_users", PermissionOperationRead, PrincipalTypeUser},
	{"view_groups", PermissionOperationRead, PrincipalTypeGroup},
}

func resourcePageRestriction() *schema.Resource {
	principals := func(description string) *schema.Schema {
		return &schema.Schema{
			Type: schema.TypeSet, Optional: true,
			Elem:        &schema.Schema{Type: schema.TypeString, ValidateFunc: validation.StringIsNotWhiteSpace},
			Set:         schema.HashString,
			Description: description,
		}
	}
	return &schema.Resource{
		Create:        resourcePageRestrictionApply,
		Read:          resourcePageRestrictionRead,
		Update:        resourcePageRestrictionApply,
		Delete:        resourcePageRestrictionDelete,
		CustomizeDiff: resourcePageRestrictionCustomizeDiff,
		Importer:      &schema.ResourceImporter{StateContext: resourcePageRestrictionImport},
		Schema: map[string]*schema.Schema{
			"page_id": {
				Type: schema.TypeString, Required: true, ForceNew: true,
				ValidateFunc: validation.StringMatch(pagePropertyNumericID, "must be a positive numeric page ID"),
				Description:  "ID of the page whose direct restrictions are managed.",
			},
			"state": {
				Type: schema.TypeString, Required: true,
				ValidateFunc: validation.StringInSlice([]string{RestrictionStateEditRestricted, RestrictionStateViewRestricted}, false),
				Description:  "EDIT_RESTRICTED (anyone can view, only listed principals can edit) or VIEW_RESTRICTED (only listed principals can view or edit).",
			},
			"edit_users":  principals("Atlassian account IDs that can view and edit the page."),
			"edit_groups": principals("Group IDs whose members can view and edit the page."),
			"view_users":  principals("Atlassian account IDs that can only view the page. Requires state VIEW_RESTRICTED."),
			"view_groups": principals("Group IDs whose members can only view the page. Requires state VIEW_RESTRICTED."),
			"allow_self_lockout": {
				Type: schema.TypeBool, Optional: true, Default: false,
				Description: "Allow changes that remove the API token account's own edit access. Without it, Confluence rejects such changes.",
			},
		},
	}
}

func resourcePageRestrictionApply(d *schema.ResourceData, m interface{}) error {
	c := m.(*Client)
	pageID := d.Get("page_id").(string)
	state := d.Get("state").(string)
	allowSelfLockout := d.Get("allow_self_lockout").(bool)
	permissions, err := pageRestrictionPermissions(state, func(key string) []string { return setStrings(d.Get(key)) })
	if err != nil {
		return err
	}
	// Grant principals before tightening the state so the caller keeps edit
	// access whenever it is listed, then set the state the permissions apply to.
	if err := c.SetPagePermissions(pageID, permissions, allowSelfLockout); err != nil {
		return fmt.Errorf("setting permissions on page %s: %w", pageID, err)
	}
	if _, err := c.SetPageRestrictionState(pageID, state, allowSelfLockout); err != nil {
		return fmt.Errorf("setting restriction state on page %s: %w", pageID, err)
	}
	d.SetId(pageID)
	return resourcePageRestrictionRead(d, m)
}

func resourcePageRestrictionRead(d *schema.ResourceData, m interface{}) error {
	c := m.(*Client)
	pageID := d.Id()
	if !pagePropertyNumericID.MatchString(pageID) {
		return fmt.Errorf("invalid page restriction ID %q: expected a positive numeric page ID", pageID)
	}
	state, err := c.GetPageRestrictionState(pageID)
	if isNotFound(err) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return err
	}
	switch state.State {
	case RestrictionStateOpen, RestrictionStateEditRestricted, RestrictionStateViewRestricted:
	default:
		return fmt.Errorf("Confluence returned an unknown restriction state %q for page %s", state.State, pageID)
	}
	permissions, err := c.GetPagePermissions(pageID)
	if isNotFound(err) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return err
	}
	values := map[string]interface{}{"page_id": pageID, "state": state.State}
	for _, field := range pageRestrictionPrincipalFields {
		values[field.attribute] = []interface{}{}
	}
	for _, permission := range permissions {
		attribute := ""
		for _, field := range pageRestrictionPrincipalFields {
			if permission.Operation == field.operation && permission.Principal.PrincipalType == field.principalType {
				attribute = field.attribute
			}
		}
		if attribute == "" || permission.Principal.PrincipalID == "" {
			return fmt.Errorf("Confluence returned an unsupported permission %q for %s %q on page %s",
				permission.Operation, permission.Principal.PrincipalType, permission.Principal.PrincipalID, pageID)
		}
		values[attribute] = append(values[attribute].([]interface{}), permission.Principal.PrincipalID)
	}
	for key, value := range values {
		if err := d.Set(key, value); err != nil {
			return err
		}
	}
	return nil
}

func resourcePageRestrictionDelete(d *schema.ResourceData, m interface{}) error {
	c := m.(*Client)
	pageID := d.Id()
	allowSelfLockout := d.Get("allow_self_lockout").(bool)
	// Opening the page first cannot lock anyone out; then drop the entries.
	if _, err := c.SetPageRestrictionState(pageID, RestrictionStateOpen, allowSelfLockout); err != nil {
		if isNotFound(err) {
			return nil
		}
		return fmt.Errorf("opening page %s: %w", pageID, err)
	}
	if err := c.DeletePagePermissions(pageID, allowSelfLockout); err != nil && !isNotFound(err) {
		return fmt.Errorf("deleting permissions on page %s: %w", pageID, err)
	}
	return nil
}

func resourcePageRestrictionImport(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	if !pagePropertyNumericID.MatchString(d.Id()) {
		return nil, fmt.Errorf("invalid page restriction ID %q: expected a positive numeric page ID", d.Id())
	}
	if err := d.Set("page_id", d.Id()); err != nil {
		return nil, err
	}
	if err := d.Set("allow_self_lockout", false); err != nil {
		return nil, err
	}
	return []*schema.ResourceData{d}, nil
}

func resourcePageRestrictionCustomizeDiff(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
	// Validate only once every input is known; apply validates again.
	plan := d.GetRawPlan()
	if plan.IsNull() || !plan.IsKnown() {
		return nil
	}
	for _, key := range []string{"state", "edit_users", "edit_groups", "view_users", "view_groups"} {
		if !plan.GetAttr(key).IsWhollyKnown() {
			return nil
		}
	}
	_, err := pageRestrictionPermissions(d.Get("state").(string), func(key string) []string { return setStrings(d.Get(key)) })
	return err
}

// pageRestrictionPermissions builds the complete direct-permission set for a
// PUT request. A principal can hold only one operation, so listing it as both
// editor and viewer would never converge and is rejected.
func pageRestrictionPermissions(state string, get func(string) []string) ([]OperationPermissions, error) {
	byOperation := map[string][]ContentPrincipal{}
	operations := map[ContentPrincipal]string{}
	for _, field := range pageRestrictionPrincipalFields {
		ids := get(field.attribute)
		if field.operation == PermissionOperationRead && len(ids) > 0 && state != RestrictionStateViewRestricted {
			return nil, fmt.Errorf("%s requires state = %q; with %q everyone can view the page", field.attribute, RestrictionStateViewRestricted, state)
		}
		for _, id := range ids {
			principal := ContentPrincipal{PrincipalType: field.principalType, PrincipalID: id}
			if previous, ok := operations[principal]; ok && previous != field.operation {
				return nil, fmt.Errorf("%s %q is listed as both editor and viewer; edit access already includes viewing", field.principalType, id)
			}
			operations[principal] = field.operation
			byOperation[field.operation] = append(byOperation[field.operation], principal)
		}
	}
	permissions := []OperationPermissions{}
	for _, operation := range []string{PermissionOperationUpdate, PermissionOperationRead} {
		if principals := byOperation[operation]; len(principals) > 0 {
			permissions = append(permissions, OperationPermissions{Operation: operation, Principals: principals})
		}
	}
	return permissions, nil
}

func setStrings(value interface{}) []string {
	set, ok := value.(*schema.Set)
	if !ok || set == nil {
		return nil
	}
	result := make([]string, 0, set.Len())
	for _, item := range set.List() {
		result = append(result, item.(string))
	}
	sort.Strings(result)
	return result
}
