package engine

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// skipKeys are metadata keys that never carry configuration.
var skipKeys = map[string]bool{"object": true, "token": true}

// Flatten turns a GET response into a flat attribute map. The WAF wraps objects
// as {"data": {"<name>": {"<Group>": {"attr": value}}}}; group and object levels
// are dissolved so that attributes can be looked up by their API name. Direct
// leaf keys win over keys found in nested groups.
func Flatten(body map[string]any) map[string]any {
	if body == nil {
		return map[string]any{}
	}
	if d, ok := body["data"].(map[string]any); ok {
		body = d
	}
	out := map[string]any{}
	flattenInto(out, body)
	return out
}

func flattenInto(out, m map[string]any) {
	for k, v := range m {
		if nested, ok := v.(map[string]any); ok {
			flattenInto(out, nested)
			_ = k
		}
	}
	for k, v := range m {
		if _, ok := v.(map[string]any); ok || skipKeys[k] {
			continue
		}
		out[k] = v
	}
}

// asString converts a JSON scalar to its string form.
func asString(v any) (string, bool) {
	switch t := v.(type) {
	case nil:
		return "", false
	case string:
		return t, true
	case bool:
		return strconv.FormatBool(t), true
	case float64:
		if t == math.Trunc(t) && math.Abs(t) < 1e15 {
			return strconv.FormatInt(int64(t), 10), true
		}
		return strconv.FormatFloat(t, 'f', -1, 64), true
	case []any:
		parts := make([]string, 0, len(t))
		for _, e := range t {
			if s, ok := asString(e); ok {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ","), true
	default:
		return fmt.Sprint(t), true
	}
}

// asInt converts a JSON scalar (number or numeric string) to int64.
func asInt(v any) (int64, bool) {
	s, ok := asString(v)
	if !ok {
		return 0, false
	}
	s = strings.TrimSpace(s)
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n, true
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && f == math.Trunc(f) {
		return int64(f), true
	}
	return 0, false
}

// asList converts an array (or a single scalar) to a list of strings.
func asList(v any) ([]string, bool) {
	switch t := v.(type) {
	case nil:
		return nil, false
	case []any:
		out := make([]string, 0, len(t))
		for _, e := range t {
			if s, ok := asString(e); ok {
				out = append(out, s)
			}
		}
		return out, true
	default:
		s, ok := asString(v)
		if !ok {
			return nil, false
		}
		if strings.TrimSpace(s) == "" {
			return []string{}, true
		}
		return []string{s}, true
	}
}

// equalNorm compares strings the way the WAF does (case and surrounding whitespace insensitive).
func equalNorm(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}
