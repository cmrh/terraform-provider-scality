package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// configure runs Configure with the given string attributes; all others are null.
func configure(t *testing.T, attrs map[string]tftypes.Value) diag.Diagnostics {
	t.Helper()
	ctx := context.Background()
	s := getProviderSchema(t)
	objType := s.Type().TerraformType(ctx).(tftypes.Object)

	vals := map[string]tftypes.Value{}
	for name, typ := range objType.AttributeTypes {
		if v, ok := attrs[name]; ok {
			vals[name] = v
		} else {
			vals[name] = tftypes.NewValue(typ, nil)
		}
	}

	resp := &provider.ConfigureResponse{}
	New("test")().Configure(ctx, provider.ConfigureRequest{
		Config: tfsdk.Config{Schema: s, Raw: tftypes.NewValue(objType, vals)},
	}, resp)
	return resp.Diagnostics
}

func str(v string) tftypes.Value { return tftypes.NewValue(tftypes.String, v) }

func plainHTTPWarnings(diags diag.Diagnostics) []string {
	var out []string
	for _, d := range diags.Warnings() {
		if d.Summary() == "Unencrypted endpoint" {
			out = append(out, d.Detail())
		}
	}
	return out
}

func clearEndpointEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"SCALITY_ENDPOINT", "SCALITY_ACCESS_KEY", "SCALITY_SECRET_KEY", "SCALITY_CONSOLE_ENDPOINT", "SCALITY_CONSOLE_USERNAME", "SCALITY_CONSOLE_PASSWORD"} {
		t.Setenv(k, "")
	}
}

func TestConfigure_PlainHTTPWarning(t *testing.T) {
	console := map[string]tftypes.Value{
		"console_username": str("u"),
		"console_password": str("p"),
	}
	cases := []struct {
		name  string
		attrs map[string]tftypes.Value
		env   map[string]string
		want  []string
	}{
		{name: "https endpoint", attrs: map[string]tftypes.Value{"endpoint": str("https://vault.example.com")}},
		{name: "http endpoint", attrs: map[string]tftypes.Value{"endpoint": str("http://vault.example.com")}, want: []string{"endpoint"}},
		{name: "uppercase scheme", attrs: map[string]tftypes.Value{"endpoint": str("HTTP://vault.example.com")}, want: []string{"endpoint"}},
		{name: "http endpoint from env", env: map[string]string{"SCALITY_ENDPOINT": "http://vault.example.com"}, want: []string{"endpoint"}},
		{name: "http console endpoint", attrs: merge(console, map[string]tftypes.Value{"console_endpoint": str("http://console.example.com")}), want: []string{"console_endpoint"}},
		{name: "both http", attrs: merge(console, map[string]tftypes.Value{"endpoint": str("http://vault.example.com"), "console_endpoint": str("http://console.example.com")}), want: []string{"endpoint", "console_endpoint"}},
		{name: "unknown endpoint", attrs: map[string]tftypes.Value{"endpoint": tftypes.NewValue(tftypes.String, tftypes.UnknownValue)}},
		{name: "unset endpoint", attrs: console},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearEndpointEnv(t)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			got := plainHTTPWarnings(configure(t, tc.attrs))
			if len(got) != len(tc.want) {
				t.Fatalf("got %d plain-HTTP warnings %q, want %d for %v", len(got), got, len(tc.want), tc.want)
			}
			for i, attr := range tc.want {
				if !strings.HasPrefix(got[i], attr+" ") {
					t.Errorf("warning %d = %q, want it to name %s", i, got[i], attr)
				}
			}
		})
	}
}

func merge(a, b map[string]tftypes.Value) map[string]tftypes.Value {
	out := map[string]tftypes.Value{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}
