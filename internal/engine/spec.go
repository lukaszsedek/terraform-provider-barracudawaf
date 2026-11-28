// Package engine implements a generic Terraform resource driven by definitions
// generated from the Barracuda WAF REST API specification (see tools/specgen).
package engine

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

// Kinds of resources and attributes.
const (
	KindCollection = "collection"
	KindSingleton  = "singleton"

	KindString = "string"
	KindInt    = "int"
	KindList   = "list"
)

// Param is a path parameter of a parent object.
type Param struct {
	API string `json:"api"`
	TF  string `json:"tf"`
}

// Attr describes one attribute of an object body.
type Attr struct {
	API         string `json:"api"`
	TF          string `json:"tf"`
	Kind        string `json:"kind"`
	Description string `json:"description"`
	Required    bool   `json:"required,omitempty"`
	Sensitive   bool   `json:"sensitive,omitempty"`
	// WriteOnly attributes are accepted on create but not reported faithfully by the device;
	// the configured value is kept in state.
	WriteOnly bool `json:"write_only,omitempty"`
	// Twin adds a Terraform write-only attribute "<name>_wo" that supplies the same value on create
	// without it ever being stored in plan or state (Terraform 1.11+).
	Twin bool `json:"wo_twin,omitempty"`
	// UpdateVia is a sub-path of the object (for example "/ssl-security") that must receive the PUT
	// for this attribute, because the device rejects it on PUT of the object itself.
	UpdateVia string   `json:"update_via,omitempty"`
	Create    bool     `json:"create,omitempty"` // accepted by POST
	Update    bool     `json:"update,omitempty"` // accepted by PUT
	Example   string   `json:"example,omitempty"`
	Enum      []string `json:"enum,omitempty"` // values listed by the spec (informational; not enforced)
}

// Spec fully describes one Terraform resource.
type Spec struct {
	TypeName       string  `json:"type_name"`
	Kind           string  `json:"kind"`
	CollectionPath string  `json:"collection_path"` // e.g. /services/{service_name}/servers
	ItemPath       string  `json:"item_path"`       // e.g. /services/{service_name}/servers/{name}
	Parents        []Param `json:"parents,omitempty"`
	NameAttr       string  `json:"name_attr,omitempty"` // TF attribute whose value is the last path segment (collections)
	Attrs          []Attr  `json:"attrs"`
}

//go:embed resources.json
var resourcesJSON []byte

// LoadSpecs returns the embedded resource definitions.
func LoadSpecs() ([]Spec, error) {
	var s []Spec
	if err := json.Unmarshal(resourcesJSON, &s); err != nil {
		return nil, fmt.Errorf("decoding embedded resources.json: %w", err)
	}
	return s, nil
}

// Path expands a path template using values (TF attribute name -> value).
func Path(tmpl string, values map[string]string) string {
	for k, v := range values {
		tmpl = strings.ReplaceAll(tmpl, "{"+k+"}", v)
	}
	return tmpl
}
