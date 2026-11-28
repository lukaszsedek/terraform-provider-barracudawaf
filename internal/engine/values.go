package engine

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// skipKeys are metadata keys that never carry configuration.
var skipKeys = map[string]bool{"object": true, "token": true}

// Flatten turns a GET response into a flat attribute map. The WAF wraps objects
// as {"data": {"<name>": {"<Group>": {"attr": value}, "attr": value}}}. Group and
// object levels are dissolved so attributes can be looked up by API name. The same
// key can appear in several groups (e.g. "status"), so precedence is deterministic:
// the shallowest occurrence wins; at equal depth the group that sorts first wins.
func Flatten(body map[string]any) map[string]any { return flatten(body, false) }

// FlattenSingleton is Flatten for settings sub-resources (e.g. /services/x/compression).
// Their GET also returns the whole parent object as direct keys (with the parent's own
// "status", "port", ...), while the sub-resource's attributes sit inside a group. There the
// deepest occurrence wins, so the group's "status" is not shadowed by the parent's.
func FlattenSingleton(body map[string]any) map[string]any { return flatten(body, true) }

func flatten(body map[string]any, deepWins bool) map[string]any {
	if body == nil {
		return map[string]any{}
	}
	if d, ok := body["data"].(map[string]any); ok {
		body = d
	}
	out := map[string]any{}
	depth := map[string]int{}
	flattenInto(out, depth, body, 0, deepWins)
	return out
}

func flattenInto(out map[string]any, depth map[string]int, m map[string]any, level int, deepWins bool) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	// leaves of this level first, so they win over nested groups
	for _, k := range keys {
		if _, nested := m[k].(map[string]any); nested || skipKeys[k] {
			continue
		}
		d, seen := depth[k]
		switch {
		case !seen, !deepWins && level < d, deepWins && level > d:
			out[k], depth[k] = m[k], level
		case !deepWins && isEmpty(out[k]) && !isEmpty(m[k]):
			// A parent that reports an empty value (e.g. a service's top-level "certificate")
			// must not hide the real value reported by a nested group ("SSL Security").
			out[k], depth[k] = m[k], level
		}
	}
	for _, k := range keys {
		if nested, ok := m[k].(map[string]any); ok {
			flattenInto(out, depth, nested, level+1, deepWins)
		}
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

func isEmpty(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return t == ""
	case []any:
		return len(t) == 0
	}
	return false
}
