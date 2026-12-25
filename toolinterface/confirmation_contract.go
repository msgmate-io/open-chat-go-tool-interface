package toolinterface

import (
	"encoding/json"
	"strings"
)

// ci#1688: the unified tool-calling confirmation contract.
//
// Every tool call - one owned by the core (backend/api/msgmate/tools) and one
// declared by an integration through Definition - describes its confirmation
// state with the same value, so the chat loop never has to special-case where a
// tool came from:
//
//   - one outcome per call (not_required / auto_approved / required), so a
//     static RequiresConfirmation flag and a code-defined ResolveConfirmation
//     resolver cannot disagree;
//   - a human-readable Reason for the outcome, which travels in the
//     confirm-action payload so a client can say *why* it is asking;
//   - ContinueAfterExecute, the model's "keep going after the user decides"
//     intent;
//   - SeparateMessage, the (default-off) opt-in to have the approval request
//     rendered as its own message instead of only inside the confirm-action
//     payload.
//
// The contract is wire-compatible: an older core simply ignores it, and a
// payload without it parses to ConfirmationNotRequired.
type ConfirmationOutcome string

const (
	// ConfirmationNotRequired means the call can execute immediately.
	ConfirmationNotRequired ConfirmationOutcome = "not_required"
	// ConfirmationAutoApproved means the call is confirmable in principle but
	// something other than the user already approved it (an autonomous run, a
	// trusted session, or the tool's own resolver answering it), so it executes
	// without pausing.
	ConfirmationAutoApproved ConfirmationOutcome = "auto_approved"
	// ConfirmationRequired means the call pauses until the user approves.
	ConfirmationRequired ConfirmationOutcome = "required"
)

// ConfirmationContract is the single source of truth for a tool call's
// confirmation state.
type ConfirmationContract struct {
	Outcome              ConfirmationOutcome `json:"outcome"`
	Reason               string              `json:"reason,omitempty"`
	ContinueAfterExecute bool                `json:"continue_after_execute,omitempty"`
	// SeparateMessage asks consumers to render the approval request as its own
	// message. It defaults to false (see EmitsSeparateMessage).
	SeparateMessage bool `json:"separate_message,omitempty"`
	// RequireAdminPassword carries the tool policy's admin step-up requirement
	// into the confirm-action payload so the execution endpoint demands the
	// current admin user's account password before running the tool.
	RequireAdminPassword bool `json:"require_admin_password,omitempty"`
	// AdminPasswordPrompt is the optional UI prompt/label for the password.
	AdminPasswordPrompt string `json:"admin_password_prompt,omitempty"`
}

// NewConfirmationContract normalises a resolver result into the contract.
// A required outcome wins over auto-approved: a call that must pause never
// silently executes because a resolver also produced a result.
func NewConfirmationContract(required bool, autoApproved bool, reason string, continueAfterExecute bool) ConfirmationContract {
	c := ConfirmationContract{
		Outcome:              ConfirmationNotRequired,
		Reason:               strings.TrimSpace(reason),
		ContinueAfterExecute: continueAfterExecute,
	}
	switch {
	case required:
		c.Outcome = ConfirmationRequired
	case autoApproved:
		c.Outcome = ConfirmationAutoApproved
	}
	return c
}

// WithReason returns a copy carrying reason unless the contract already has a
// non-blank one, so a tool-declared reason is never overwritten by a derived
// fallback.
func (c ConfirmationContract) WithReason(reason string) ConfirmationContract {
	if strings.TrimSpace(c.Reason) != "" {
		return c
	}
	c.Reason = strings.TrimSpace(reason)
	return c
}

// WithSeparateMessage returns a copy with the separate-message opt-in set.
func (c ConfirmationContract) WithSeparateMessage(separate bool) ConfirmationContract {
	c.SeparateMessage = separate
	return c
}

// BlocksExecution reports whether the call must pause for user approval.
func (c ConfirmationContract) BlocksExecution() bool {
	return c.Outcome == ConfirmationRequired
}

// EmitsSeparateMessage reports whether the approval request must be rendered as
// its own message rather than only inside the confirm-action payload.
//
// The default stays false on purpose (ci#1688): the approval request already
// travels with the action payload, and writing a second message for it is what
// produced the duplicated prompts of ci#1116. An integration or bot that cannot
// render the widget (a plain chat consumer) opts in through
// Definition.ConfirmationPolicy.SeparateMessage; the choice is a presentation
// policy, not something the core should guess. The confirm/reject lifecycle rows
// written by the core are unaffected by this flag either way.
func (c ConfirmationContract) EmitsSeparateMessage() bool {
	return c.SeparateMessage
}

// Encode renders the contract for embedding in a tool result payload.
func (c ConfirmationContract) Encode() (string, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// ParseConfirmationContract is the inverse of Encode. Empty or malformed
// payloads degrade to ConfirmationNotRequired.
func ParseConfirmationContract(raw string) ConfirmationContract {
	c := ConfirmationContract{Outcome: ConfirmationNotRequired}
	if strings.TrimSpace(raw) == "" {
		return c
	}
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return ConfirmationContract{Outcome: ConfirmationNotRequired}
	}
	switch c.Outcome {
	case ConfirmationRequired, ConfirmationAutoApproved, ConfirmationNotRequired:
	default:
		c.Outcome = ConfirmationNotRequired
	}
	c.Reason = strings.TrimSpace(c.Reason)
	return c
}

// ConfirmationPolicy is the optional, static part of a tool's confirmation
// contract. An integration declares it on its Definition; the per-call outcome
// still comes from RequiresConfirmation / ResolveConfirmation. Leaving it nil
// keeps the previous behaviour exactly (no reason beyond the derived fallback,
// approval folded into the confirm-action payload only), so existing tools need
// no change.
type ConfirmationPolicy struct {
	// Reason is the human-readable justification surfaced to the user ("this
	// writes files outside the workspace"). Blank falls back to the tool's
	// ConfirmationBlockMessage and then to generic wording.
	Reason string `json:"reason,omitempty"`
	// SeparateMessage opts the approval request into its own message. False is
	// the uniform default.
	SeparateMessage bool `json:"separate_message,omitempty"`
	// RequireAdminPassword asks the core confirm-actions execution endpoint to
	// require the current admin user's account password as a step-up check
	// before executing the tool. The password is verified server-side and is
	// never passed to the tool, model, message metadata, or logs.
	RequireAdminPassword bool `json:"require_admin_password,omitempty"`
	// AdminPasswordPrompt is the optional UI prompt/label shown to the admin.
	AdminPasswordPrompt string `json:"admin_password_prompt,omitempty"`
}

// ConfirmationPolicyOrDefaults returns the declared policy or an empty one, so
// callers never have to nil-check.
func ConfirmationPolicyOrDefaults(p *ConfirmationPolicy) ConfirmationPolicy {
	if p == nil {
		return ConfirmationPolicy{}
	}
	return *p
}
