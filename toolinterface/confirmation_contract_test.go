package toolinterface

import (
	"encoding/json"
	"strings"
	"testing"
)

// ci#1688: the confirmation contract is the one value the core and every
// integration agree on, so its encode/parse round-trip has to be lossless and
// its malformed-input handling has to degrade to "no confirmation" instead of
// pausing or executing by accident.
func TestConfirmationContractRoundTrip(t *testing.T) {
	cases := []ConfirmationContract{
		NewConfirmationContract(false, false, "", false),
		NewConfirmationContract(true, false, "writes outside the workspace", true),
		NewConfirmationContract(false, true, "autonomous session already approved", false),
		NewConfirmationContract(true, true, "approval needed", false).WithSeparateMessage(true),
		func() ConfirmationContract {
			c := NewConfirmationContract(true, false, "needs admin password", false)
			c.RequireAdminPassword = true
			c.AdminPasswordPrompt = "Confirm with your admin password"
			return c
		}(),
	}
	for _, want := range cases {
		encoded, err := want.Encode()
		if err != nil {
			t.Fatalf("encode %+v: %v", want, err)
		}
		got := ParseConfirmationContract(encoded)
		if got != want {
			t.Fatalf("round-trip mismatch:\n got %+v\nwant %+v", got, want)
		}
	}
}

func TestNewConfirmationContractOutcomePrecedence(t *testing.T) {
	// A call that must pause never executes because a resolver also answered.
	if got := NewConfirmationContract(true, true, "", false); got.Outcome != ConfirmationRequired {
		t.Fatalf("required must win over auto-approved: %+v", got)
	}
	if got := NewConfirmationContract(false, true, "", false); got.Outcome != ConfirmationAutoApproved {
		t.Fatalf("auto-approved outcome lost: %+v", got)
	}
	if got := NewConfirmationContract(false, false, "", false); got.Outcome != ConfirmationNotRequired {
		t.Fatalf("plain call must not require confirmation: %+v", got)
	}
}

func TestConfirmationContractDefaults(t *testing.T) {
	c := NewConfirmationContract(true, false, "", false)
	if c.EmitsSeparateMessage() {
		t.Fatalf("the separate-message opt-in must default to false: %+v", c)
	}
	if c.WithSeparateMessage(true).EmitsSeparateMessage() != true {
		t.Fatal("separate-message opt-in was not carried through the contract")
	}
	if got := c.WithSeparateMessage(false).EmitsSeparateMessage(); got {
		t.Fatal("separate-message opt-in could not be turned off")
	}
	// A tool-declared reason is never overwritten by a derived fallback.
	declared := NewConfirmationContract(true, false, "declared", false).WithReason("derived")
	if declared.Reason != "declared" {
		t.Fatalf("declared reason was overwritten: %q", declared.Reason)
	}
	if got := NewConfirmationContract(true, false, "", false).WithReason("  derived  "); got.Reason != "derived" {
		t.Fatalf("derived reason not normalised: %q", got.Reason)
	}
}

func TestParseConfirmationContractDegrades(t *testing.T) {
	if got := ParseConfirmationContract(""); got.Outcome != ConfirmationNotRequired {
		t.Fatalf("empty payload: %+v", got)
	}
	if got := ParseConfirmationContract("{not json"); got.Outcome != ConfirmationNotRequired {
		t.Fatalf("malformed payload: %+v", got)
	}
	if got := ParseConfirmationContract(`{"outcome":"bogus"}`); got.Outcome != ConfirmationNotRequired {
		t.Fatalf("unknown outcome must degrade: %+v", got)
	}
	// A payload that only carries the presentation flag still parses.
	encoded, err := json.Marshal(map[string]interface{}{"outcome": "required", "separate_message": true})
	if err != nil {
		t.Fatal(err)
	}
	if got := ParseConfirmationContract(string(encoded)); !got.BlocksExecution() || !got.EmitsSeparateMessage() {
		t.Fatalf("flag-only payload lost: %+v", got)
	}
}

func TestConfirmationPolicyOrDefaults(t *testing.T) {
	if got := ConfirmationPolicyOrDefaults(nil); got.Reason != "" || got.SeparateMessage || got.RequireAdminPassword || got.AdminPasswordPrompt != "" {
		t.Fatalf("nil policy must be empty: %+v", got)
	}
	p := &ConfirmationPolicy{
		Reason:               "needs approval",
		SeparateMessage:      true,
		RequireAdminPassword: true,
		AdminPasswordPrompt:  "Confirm with your admin password",
	}
	if got := ConfirmationPolicyOrDefaults(p); got != *p {
		t.Fatalf("declared policy not returned: %+v", got)
	}
	encoded, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("marshal policy: %v", err)
	}
	var decoded ConfirmationPolicy
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("unmarshal policy: %v", err)
	}
	if decoded != *p {
		t.Fatalf("policy round-trip mismatch:\n got %+v\nwant %+v", decoded, *p)
	}
	if !strings.Contains(string(encoded), `"require_admin_password":true`) {
		t.Fatalf("policy wire key missing: %s", encoded)
	}
	if !strings.Contains(string(encoded), `"admin_password_prompt":"Confirm with your admin password"`) {
		t.Fatalf("admin password prompt wire key missing: %s", encoded)
	}
}

// A Definition that never mentions the policy keeps the legacy behaviour.
func TestDefinitionWithoutPolicyIsBackwardsCompatible(t *testing.T) {
	def := Definition{Name: "legacy_tool", RequiresConfirmation: true, Run: func(interface{}, map[string]interface{}) (string, error) {
		return "", nil
	}}
	if !def.RequiresConfirmation {
		t.Fatal("legacy static flag lost")
	}
	if def.ConfirmationPolicy != nil {
		t.Fatal("a zero-value Definition must not declare a policy")
	}
}
