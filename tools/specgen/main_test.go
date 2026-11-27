package main

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/lukaszsedek/terraform-provider-barracudawaf/internal/engine"
)

func load(t *testing.T, f string) *swagger {
	t.Helper()
	b, err := os.ReadFile("testdata/" + f)
	if err != nil {
		t.Fatal(err)
	}
	var sw swagger
	if err := json.Unmarshal(b, &sw); err != nil {
		t.Fatal(err)
	}
	return &sw
}

func TestClassifyCollection(t *testing.T) {
	ov := &overrides{}
	s, why := classify("barracudawaf_thing", load(t, "Thing.json"), ov)
	if s == nil {
		t.Fatal(why)
	}
	if s.Kind != engine.KindCollection || s.CollectionPath != "/things" || s.ItemPath != "/things/{name}" || s.NameAttr != "name" {
		t.Fatalf("%+v", s)
	}
	by := map[string]engine.Attr{}
	for _, a := range s.Attrs {
		by[a.TF] = a
	}
	if !by["name"].Required || !by["name"].Create || by["name"].Update {
		t.Errorf("name must be required, create-only: %+v", by["name"])
	}
	if by["port"].Kind != engine.KindInt || !by["port"].Update {
		t.Errorf("port: %+v", by["port"])
	}
	if !by["bind_password"].Sensitive {
		t.Error("bind-password must be sensitive")
	}
	if by["mode"].Update {
		t.Error("mode is POST-only so it cannot be updated in place")
	}
}

func TestClassifySingletonAndSkips(t *testing.T) {
	s, why := classify("barracudawaf_setting", load(t, "Setting.json"), &overrides{ListAttrs: []string{"barracudawaf_setting.domain"}})
	if s == nil {
		t.Fatal(why)
	}
	if s.Kind != engine.KindSingleton || s.ItemPath != "/services/{service_name}/tuning" || len(s.Parents) != 1 || s.Parents[0].TF != "service_name" {
		t.Fatalf("%+v", s)
	}
	for _, a := range s.Attrs {
		if !a.Update || a.Create {
			t.Errorf("%s: singleton attrs are update-only: %+v", a.TF, a)
		}
		if a.TF == "domain" && a.Kind != engine.KindList {
			t.Error("list override not applied")
		}
	}
	if s, _ := classify("barracudawaf_stats", load(t, "ReadOnly.json"), &overrides{}); s != nil {
		t.Fatal("read-only endpoints must not become resources")
	}
}

func TestSnake(t *testing.T) {
	for in, want := range map[string]string{"Web Application Name": "web_application_name", "ip-address": "ip_address", " A/B ": "a_b"} {
		if got := snake(in); got != want {
			t.Errorf("snake(%q)=%q want %q", in, got, want)
		}
	}
	if paramName("Web Application Name") != "service_name" {
		t.Error("service_name alias")
	}
}
