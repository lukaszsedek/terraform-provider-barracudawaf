package engine

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestReconcile(t *testing.T) {
	r := &Resource{}
	ctx := context.Background()
	var d diag.Diagnostics
	str := Attr{Kind: KindString}
	num := Attr{Kind: KindInt}
	lst := Attr{Kind: KindList}

	cases := []struct {
		name string
		a    Attr
		old  attr.Value
		api  any
		want attr.Value
	}{
		{"keeps user casing when WAF normalizes", str, types.StringValue("yes"), "Yes", types.StringValue("yes")},
		{"API wins on real drift", str, types.StringValue("Yes"), "No", types.StringValue("No")},
		{"import takes API value", str, types.StringNull(), "x", types.StringValue("x")},
		{"write-only secret keeps prior", str, types.StringValue("s3cret"), nil, types.StringValue("s3cret")},
		{"missing + unknown -> null", str, types.StringUnknown(), nil, types.StringNull()},
		{"int from string", num, types.Int64Null(), "8080", types.Int64Value(8080)},
		{"int from number", num, types.Int64Value(1), float64(2), types.Int64Value(2)},
		{"int missing keeps prior", num, types.Int64Value(7), nil, types.Int64Value(7)},
		{"list normalized equal keeps prior", lst, types.ListValueMust(types.StringType, []attr.Value{types.StringValue("A.com")}), []any{"a.com"}, types.ListValueMust(types.StringType, []attr.Value{types.StringValue("A.com")})},
		{"list drift", lst, types.ListValueMust(types.StringType, []attr.Value{types.StringValue("a")}), []any{"a", "b"}, types.ListValueMust(types.StringType, []attr.Value{types.StringValue("a"), types.StringValue("b")})},
		{"list from scalar on import", lst, types.ListNull(types.StringType), "only", types.ListValueMust(types.StringType, []attr.Value{types.StringValue("only")})},
	}
	for _, c := range cases {
		got := r.reconcile(ctx, c.a, c.old, c.api, &d)
		if !got.Equal(c.want) {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
	if d.HasError() {
		t.Fatal(d)
	}
}
