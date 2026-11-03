package config

import "testing"

func TestParseSize(t *testing.T) {
	cases := map[string]int64{
		"500MB": 500 << 20,
		"1.5G":  int64(1.5 * float64(1<<30)),
		"200M":  200 << 20,
		"1024":  1024,
		"2TB":   2 << 40,
		"":      0,
	}
	for in, want := range cases {
		got, err := ParseSize(in)
		if err != nil {
			t.Fatalf("ParseSize(%q): %v", in, err)
		}
		if got != want {
			t.Errorf("ParseSize(%q) = %d, want %d", in, got, want)
		}
	}
	if _, err := ParseSize("huge"); err == nil {
		t.Fatal("expected an error")
	}
}

func TestExpand(t *testing.T) {
	if got := Expand("~"); got == "~" {
		t.Fatal("~ was not expanded")
	}
	if got := Expand("~/x"); got == "~/x" || got[len(got)-2:] != "/x" {
		t.Fatalf("Expand(~/x) = %q", got)
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Depth != 6 {
		t.Errorf("depth = %d", cfg.Depth)
	}
	if cfg.Trash.RetentionDays != 14 {
		t.Errorf("retention = %d", cfg.Trash.RetentionDays)
	}
	if cfg.Integrations.OCSABinary != "ocsa" {
		t.Errorf("ocsa binary = %q", cfg.Integrations.OCSABinary)
	}
}

func TestRuleEnabled(t *testing.T) {
	cfg := &Config{}
	if !cfg.RuleEnabled("anything") {
		t.Fatal("rules are enabled by default")
	}
	no := false
	cfg.Rules = map[string]RuleConfig{"x": {Enabled: &no}}
	if cfg.RuleEnabled("x") {
		t.Fatal("explicitly disabled rule reported enabled")
	}
}
