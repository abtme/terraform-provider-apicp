package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/abtme/terraform-provider-apicp/internal/client"
)

var _ resource.Resource = &WebDomainResource{}
var _ resource.ResourceWithImportState = &WebDomainResource{}
var _ resource.ResourceWithValidateConfig = &WebDomainResource{}

// ValidateConfig refuses http_redirect = false without a proxy_port at plan time (apicp answers 422 for it).
func (r *WebDomainResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg WebDomainResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() || cfg.HTTPRedirect.IsNull() || cfg.HTTPRedirect.IsUnknown() || cfg.HTTPRedirect.ValueBool() {
		return
	}
	if cfg.ProxyPort.IsUnknown() {
		return
	}
	if cfg.ProxyPort.IsNull() || cfg.ProxyPort.ValueInt64() == 0 {
		resp.Diagnostics.AddAttributeError(path.Root("http_redirect"), "http_redirect = false needs a proxy site",
			"Serving plain HTTP instead of redirecting it to HTTPS is only for proxy sites: set proxy_port too.")
	}
}

func NewWebDomainResource() resource.Resource { return &WebDomainResource{} }

type WebDomainResource struct{ client *client.Client }

type WebDomainResourceModel struct {
	ID              types.String `tfsdk:"id"`
	Domain          types.String `tfsdk:"domain"`
	Aliases         types.Set    `tfsdk:"aliases"`
	NodeID          types.String `tfsdk:"node_id"`
	DocumentRoot    types.String `tfsdk:"document_root"`
	UnixUser        types.String `tfsdk:"unix_user"`
	Status          types.String `tfsdk:"status"`
	TLSEnabled      types.Bool   `tfsdk:"tls_enabled"`
	PHPVersion      types.String `tfsdk:"php_version"`
	NodeVersion     types.String `tfsdk:"node_version"`
	AppEntry        types.String `tfsdk:"app_entry"`
	AppPort         types.Int64  `tfsdk:"app_port"`
	ProxyPort       types.Int64  `tfsdk:"proxy_port"`
	HTTPRedirect    types.Bool   `tfsdk:"http_redirect"`
	RedirectAliases types.Bool   `tfsdk:"redirect_aliases"`
	HTTP2           types.Bool   `tfsdk:"http2"`
}

func (m *WebDomainResourceModel) runtime() client.VhostRuntime {
	rt := client.VhostRuntime{PHPVersion: m.PHPVersion.ValueString(), NodeVersion: m.NodeVersion.ValueString(), AppEntry: m.AppEntry.ValueString(), ProxyPort: int(m.ProxyPort.ValueInt64())}
	// Sent only when known (set in the configuration, or kept from state): older apicp never sees the field.
	if !m.HTTPRedirect.IsNull() && !m.HTTPRedirect.IsUnknown() {
		b := m.HTTPRedirect.ValueBool()
		rt.HTTPRedirect = &b
	}
	if !m.RedirectAliases.IsNull() && !m.RedirectAliases.IsUnknown() {
		b := m.RedirectAliases.ValueBool()
		rt.RedirectAliases = &b
	}
	if !m.HTTP2.IsNull() && !m.HTTP2.IsUnknown() {
		b := m.HTTP2.ValueBool()
		rt.HTTP2 = &b
	}
	return rt
}

func (r *WebDomainResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_web_domain"
}

func (r *WebDomainResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a web vhost (nginx-served domain) in apicp.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"domain": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Domain name, e.g. `example.com`. Changing this renames the vhost in place (apicp removes the old nginx config and reapplies under the new domain) rather than replacing the resource.",
			},
			"aliases": schema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
				MarkdownDescription: "Extra host names this vhost serves from the same document root, e.g. `www.example.com`. " +
					"Lower case; each name must be unique across all vhosts (as a domain or an alias) and must resolve to the node. " +
					"One `apicp_tls_certificate` covers the domain and every alias: adding an alias to a domain that already has a certificate " +
					"orders a new one for all the names (if that fails the apply fails and nothing changes); removing an alias orders nothing, " +
					"and the next automatic renewal leaves the name out.",
			},
			"node_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The apicp node this vhost is provisioned on. apicp's current single-node MVP always assigns its one configured node — this attribute is read-only, not settable, since the API does not yet honor a caller-supplied node selection.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"document_root": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Filesystem path apicp serves this domain from.",
			},
			"unix_user": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Per-domain Unix user apicp created for filesystem isolation.",
			},
			"status": schema.StringAttribute{
				Computed: true,
			},
			"tls_enabled": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Whether a TLS certificate is currently installed — managed via `apicp_tls_certificate`, not directly on this resource.",
			},
			"php_version": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "PHP-FPM version to serve this domain with: `5.6`, `7.2`, `7.4`, `8.0`, `8.1`, `8.2`, `8.3`, `8.4`, `8.5`, or `8.6` (whichever the server offers). Omit (or set to `\"\"`) for static content only, the default — apicp never installs a PHP version itself, a domain can only select one already provisioned on its node. Cannot be set together with `node_version`.",
			},
			"node_version": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Run a Node.js app for this domain instead of static files or PHP: `22` or `24`. apicp runs it as the domain's Unix user from `/home/<unix_user>/app` " +
					"(deploy it there over SSH, then touch `~/app/restart.txt`), listening on `127.0.0.1:app_port`, and nginx proxies to it. " +
					"Cannot be set together with `php_version`. Setting it back to `\"\"` (or removing it) stops and removes the app's service; its files stay.",
			},
			"app_entry": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The Node.js app's start file, relative to `~/app`. Omit for `dist/server/entry.mjs`, what Astro's Node adapter (and EmDash) builds.",
			},
			"app_port": schema.Int64Attribute{
				Computed:            true,
				MarkdownDescription: "The loopback port apicp gave the Node.js app (passed to it as `PORT`); 0 without `node_version`.",
			},
			"proxy_port": schema.Int64Attribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Make this a proxy site (apicp 0.9+): nginx passes every request except the certificate check to a service the server's administrator runs on `127.0.0.1:proxy_port` " +
					"(no upload size limit, streamed, 900 s timeouts). Admin tokens only. Cannot be set together with `php_version` or `node_version`. `0` (or removing it) makes it a plain site again.",
			},
			"http_redirect": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Proxy sites only (apicp 0.11.2+): `false` makes port 80 pass requests to the service too (with `X-Forwarded-Proto: http`) " +
					"instead of redirecting them to HTTPS, e.g. for a `curl example.com` style service; the service then handles plain HTTP itself " +
					"(and redirects browsers if it wants to). Admin tokens only. Left out: whatever the site has (`true`, redirect, unless changed elsewhere). " +
					"Removing `proxy_port` resets it to `true`. Sent only when set, so older apicp sees the same request as before.",
			},
			"redirect_aliases": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "apicp 0.15.0+: `true` makes every alias answer with a permanent redirect (301) to `https://<domain>` and the same path, " +
					"so the site has one address (`www.example.com` to `example.com`). Works once the site has a certificate; the certificate keeps " +
					"covering the aliases and their renewals keep working. No effect without `aliases`. Left out: whatever the site has " +
					"(`false`, the aliases serve the site, unless changed elsewhere). Sent only when set, so older apicp sees the same request as before.",
			},
			"http2": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "apicp 0.13.0+: `false` keeps the site's HTTPS on HTTP/1.1; `true` uses HTTP/2 where the server's nginx has it (1.25.1 or newer). " +
					"Left out: whatever the site has (`true` for an ordinary site, `false` for a proxy site, where big uploads are much faster over HTTP/1.1). " +
					"Changing `proxy_port` to or from 0 without setting it returns it to the new kind's default. Sent only when set, so older apicp sees the same request as before.",
			},
		},
	}
}

func (r *WebDomainResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("got %T", req.ProviderData))
		return
	}
	r.client = c
}

// aliasSet turns the API's alias list into the attribute value. An empty list stays null when the
// configuration left the attribute out, so a vhost without aliases does not show a perpetual diff.
func aliasSet(ctx context.Context, aliases []string, current types.Set) (types.Set, diag.Diagnostics) {
	if len(aliases) == 0 && (current.IsNull() || current.IsUnknown()) {
		return types.SetNull(types.StringType), nil
	}

	// never a nil slice: SetValueFrom turns that into a null set, but an empty list that was configured
	// must come back as an empty set or Terraform reports an inconsistent result after apply
	return types.SetValueFrom(ctx, types.StringType, append([]string{}, aliases...))
}

func aliasList(ctx context.Context, s types.Set) ([]string, diag.Diagnostics) {
	if s.IsNull() || s.IsUnknown() {
		return nil, nil
	}

	var out []string

	return out, s.ElementsAs(ctx, &out, false)
}

func (r *WebDomainResource) applyVhost(ctx context.Context, v *client.Vhost, m *WebDomainResourceModel) diag.Diagnostics {
	aliases, diags := aliasSet(ctx, v.Aliases, m.Aliases)
	m.Aliases = aliases
	m.ID = types.StringValue(v.ID)
	m.Domain = types.StringValue(v.Domain)
	m.NodeID = types.StringValue(v.NodeID)
	m.DocumentRoot = types.StringValue(v.DocumentRoot)
	m.UnixUser = types.StringValue(v.UnixUser)
	m.Status = types.StringValue(v.Status)
	m.TLSEnabled = types.BoolValue(v.TLSEnabled)
	m.PHPVersion = types.StringValue(v.PHPVersion)
	m.NodeVersion = types.StringValue(v.NodeVersion)
	m.AppEntry = types.StringValue(v.AppEntry)
	m.AppPort = types.Int64Value(int64(v.AppPort))
	m.ProxyPort = types.Int64Value(int64(v.ProxyPort))
	m.HTTPRedirect = types.BoolValue(v.HTTPRedirect == nil || *v.HTTPRedirect) // older apicp: always redirects
	m.HTTP2 = types.BoolValue(v.HTTP2 == nil || *v.HTTP2)                      // older apicp: HTTP/2 wherever nginx has it
	m.RedirectAliases = types.BoolValue(v.RedirectAliases)                     // older apicp: never

	return diags
}

func (r *WebDomainResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan WebDomainResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	aliases, diags := aliasList(ctx, plan.Aliases)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	v, err := r.client.CreateVhost(plan.Domain.ValueString(), aliases, plan.runtime())
	if err != nil {
		resp.Diagnostics.AddError("Error creating web domain", err.Error())
		return
	}
	resp.Diagnostics.Append(r.applyVhost(ctx, v, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *WebDomainResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state WebDomainResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	v, err := r.client.GetVhost(state.ID.ValueString())
	if errors.Is(err, client.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading web domain", err.Error())
		return
	}
	resp.Diagnostics.Append(r.applyVhost(ctx, v, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *WebDomainResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state WebDomainResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	aliases, diags := aliasList(ctx, plan.Aliases)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	v, err := r.client.PatchVhost(state.ID.ValueString(), plan.Domain.ValueString(), aliases, plan.runtime())
	if err != nil {
		resp.Diagnostics.AddError("Error updating web domain", err.Error())
		return
	}
	resp.Diagnostics.Append(r.applyVhost(ctx, v, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *WebDomainResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state WebDomainResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteVhost(state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Error deleting web domain", err.Error())
	}
}

func (r *WebDomainResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
