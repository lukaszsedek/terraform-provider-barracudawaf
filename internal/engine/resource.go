package engine

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/lukaszsedek/terraform-provider-barracudawaf/internal/client"
)

// Resource is a generic Terraform resource driven by a Spec.
type Resource struct {
	spec Spec
	c    *client.Client
}

// NewResource returns a constructor for the resource described by spec.
func NewResource(spec Spec) func() resource.Resource {
	return func() resource.Resource { return &Resource{spec: spec} }
}

var (
	_ resource.Resource                = (*Resource)(nil)
	_ resource.ResourceWithConfigure   = (*Resource)(nil)
	_ resource.ResourceWithImportState = (*Resource)(nil)
)

func (r *Resource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = r.spec.TypeName
}

func (r *Resource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("expected *client.Client, got %T", req.ProviderData))
		return
	}
	r.c = c
}

func (r *Resource) isCollection() bool { return r.spec.Kind == KindCollection }

// replaces reports whether changing the attribute requires recreating the object.
func (r *Resource) replaces(a Attr) bool { return r.isCollection() && !a.Update }

func (r *Resource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := map[string]schema.Attribute{
		"id": schema.StringAttribute{
			Computed:      true,
			Description:   "Identifier: the path parameters joined by '/'.",
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
	}
	for _, p := range r.spec.Parents {
		attrs[p.TF] = schema.StringAttribute{
			Required:      true,
			Description:   fmt.Sprintf("Name of the parent object (`%s` in the API path). Changing it recreates the resource.", p.API),
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
		}
	}
	for _, a := range r.spec.Attrs {
		desc := a.Description
		if r.replaces(a) && !a.Required {
			desc += " Changing this recreates the resource."
		}
		isName := r.isCollection() && a.TF == r.spec.NameAttr
		switch a.Kind {
		case KindInt:
			s := schema.Int64Attribute{Description: desc, Sensitive: a.Sensitive}
			if a.Required || isName {
				s.Required = true
			} else {
				s.Optional, s.Computed = true, true
			}
			s.PlanModifiers = []planmodifier.Int64{}
			if r.replaces(a) {
				s.PlanModifiers = append(s.PlanModifiers, int64planmodifier.RequiresReplaceIfConfigured())
			} else if !s.Required {
				s.PlanModifiers = append(s.PlanModifiers, int64planmodifier.UseStateForUnknown())
			}
			attrs[a.TF] = s
		case KindList:
			s := schema.ListAttribute{ElementType: types.StringType, Description: desc, Sensitive: a.Sensitive}
			if a.Required {
				s.Required = true
			} else {
				s.Optional, s.Computed = true, true
				if !r.replaces(a) {
					s.PlanModifiers = append(s.PlanModifiers, listplanmodifier.UseStateForUnknown())
				}
			}
			if r.replaces(a) {
				s.PlanModifiers = append(s.PlanModifiers, listplanmodifier.RequiresReplaceIfConfigured())
			}
			attrs[a.TF] = s
		default:
			s := schema.StringAttribute{Description: desc, Sensitive: a.Sensitive}
			if a.Required || isName {
				s.Required = true
			} else {
				s.Optional, s.Computed = true, true
				if !r.replaces(a) {
					s.PlanModifiers = append(s.PlanModifiers, stringplanmodifier.UseStateForUnknown())
				}
			}
			if r.replaces(a) {
				s.PlanModifiers = append(s.PlanModifiers, stringplanmodifier.RequiresReplaceIfConfigured())
			}
			attrs[a.TF] = s
		}
	}
	twins := false
	for _, a := range r.spec.Attrs {
		if a.Twin {
			twins = true
			attrs[a.TF+"_wo"] = schema.StringAttribute{
				WriteOnly: true, Optional: true, Sensitive: true,
				Description: "Write-only alternative to `" + a.TF + "` (Terraform 1.11+): the value is sent to the device on create " +
					"but never stored in the plan or state. Set at most one of the two. Change `secrets_version` to force re-creation with a new value.",
			}
		}
	}
	if twins {
		attrs["secrets_version"] = schema.StringAttribute{
			Optional:      true,
			Description:   "Arbitrary string; changing it recreates the resource. Use it to rotate values supplied through the write-only `*_wo` attributes.",
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
		}
	}
	resp.Schema = schema.Schema{
		Description:         r.describe(),
		MarkdownDescription: r.describe(),
		Attributes:          attrs,
	}
}

func (r *Resource) describe() string {
	title := strings.ReplaceAll(strings.TrimPrefix(r.spec.TypeName, "barracudawaf_"), "_", " ")
	if r.isCollection() {
		return fmt.Sprintf("Manages a Barracuda WAF %s object (`%s`).", title, r.spec.CollectionPath)
	}
	return fmt.Sprintf("Manages the Barracuda WAF %s settings (`%s`). This is a singleton: the settings always exist on the device, "+
		"so creating the resource adopts and updates them and destroying it only removes it from Terraform state (the device keeps its current settings).",
		title, r.spec.ItemPath)
}

// ---- plan/state access ----------------------------------------------------

type getter interface {
	GetAttribute(ctx context.Context, p path.Path, target interface{}) diag.Diagnostics
}

type setter interface {
	SetAttribute(ctx context.Context, p path.Path, val interface{}) diag.Diagnostics
}

// readStr reads a string attribute; ok is false when null or unknown.
func readStr(ctx context.Context, g getter, name string, d *diag.Diagnostics) (string, bool) {
	var v types.String
	d.Append(g.GetAttribute(ctx, path.Root(name), &v)...)
	return v.ValueString(), !v.IsNull() && !v.IsUnknown()
}

// readPrior returns the attribute value held by g as a framework value.
func (r *Resource) readPrior(ctx context.Context, g getter, a Attr, d *diag.Diagnostics) attr.Value {
	switch a.Kind {
	case KindInt:
		var v types.Int64
		d.Append(g.GetAttribute(ctx, path.Root(a.TF), &v)...)
		return v
	case KindList:
		var v types.List
		d.Append(g.GetAttribute(ctx, path.Root(a.TF), &v)...)
		return v
	default:
		var v types.String
		d.Append(g.GetAttribute(ctx, path.Root(a.TF), &v)...)
		return v
	}
}

// ids extracts the path parameter values (parents and name) from g.
func (r *Resource) ids(ctx context.Context, g getter, d *diag.Diagnostics) (map[string]string, []string) {
	vals := map[string]string{}
	var parts []string
	for _, p := range r.spec.Parents {
		v, _ := readStr(ctx, g, p.TF, d)
		vals[p.TF] = v
		parts = append(parts, v)
	}
	if r.isCollection() {
		v, _ := readStr(ctx, g, r.spec.NameAttr, d)
		vals["name"] = v
		parts = append(parts, v)
	}
	return vals, parts
}

func (r *Resource) idString(parts []string) string {
	if len(parts) == 0 {
		return "singleton"
	}
	return strings.Join(parts, "/")
}

// body builds the request body from the values held by g. pred selects which
// attributes the operation accepts.
//
// Only attributes the user configured are sent (cfg), never values the WAF computed:
// echoing computed values back makes the WAF reject requests (e.g. empty hostname).
func (r *Resource) body(ctx context.Context, g, cfg getter, d *diag.Diagnostics, pred func(Attr) bool) map[string]any {
	body := map[string]any{}
	for _, a := range r.spec.Attrs {
		if !pred(a) {
			continue
		}
		if cfg != nil && r.readPrior(ctx, cfg, a, d).IsNull() {
			continue
		}
		switch v := r.readPrior(ctx, g, a, d).(type) {
		case types.Int64:
			if !v.IsNull() && !v.IsUnknown() {
				body[a.API] = fmt.Sprint(v.ValueInt64())
			}
		case types.List:
			if !v.IsNull() && !v.IsUnknown() {
				var l []string
				d.Append(v.ElementsAs(ctx, &l, false)...)
				if l == nil {
					l = []string{}
				}
				body[a.API] = l
			}
		case types.String:
			if !v.IsNull() && !v.IsUnknown() {
				body[a.API] = v.ValueString()
			}
		}
	}
	return body
}

func (r *Resource) hasTwins() bool {
	for _, a := range r.spec.Attrs {
		if a.Twin {
			return true
		}
	}
	return false
}

// applyTwins copies the values of write-only "<name>_wo" attributes from the configuration into body.
func (r *Resource) applyTwins(ctx context.Context, cfg getter, body map[string]any, d *diag.Diagnostics) {
	for _, a := range r.spec.Attrs {
		if !a.Twin {
			continue
		}
		var v types.String
		d.Append(cfg.GetAttribute(ctx, path.Root(a.TF+"_wo"), &v)...)
		if v.IsNull() || v.IsUnknown() {
			continue
		}
		if _, both := body[a.API]; both {
			d.AddAttributeError(path.Root(a.TF+"_wo"), "Conflicting values", fmt.Sprintf("Set only one of %q and %q.", a.TF, a.TF+"_wo"))
			continue
		}
		body[a.API] = v.ValueString()
	}
}

// ---- CRUD -----------------------------------------------------------------

// resend repairs a WAF quirk: some settings are reset by another field of the same request
// (for example enable-hsts after the SSL/TLS preset changes) and only stick when sent again.
// It reads the object back and sends once more the plain values the WAF did not keep. Anything
// still different afterwards is reported by the normal read-back check.
func (r *Resource) resend(ctx context.Context, vals map[string]string, sent map[string]any, d *diag.Diagnostics) {
	raw, err := r.c.Do(ctx, http.MethodGet, Path(r.spec.ItemPath, vals), nil)
	if err != nil {
		return // refresh reports read errors
	}
	api := Flatten(raw)
	if !r.isCollection() {
		api = FlattenSingleton(raw)
	}
	again := map[string]any{}
	for _, a := range r.spec.Attrs {
		want, ok := sent[a.API].(string)
		if !ok || a.Kind == KindList || a.WriteOnly || a.Sensitive || a.UpdateVia != "" {
			continue
		}
		if got, ok := asString(api[a.API]); ok && !equalNorm(want, got) {
			again[a.API] = want
		}
	}
	if len(again) == 0 {
		return
	}
	if _, err := r.c.Do(ctx, http.MethodPut, Path(r.spec.ItemPath, vals), again); err != nil {
		d.AddError("Error re-applying "+r.spec.TypeName, err.Error())
	}
}

func (r *Resource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	vals, parts := r.ids(ctx, req.Plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.isCollection() {
		body := r.body(ctx, req.Plan, req.Config, &resp.Diagnostics, func(a Attr) bool { return a.Create })
		r.applyTwins(ctx, req.Config, body, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
		if _, err := r.c.Do(ctx, http.MethodPost, Path(r.spec.CollectionPath, vals), body); err != nil {
			resp.Diagnostics.AddError("Error creating "+r.spec.TypeName, err.Error())
			return
		}
		// Attributes accepted only by PUT are applied in a second step.
		if upd := r.body(ctx, req.Plan, req.Config, &resp.Diagnostics, func(a Attr) bool { return a.Update && !a.Create }); len(upd) > 0 {
			if _, err := r.c.Do(ctx, http.MethodPut, Path(r.spec.ItemPath, vals), upd); err != nil {
				resp.Diagnostics.AddError("Error configuring new "+r.spec.TypeName, err.Error())
				return
			}
		}
	} else {
		body := r.body(ctx, req.Plan, req.Config, &resp.Diagnostics, func(a Attr) bool { return a.Update })
		if _, err := r.c.Do(ctx, http.MethodPut, Path(r.spec.ItemPath, vals), body); err != nil {
			resp.Diagnostics.AddError("Error updating "+r.spec.TypeName, err.Error())
			return
		}
		r.resend(ctx, vals, body, &resp.Diagnostics)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), r.idString(parts))...)
	r.refresh(ctx, req.Plan, &resp.State, vals, &resp.Diagnostics, false)
}

func (r *Resource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	vals, _ := r.ids(ctx, req.State, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if gone := r.refresh(ctx, req.State, &resp.State, vals, &resp.Diagnostics, true); gone {
		resp.State.RemoveResource(ctx)
	}
}

func (r *Resource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	vals, _ := r.ids(ctx, req.Plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	body := r.body(ctx, req.Plan, req.Config, &resp.Diagnostics, func(a Attr) bool { return a.Update && a.UpdateVia == "" })
	via := map[string]bool{}
	for _, a := range r.spec.Attrs {
		if a.Update && a.UpdateVia != "" {
			via[a.UpdateVia] = true
		}
	}
	if len(body) > 0 || len(via) == 0 {
		if _, err := r.c.Do(ctx, http.MethodPut, Path(r.spec.ItemPath, vals), body); err != nil {
			resp.Diagnostics.AddError("Error updating "+r.spec.TypeName, err.Error())
			return
		}
		r.resend(ctx, vals, body, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	for sub := range via {
		sb := r.body(ctx, req.Plan, req.Config, &resp.Diagnostics, func(a Attr) bool { return a.Update && a.UpdateVia == sub })
		if len(sb) == 0 {
			continue
		}
		if _, err := r.c.Do(ctx, http.MethodPut, Path(r.spec.ItemPath, vals)+sub, sb); err != nil {
			resp.Diagnostics.AddError("Error updating "+r.spec.TypeName+" ("+sub+")", err.Error())
			return
		}
	}
	// Carry the id over, then re-read.
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
	r.refresh(ctx, req.Plan, &resp.State, vals, &resp.Diagnostics, false)
}

func (r *Resource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if !r.isCollection() {
		return // singleton settings cannot be deleted; they are only dropped from state
	}
	vals, _ := r.ids(ctx, req.State, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if _, err := r.c.Do(ctx, http.MethodDelete, Path(r.spec.ItemPath, vals), nil); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting "+r.spec.TypeName, err.Error())
	}
}

func (r *Resource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	want := len(r.spec.Parents)
	if r.isCollection() {
		want++
	}
	var parts []string
	if want > 0 {
		parts = strings.Split(req.ID, "/")
	}
	if len(parts) != want {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("expected %d value(s) separated by '/' (%s), got %q",
			want, r.importHint(), req.ID))
		return
	}
	i := 0
	for _, p := range r.spec.Parents {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(p.TF), parts[i])...)
		i++
	}
	if r.isCollection() {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(r.spec.NameAttr), parts[i])...)
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), r.idString(parts))...)
}

func (r *Resource) importHint() string {
	var h []string
	for _, p := range r.spec.Parents {
		h = append(h, p.TF)
	}
	if r.isCollection() {
		h = append(h, r.spec.NameAttr)
	}
	if len(h) == 0 {
		return "this singleton has no identifier"
	}
	return strings.Join(h, "/")
}

// refresh GETs the object and writes every attribute to state. prior supplies the
// previous (state) or planned values used to keep user formatting and write-only
// values. It returns true when the object no longer exists.
func (r *Resource) refresh(ctx context.Context, prior getter, st setter, vals map[string]string, d *diag.Diagnostics, isRead bool) bool {
	raw, err := r.c.Do(ctx, http.MethodGet, Path(r.spec.ItemPath, vals), nil)
	if err != nil {
		if client.IsNotFound(err) {
			if isRead {
				return true
			}
			d.AddError("Object not found after write", err.Error())
			return false
		}
		d.AddError("Error reading "+r.spec.TypeName, err.Error())
		return false
	}
	api := Flatten(raw)
	if !r.isCollection() {
		api = FlattenSingleton(raw)
	}
	for _, p := range r.spec.Parents {
		d.Append(st.SetAttribute(ctx, path.Root(p.TF), vals[p.TF])...)
	}
	if r.hasTwins() {
		sv, _ := readStr(ctx, prior, "secrets_version", d)
		if sv != "" {
			d.Append(st.SetAttribute(ctx, path.Root("secrets_version"), sv)...)
		} else {
			d.Append(st.SetAttribute(ctx, path.Root("secrets_version"), types.StringNull())...)
		}
	}
	for _, a := range r.spec.Attrs {
		old := r.readPrior(ctx, prior, a, d)
		d.Append(st.SetAttribute(ctx, path.Root(a.TF), r.reconcile(ctx, a, old, api[a.API], d))...)
	}
	return false
}

// reconcile merges the prior value with the API value: the API wins, except that
// semantically equal values keep the prior spelling, and attributes the API does
// not return (write-only secrets) keep the prior value.
func (r *Resource) reconcile(ctx context.Context, a Attr, old attr.Value, api any, d *diag.Diagnostics) attr.Value {
	known := !old.IsNull() && !old.IsUnknown()
	if a.WriteOnly && known {
		return old
	}
	switch a.Kind {
	case KindInt:
		o := old.(types.Int64)
		if n, ok := asInt(api); ok {
			return types.Int64Value(n)
		}
		if known {
			return o
		}
		return types.Int64Null()
	case KindList:
		o := old.(types.List)
		l, ok := asList(api)
		if !ok {
			if known {
				return o
			}
			return types.ListNull(types.StringType)
		}
		if known {
			var ol []string
			d.Append(o.ElementsAs(ctx, &ol, false)...)
			if len(ol) == len(l) {
				same := true
				for i := range l {
					same = same && equalNorm(ol[i], l[i])
				}
				if same {
					return o
				}
			}
		}
		v, diags := types.ListValueFrom(ctx, types.StringType, l)
		d.Append(diags...)
		return v
	default:
		o := old.(types.String)
		s, ok := asString(api)
		if !ok {
			if known {
				return o
			}
			return types.StringNull()
		}
		if known && equalNorm(o.ValueString(), s) {
			return o
		}
		return types.StringValue(s)
	}
}
