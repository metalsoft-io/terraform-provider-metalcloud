package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	sdk "github.com/metalsoft-io/metalcloud-sdk-go"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &InfrastructureResource{}
var _ resource.ResourceWithImportState = &InfrastructureResource{}

func NewInfrastructureResource() resource.Resource {
	return &InfrastructureResource{}
}

// InfrastructureResource defines the resource implementation.
type InfrastructureResource struct {
	client *sdk.APIClient
}

// InfrastructureResourceModel describes the resource data model.
type InfrastructureResourceModel struct {
	InfrastructureId           types.String `tfsdk:"infrastructure_id"`
	Label                      types.String `tfsdk:"label"`
	SiteId                     types.String `tfsdk:"site_id"`
	PreventDeploy              types.Bool   `tfsdk:"prevent_deploy"`
	AwaitDeployFinish          types.Bool   `tfsdk:"await_deploy_finish"`
	AllowDataLoss              types.Bool   `tfsdk:"allow_data_loss"`
	AttemptSoftShutdown        types.Bool   `tfsdk:"attempt_soft_shutdown"`
	SoftShutdownTimeoutSeconds types.Int64  `tfsdk:"soft_shutdown_timeout_seconds"`
	AttemptHardShutdown        types.Bool   `tfsdk:"attempt_hard_shutdown"`
	ForceShutdown              types.Bool   `tfsdk:"force_shutdown"`
}

func (r *InfrastructureResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_infrastructure"
}

func (r *InfrastructureResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		// This description is used by the documentation generator and the language server.
		MarkdownDescription: "Infrastructure resource",

		Attributes: map[string]schema.Attribute{
			"infrastructure_id": schema.StringAttribute{
				MarkdownDescription: "Infrastructure Id",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"label": schema.StringAttribute{
				MarkdownDescription: "Infrastructure label",
				Required:            true,
			},
			"site_id": schema.StringAttribute{
				MarkdownDescription: "Site Id. Changing it forces a new resource.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"prevent_deploy": schema.BoolAttribute{
				MarkdownDescription: "Prevent infrastructure deploy",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
			"await_deploy_finish": schema.BoolAttribute{
				MarkdownDescription: "Await deploy finish",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"allow_data_loss": schema.BoolAttribute{
				MarkdownDescription: "Allow data loss",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"attempt_soft_shutdown": schema.BoolAttribute{
				MarkdownDescription: "Attempt a soft (ACPI) power off of the servers before the deploy",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
			"soft_shutdown_timeout_seconds": schema.Int64Attribute{
				MarkdownDescription: "Seconds to wait for the soft shutdown before attempting a hard shutdown",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(180),
			},
			"attempt_hard_shutdown": schema.BoolAttribute{
				MarkdownDescription: "Force a hard power off when the soft shutdown timeout expires",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
			"force_shutdown": schema.BoolAttribute{
				MarkdownDescription: "Force an immediate shutdown of all servers in the infrastructure",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
		},
	}
}

func (r *InfrastructureResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*sdk.APIClient)

	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *sdk.APIClient, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	r.client = client
}

func (r *InfrastructureResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data InfrastructureResourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	siteId, ok := convertTfStringToInt64(&resp.Diagnostics, "Site Id", data.SiteId)
	if !ok {
		return
	}

	infrastructure, response, err := r.client.InfrastructureAPI.CreateInfrastructure(ctx).
		InfrastructureCreate(sdk.InfrastructureCreate{
			Label:  sdk.PtrString(data.Label.ValueString()),
			SiteId: siteId,
			Meta:   &sdk.InfrastructureMeta{Name: sdk.PtrString(data.Label.ValueString())},
		}).
		Execute()
	if !ensureNoError(&resp.Diagnostics, err, response, []int{201}, "create infrastructure") {
		return
	}

	data.InfrastructureId = convertInt64IdToTfString(infrastructure.Id)

	tflog.Trace(ctx, fmt.Sprintf("created infrastructure resource Id %s", data.InfrastructureId.ValueString()))

	// Save data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *InfrastructureResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data InfrastructureResourceModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	infrastructureId, ok := convertTfStringToInt64(&resp.Diagnostics, "Infrastructure Id", data.InfrastructureId)
	if !ok {
		return
	}

	infrastructure, response, err := r.client.InfrastructureAPI.
		GetInfrastructure(ctx, infrastructureId).
		Execute()
	if !ensureNoError(&resp.Diagnostics, err, response, []int{200}, "read infrastructure") {
		return
	}

	// Update writes the label to the design configuration, which only reaches the
	// infrastructure object with the next deploy, so read it from the configuration.
	if infrastructure.Config.Label != nil {
		data.Label = types.StringValue(*infrastructure.Config.Label)
	} else {
		data.Label = types.StringValue(infrastructure.Label)
	}
	data.SiteId = convertInt64IdToTfString(infrastructure.SiteId)

	// The deploy options exist only in Terraform. After an import they are null, so set them to
	// their schema defaults to keep the first plan after an import free of spurious changes.
	if data.PreventDeploy.IsNull() {
		data.PreventDeploy = types.BoolValue(true)
	}
	if data.AwaitDeployFinish.IsNull() {
		data.AwaitDeployFinish = types.BoolValue(false)
	}
	if data.AllowDataLoss.IsNull() {
		data.AllowDataLoss = types.BoolValue(false)
	}
	if data.AttemptSoftShutdown.IsNull() {
		data.AttemptSoftShutdown = types.BoolValue(true)
	}
	if data.SoftShutdownTimeoutSeconds.IsNull() {
		data.SoftShutdownTimeoutSeconds = types.Int64Value(180)
	}
	if data.AttemptHardShutdown.IsNull() {
		data.AttemptHardShutdown = types.BoolValue(true)
	}
	if data.ForceShutdown.IsNull() {
		data.ForceShutdown = types.BoolValue(false)
	}

	tflog.Trace(ctx, fmt.Sprintf("read infrastructure resource Id %s", data.InfrastructureId.ValueString()))

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *InfrastructureResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data InfrastructureResourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	infrastructureId, ok := convertTfStringToInt64(&resp.Diagnostics, "Infrastructure Id", data.InfrastructureId)
	if !ok {
		return
	}

	infrastructure, response, err := r.client.InfrastructureAPI.
		GetInfrastructure(ctx, infrastructureId).
		Execute()
	if !ensureNoError(&resp.Diagnostics, err, response, []int{200}, "read infrastructure") {
		return
	}

	_, response, err = r.client.InfrastructureAPI.
		UpdateInfrastructureConfiguration(ctx, infrastructureId).
		UpdateInfrastructure(sdk.UpdateInfrastructure{
			Label: sdk.PtrString(data.Label.ValueString()),
		}).
		IfMatch(fmt.Sprintf("%d", int32(infrastructure.Revision))).
		Execute()
	if !ensureNoError(&resp.Diagnostics, err, response, []int{200}, "update infrastructure") {
		return
	}

	tflog.Trace(ctx, fmt.Sprintf("updated infrastructure resource Id %s", data.InfrastructureId.ValueString()))

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *InfrastructureResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data InfrastructureResourceModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	infrastructureId, ok := convertTfStringToInt64(&resp.Diagnostics, "Infrastructure Id", data.InfrastructureId)
	if !ok {
		return
	}

	infrastructure, response, err := r.client.InfrastructureAPI.GetInfrastructure(ctx, infrastructureId).Execute()
	if !ensureNoError(&resp.Diagnostics, err, response, []int{200}, "read Infrastructure") {
		return
	}

	response, err = r.client.InfrastructureAPI.
		DeleteInfrastructure(ctx, infrastructureId).
		IfMatch(fmt.Sprintf("%d", int(infrastructure.Revision))).
		Execute()
	if !ensureNoError(&resp.Diagnostics, err, response, []int{204}, "delete Infrastructure") {
		return
	}

	if !data.PreventDeploy.ValueBool() {
		if !deployInfrastructure(ctx, r.client, data.InfrastructureId, buildDeployOptions(data.AllowDataLoss, data.AttemptSoftShutdown, data.SoftShutdownTimeoutSeconds, data.AttemptHardShutdown, data.ForceShutdown), data.AwaitDeployFinish, &resp.Diagnostics) {
			return
		}
	} else {
		resp.Diagnostics.AddWarning(
			"Infrastructure Marked for Deletion but Not Deployed",
			fmt.Sprintf("Infrastructure Id %s was marked for deletion, but no deploy was triggered because prevent_deploy is true. "+
				"If it was deployed, its resources remain active until the infrastructure is deployed in MetalCloud. "+
				"To have terraform destroy tear it down, set prevent_deploy = false and run terraform apply before terraform destroy; "+
				"the setting is read from state, so changing it only in configuration has no effect on destroy.",
				data.InfrastructureId.ValueString()),
		)
	}

	tflog.Trace(ctx, fmt.Sprintf("deleted infrastructure resource Id %s", data.InfrastructureId.ValueString()))
}

func (r *InfrastructureResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("infrastructure_id"), req, resp)
}
