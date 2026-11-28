package engine

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/lukaszsedek/terraform-provider-barracudawaf/internal/client"
)

// DataSource is a generic read-only data source driven by a Spec. It has the same type
// name as the resource: parents and (for collections) the name are required inputs and
// every other attribute is computed from the device.
type DataSource struct {
	spec Spec
	c    *client.Client
}

// NewDataSource returns a constructor for the data source described by spec.
func NewDataSource(spec Spec) func() datasource.DataSource {
	return func() datasource.DataSource { return &DataSource{spec: spec} }
}

var (
	_ datasource.DataSource              = (*DataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*DataSource)(nil)
)

func (d *DataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = d.spec.TypeName
}

func (d *DataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("expected *client.Client, got %T", req.ProviderData))
		return
	}
	d.c = c
}

func (d *DataSource) isCollection() bool { return d.spec.Kind == KindCollection }

func (d *DataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := map[string]schema.Attribute{
		"id": schema.StringAttribute{Computed: true, Description: "Identifier: the path parameters joined by '/'."},
	}
	for _, p := range d.spec.Parents {
		attrs[p.TF] = schema.StringAttribute{Required: true, Description: fmt.Sprintf("Name of the parent object (`%s` in the API path).", p.API)}
	}
	for _, a := range d.spec.Attrs {
		isName := d.isCollection() && a.TF == d.spec.NameAttr
		switch a.Kind {
		case KindInt:
			attrs[a.TF] = schema.Int64Attribute{Description: a.Description, Sensitive: a.Sensitive, Computed: !isName, Required: isName}
		case KindList:
			attrs[a.TF] = schema.ListAttribute{ElementType: types.StringType, Description: a.Description, Sensitive: a.Sensitive, Computed: !isName, Required: isName}
		default:
			attrs[a.TF] = schema.StringAttribute{Description: a.Description, Sensitive: a.Sensitive, Computed: !isName, Required: isName}
		}
	}
	title := strings.ReplaceAll(strings.TrimPrefix(d.spec.TypeName, "barracudawaf_"), "_", " ")
	desc := fmt.Sprintf("Reads the Barracuda WAF %s settings (`%s`) from the device.", title, d.spec.ItemPath)
	if d.isCollection() {
		desc = fmt.Sprintf("Reads an existing Barracuda WAF %s object (`%s`) by name.", title, d.spec.ItemPath)
	}
	resp.Schema = schema.Schema{Description: desc, MarkdownDescription: desc, Attributes: attrs}
}

func (d *DataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	vals := map[string]string{}
	var parts []string
	read := func(name string) string {
		var v types.String
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(name), &v)...)
		return v.ValueString()
	}
	for _, p := range d.spec.Parents {
		vals[p.TF] = read(p.TF)
		parts = append(parts, vals[p.TF])
	}
	if d.isCollection() {
		vals["name"] = read(d.spec.NameAttr)
		parts = append(parts, vals["name"])
	}
	if resp.Diagnostics.HasError() {
		return
	}
	raw, err := d.c.Do(ctx, http.MethodGet, Path(d.spec.ItemPath, vals), nil)
	if err != nil {
		resp.Diagnostics.AddError("Error reading "+d.spec.TypeName, err.Error())
		return
	}
	api := Flatten(raw)
	if !d.isCollection() {
		api = FlattenSingleton(raw)
	}
	id := "singleton"
	if len(parts) > 0 {
		id = strings.Join(parts, "/")
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
	for _, p := range d.spec.Parents {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(p.TF), vals[p.TF])...)
	}
	for _, a := range d.spec.Attrs {
		if d.isCollection() && a.TF == d.spec.NameAttr {
			resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(a.TF), vals["name"])...)
			continue
		}
		switch a.Kind {
		case KindInt:
			v := types.Int64Null()
			if n, ok := asInt(api[a.API]); ok {
				v = types.Int64Value(n)
			}
			resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(a.TF), v)...)
		case KindList:
			v := types.ListNull(types.StringType)
			if l, ok := asList(api[a.API]); ok {
				lv, diags := types.ListValueFrom(ctx, types.StringType, l)
				resp.Diagnostics.Append(diags...)
				v = lv
			}
			resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(a.TF), v)...)
		default:
			v := types.StringNull()
			if s, ok := asString(api[a.API]); ok {
				v = types.StringValue(s)
			}
			resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(a.TF), v)...)
		}
	}
}
