package output

import "testing"

func TestResolvePrecedence(t *testing.T) {
	t.Setenv(envOutput, "")
	if Resolve("", "") != Plain {
		t.Fatal("default plain")
	}
	if Resolve("", "json") != JSON {
		t.Fatal("config json")
	}
	t.Setenv(envOutput, "plain")
	if Resolve("", "json") != Plain {
		t.Fatal("env overrides config")
	}
	if Resolve("json", "plain") != JSON {
		t.Fatal("cli overrides env")
	}
}
