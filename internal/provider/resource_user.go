package provider

import (
	"context"
	"fmt"
	"net/http"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
)

// Ensure provider defined types fully satisfy framework interfaces
var (
	_ resource.Resource                = &lakekeeperUserResource{}
	_ resource.ResourceWithConfigure   = &lakekeeperUserResource{}
	_ resource.ResourceWithImportState = &lakekeeperUserResource{}
)

func init() {
	registerResource(NewLakekeeperUserResource)
}

// NewLakekeeperUserResource is a helper function to simplify the provider implementation.
func NewLakekeeperUserResource() resource.Resource {
	return &lakekeeperUserResource{}
}

func (r *lakekeeperUserResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_user"
}

// lakekeeperUserResource defines the resource implementation.
type lakekeeperUserResource struct {
	client *api.Client
}

func (r *lakekeeperUserResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: fmt.Sprintf(`The ` + "`lakekeeper_user`" + ` resource allows to manage the lifecycle of a lakekeeper user.

**Upstream API**: [Lakekeeper REST API docs](https://docs.lakekeeper.io/docs/nightly/api/management/#tag/user)`),

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: `The ID of the user. The id must be identical to the subject in JWT tokens, prefixed with` + "`<idp-identifier>~`" + `. For example: ` + "`oidc~1234567890`" + " for OIDC users or `kubernetes~1234567890` for Kubernetes users. Changing it replaces the user.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.RegexMatches(
						regexp.MustCompile("^[^~]+~.+"),
						"The id must be in the format `<idp-identifier>~<id>`, for example `oidc~1234567890`.",
					),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name of the user.",
				Required:            true,
			},
			"email": schema.StringAttribute{
				MarkdownDescription: "The email of the user.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"user_type": schema.StringAttribute{
				MarkdownDescription: fmt.Sprintf("The type of the user, must be `%s` or `%s`", api.UserTypeHuman, api.UserTypeApplication),
				Required:            true,
				Validators:          []validator.String{stringvalidator.OneOf(api.UserTypeHuman, api.UserTypeApplication)},
			},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "When the user has been created.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"updated_at": schema.StringAttribute{
				MarkdownDescription: "When the user has last been modified.",
				Computed:            true,
			},
			"last_updated_with": schema.StringAttribute{
				MarkdownDescription: "The endpoint who last modified the user.",
				Computed:            true,
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *lakekeeperUserResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	resourceData := req.ProviderData.(*LakekeeperResourceData)
	r.client = resourceData.Client
}

// Create creates a new upstream resources and adds it into the Terraform state.
func (r *lakekeeperUserResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var state LakekeeperUserDataSourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	userType := state.UserType.ValueStringPointer()

	provision := api.ProvisionUserRequest{
		ID:             state.ID.ValueStringPointer(),
		Name:           state.Name.ValueStringPointer(),
		Email:          state.Email.ValueStringPointer(),
		UpdateIfExists: false,
	}

	if userType != nil && *userType != "" {
		provision.UserType = userType
	}

	user, err := r.provisionUser(ctx, provision)
	if err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf("Unable to create user %s, %v", state.ID.ValueString(), err))
		return
	}

	state.ID = types.StringValue(user.ID)
	state.Name = types.StringValue(user.Name)
	state.Email = types.StringPointerValue(user.Email)
	state.UserType = types.StringValue(user.UserType)
	state.CreatedAt = types.StringValue(user.CreatedAt)
	state.UpdatedAt = types.StringPointerValue(user.UpdatedAt)
	state.LastUpdatedWith = types.StringValue(user.LastUpdatedWith)

	// Log the creation of the resource
	tflog.Debug(ctx, "created a user", map[string]any{
		"name": state.Name.ValueString(), "id": state.ID.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Read refreshes the Terraform state with the latest data.
func (r *lakekeeperUserResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state LakekeeperUserDataSourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()

	user, err := r.client.GetUser(ctx, id)
	if err != nil {
		if api.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf("Unable to read user %s, %v", id, err))
		return
	}

	state.ID = types.StringValue(user.ID)
	state.Name = types.StringValue(user.Name)
	state.Email = types.StringPointerValue(user.Email)
	state.UserType = types.StringValue(user.UserType)
	state.CreatedAt = types.StringValue(user.CreatedAt)
	state.UpdatedAt = types.StringPointerValue(user.UpdatedAt)
	state.LastUpdatedWith = types.StringValue(user.LastUpdatedWith)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Updates updates the resource in-place.
func (r *lakekeeperUserResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state LakekeeperUserDataSourceModel
	var plan LakekeeperUserDataSourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	// Read Terraform state data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() {
		return
	}

	if state.ID.IsNull() || state.ID.IsUnknown() || state.ID.ValueString() == "" {
		resp.Diagnostics.AddError("Incorrect resource definition", "Resource was requested to perform an in-place upgrade with a null ID.")
		return
	}

	id := state.ID.ValueString()

	err := r.client.UpdateUser(ctx, id, api.UserRequest{
		Name:     plan.Name.ValueString(),
		Email:    plan.Email.ValueStringPointer(),
		UserType: plan.UserType.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf("Unable to update user %s, %v", id, err))
		return
	}

	user, err := r.client.GetUser(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf("Unable to read user %s after updating it, %v", id, err))
		return
	}

	state.ID = types.StringValue(user.ID)
	state.Name = types.StringValue(user.Name)
	state.Email = types.StringPointerValue(user.Email)
	state.UserType = types.StringValue(user.UserType)
	state.CreatedAt = types.StringValue(user.CreatedAt)
	state.UpdatedAt = types.StringPointerValue(user.UpdatedAt)
	state.LastUpdatedWith = types.StringValue(user.LastUpdatedWith)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Deletes removes the resource.
func (r *lakekeeperUserResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state LakekeeperUserDataSourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()

	if id == "" {
		resp.Diagnostics.AddError("Incorrect state", "Unable to delete user without ID")
		return
	}

	err := r.client.DeleteUser(ctx, id)
	if err != nil && !api.IsNotFound(err) {
		resp.Diagnostics.AddError("Lakekeeper API error occurred", fmt.Sprintf("Unable to delete user %s, %v", id, err))
		return
	}

	resp.State.RemoveResource(ctx)
}

// ImportState imports the resource into the Terraform state.
func (r *lakekeeperUserResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// provisionUser creates a user. Create passes UpdateIfExists false instead of
// adopting a live user it does not manage. Lakekeeper keeps a deleted user's
// row as a tombstone, though, and answers that request with 409 while Get
// reports the user as 404. In that case the tombstone is revived.
func (r *lakekeeperUserResource) provisionUser(ctx context.Context, req api.ProvisionUserRequest) (*api.User, error) {
	user, err := r.client.ProvisionUser(ctx, req)
	if err == nil || api.StatusCode(err) != http.StatusConflict || req.ID == nil {
		return user, err
	}

	// A 409 means a row with this ID exists, visible or not. Only a 404 keeps
	// it from being a live user, which stays a conflict.
	if _, getErr := r.client.GetUser(ctx, *req.ID); !api.IsNotFound(getErr) {
		if getErr != nil {
			return nil, fmt.Errorf("%w (checking for a soft-deleted user: %v)", err, getErr)
		}
		return nil, err
	}

	req.UpdateIfExists = true
	return r.client.ProvisionUser(ctx, req)
}
