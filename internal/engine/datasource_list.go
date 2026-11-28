package engine

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/lukaszsedek/terraform-provider-barracudawaf/internal/client"
)

// ListDataSource lists the names of all objects of a collection ("<type>_list").
type ListDataSource struct {
	spec Spec
	c    *client.Client
}

// NewListDataSource returns a constructor for the list data source of a collection spec.
func NewListDataSource(spec Spec) func() datasource.DataSource {
	return func() datasource.DataSource { return &ListDataSource{spec: spec} }
}

var (
	_ datasource.DataSource              = (*ListDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*ListDataSource)(nil)
)

func (d *ListDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = d.spec.TypeName + "_list"
}

func (d *ListDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *ListDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	title := strings.ReplaceAll(strings.TrimPrefix(d.spec.TypeName, "barracudawaf_"), "_", " ")
	desc := fmt.Sprintf("Lists the names of all existing Barracuda WAF %s objects (`%s`). Use it with `for_each` and the matching data source.", title, d.spec.CollectionPath)
	attrs := map[string]schema.Attribute{
		"id":    schema.StringAttribute{Computed: true, Description: "Identifier: the parent names joined by '/' (or `list`)."},
		"names": schema.ListAttribute{ElementType: types.StringType, Computed: true, Description: "Names of the objects, sorted."},
	}
	for _, p := range d.spec.Parents {
		attrs[p.TF] = schema.StringAttribute{Required: true, Description: fmt.Sprintf("Name of the parent object (`%s` in the API path).", p.API)}
	}
	resp.Schema = schema.Schema{Description: desc, MarkdownDescription: desc, Attributes: attrs}
}

func (d *ListDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	vals := map[string]string{}
	var parts []string
	for _, p := range d.spec.Parents {
		var v types.String
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(p.TF), &v)...)
		vals[p.TF] = v.ValueString()
		parts = append(parts, v.ValueString())
	}
	if resp.Diagnostics.HasError() {
		return
	}
	raw, err := d.c.Do(ctx, http.MethodGet, Path(d.spec.CollectionPath, vals), nil)
	if err != nil {
		resp.Diagnostics.AddError("Error listing "+d.spec.TypeName, err.Error())
		return
	}
	names := ListNames(raw)
	id := "list"
	if len(parts) > 0 {
		id = strings.Join(parts, "/")
	}
	lv, diags := types.ListValueFrom(ctx, types.StringType, names)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("names"), lv)...)
	for _, p := range d.spec.Parents {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(p.TF), vals[p.TF])...)
	}
}

// ListNames extracts object names from a collection GET response. The WAF returns
// {"data": {"<name>": {...}, ...}}; a list of objects with a "name" is accepted too.
func ListNames(body map[string]any) []string {
	names := []string{}
	switch data := body["data"].(type) {
	case map[string]any:
		for k := range data {
			if !skipKeys[k] {
				names = append(names, k)
			}
		}
	case []any:
		for _, it := range data {
			if m, ok := it.(map[string]any); ok {
				if n, ok := asString(m["name"]); ok {
					names = append(names, n)
				}
			}
		}
	}
	sort.Strings(names)
	return names
}
