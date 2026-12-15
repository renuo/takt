package container

import (
	"encoding/json"
	"reflect"
	"testing"

	"takt.now/takt/internal/model"
)

func TestSidecarMemoryCountsDeclaredLimitsAndDefaults(t *testing.T) {
	var cfg struct {
		Services map[string]ComposeService `json:"services"`
	}
	raw := `{"services":{
		"app":{"depends_on":{"postgres":{},"redis":{}}},
		"postgres":{"deploy":{"resources":{"limits":{"memory":"2147483648"}}}},
		"redis":{"mem_limit":"512m"},
		"unused":{}
	}}`
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	c := &model.Container{Service: "app"}
	if total, all := SidecarMemory(cfg.Services, c); total != 2048+512 || !all {
		t.Fatalf("got %d %v", total, all)
	}
	c.RunServices = []string{"postgres", "unused"}
	if total, all := SidecarMemory(cfg.Services, c); total != 2048+DefaultSidecarMemMB || all {
		t.Fatalf("got %d %v", total, all)
	}
}

func TestParseMemMB(t *testing.T) {
	for in, want := range map[string]int{`"1073741824"`: 1024, `1073741824`: 1024, `"2g"`: 2048, `"512MB"`: 512, `"0"`: 0, `null`: 0, `"x"`: 0} {
		if got := parseMemMB(json.RawMessage(in)); got != want {
			t.Errorf("parseMemMB(%s) = %d, want %d", in, got, want)
		}
	}
}

func TestInlineServicesStartBesideTheImage(t *testing.T) {
	c := &model.Container{
		Image:    "ghcr.io/acme/ci:3.4",
		Services: []byte(`{"redis":{"image":"redis:7"},"postgres":{"image":"postgres:17","mem_limit":"2g"}}`),
	}
	services, names, err := InlineServices(c)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"postgres", "redis"}; !reflect.DeepEqual(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}
	if mb, declared := SidecarMemory(services, c); mb != 2048+DefaultSidecarMemMB || declared {
		t.Errorf("SidecarMemory = %d, %v; want %d, false", mb, declared, 2048+DefaultSidecarMemMB)
	}
	MeasureSidecars(".", c)
	if c.SidecarMemMB != 2048+DefaultSidecarMemMB || c.SidecarsDeclared {
		t.Errorf("measured %d, %v", c.SidecarMemMB, c.SidecarsDeclared)
	}
}
