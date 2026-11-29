// Package provider wires the Barracuda WAF provider: configuration and the
// generated resources from internal/engine.
package provider

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/lukaszsedek/terraform-provider-barracudawaf/internal/client"
	"github.com/lukaszsedek/terraform-provider-barracudawaf/internal/engine"
)

var _ provider.Provider = (*wafProvider)(nil)

type wafProvider struct{ version string }

// New returns a provider factory.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &wafProvider{version: version} }
}

type model struct {
	Scheme     types.String `tfsdk:"scheme"`
	Host       types.String `tfsdk:"host"`
	Port       types.Int64  `tfsdk:"port"`
	Username   types.String `tfsdk:"username"`
	Password   types.String `tfsdk:"password"`
	Insecure   types.Bool   `tfsdk:"insecure"`
	CACert     types.String `tfsdk:"ca_cert"`
	APIVersion types.String `tfsdk:"api_version"`
	Timeout    types.Int64  `tfsdk:"timeout"`
}

func (p *wafProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "barracudawaf"
	resp.Version = p.version
}

func (p *wafProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manage Barracuda Web Application Firewall (REST API v3.x) configuration. " +
			"Every argument can also be set through the matching `BARRACUDAWAF_*` environment variable.",
		Attributes: map[string]schema.Attribute{
			"host":        schema.StringAttribute{Optional: true, Description: "WAF management IP or hostname. Env: `BARRACUDAWAF_HOST`."},
			"port":        schema.Int64Attribute{Optional: true, Description: "REST API port. Defaults to 8443 (https) or 8000 (http). Env: `BARRACUDAWAF_PORT`."},
			"scheme":      schema.StringAttribute{Optional: true, Description: "`https` (default) or `http`. Env: `BARRACUDAWAF_SCHEME`."},
			"username":    schema.StringAttribute{Optional: true, Description: "Administrator or role-based admin user. Env: `BARRACUDAWAF_USERNAME`."},
			"password":    schema.StringAttribute{Optional: true, Sensitive: true, Description: "Password of the user. Env: `BARRACUDAWAF_PASSWORD`."},
			"insecure":    schema.BoolAttribute{Optional: true, Description: "Skip TLS certificate verification (needed for the default self-signed management certificate). Prefer `ca_cert`. Env: `BARRACUDAWAF_INSECURE`."},
			"ca_cert":     schema.StringAttribute{Optional: true, Description: "PEM CA certificate(s) trusted in addition to the system roots. Env: `BARRACUDAWAF_CA_CERT`."},
			"timeout":     schema.Int64Attribute{Optional: true, Description: "Seconds to wait for each API response. Defaults to 180: changes to network settings (for example the LAN IP) can take longer than a minute to be applied. Env: `BARRACUDAWAF_TIMEOUT`."},
			"api_version": schema.StringAttribute{Optional: true, Description: "REST API version path segment. Defaults to `v3.2`. Env: `BARRACUDAWAF_API_VERSION`."},
		},
	}
}

func str(v types.String, env string) string {
	if !v.IsNull() && !v.IsUnknown() {
		return v.ValueString()
	}
	return os.Getenv(env)
}

func (p *wafProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var m model
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	cfg := client.Config{
		Scheme:     str(m.Scheme, "BARRACUDAWAF_SCHEME"),
		Host:       str(m.Host, "BARRACUDAWAF_HOST"),
		Username:   str(m.Username, "BARRACUDAWAF_USERNAME"),
		Password:   str(m.Password, "BARRACUDAWAF_PASSWORD"),
		CACertPEM:  str(m.CACert, "BARRACUDAWAF_CA_CERT"),
		APIVersion: str(m.APIVersion, "BARRACUDAWAF_API_VERSION"),
	}
	switch {
	case !m.Port.IsNull() && !m.Port.IsUnknown():
		cfg.Port = int(m.Port.ValueInt64())
	case os.Getenv("BARRACUDAWAF_PORT") != "":
		n, err := strconv.Atoi(os.Getenv("BARRACUDAWAF_PORT"))
		if err != nil {
			resp.Diagnostics.AddError("Invalid BARRACUDAWAF_PORT", err.Error())
			return
		}
		cfg.Port = n
	}
	switch {
	case !m.Insecure.IsNull() && !m.Insecure.IsUnknown():
		cfg.Insecure = m.Insecure.ValueBool()
	case os.Getenv("BARRACUDAWAF_INSECURE") != "":
		b, err := strconv.ParseBool(os.Getenv("BARRACUDAWAF_INSECURE"))
		if err != nil {
			resp.Diagnostics.AddError("Invalid BARRACUDAWAF_INSECURE", err.Error())
			return
		}
		cfg.Insecure = b
	}
	switch {
	case !m.Timeout.IsNull() && !m.Timeout.IsUnknown():
		cfg.Timeout = time.Duration(m.Timeout.ValueInt64()) * time.Second
	case os.Getenv("BARRACUDAWAF_TIMEOUT") != "":
		n, err := strconv.Atoi(os.Getenv("BARRACUDAWAF_TIMEOUT"))
		if err != nil || n <= 0 {
			resp.Diagnostics.AddError("Invalid BARRACUDAWAF_TIMEOUT", "expected a positive number of seconds")
			return
		}
		cfg.Timeout = time.Duration(n) * time.Second
	}
	c, err := client.New(cfg)
	if err != nil {
		resp.Diagnostics.AddError("Invalid provider configuration",
			fmt.Sprintf("%s. Set host, username and password in the provider block or BARRACUDAWAF_* environment variables.", err))
		return
	}
	resp.ResourceData = c
	resp.DataSourceData = c
}

func (p *wafProvider) Resources(_ context.Context) []func() resource.Resource {
	specs, err := engine.LoadSpecs()
	if err != nil {
		panic(err) // embedded data is validated by tests; cannot happen in a released binary
	}
	out := make([]func() resource.Resource, 0, len(specs))
	for _, s := range specs {
		out = append(out, engine.NewResource(s))
	}
	return out
}

func (p *wafProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	specs, err := engine.LoadSpecs()
	if err != nil {
		panic(err) // embedded data is validated by tests
	}
	out := make([]func() datasource.DataSource, 0, len(specs))
	for _, s := range specs {
		out = append(out, engine.NewDataSource(s))
		if s.Kind == engine.KindCollection {
			out = append(out, engine.NewListDataSource(s))
		}
	}
	return out
}
