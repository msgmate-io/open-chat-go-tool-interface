package toolinterface

type RunFunc func(input interface{}, init map[string]interface{}) (string, error)

// ConfirmationResolver resolves a tool's confirmation requirement at call
// time. Unlike RequiresConfirmation (a static flag which may be persisted as
// user config), a resolver is supplied by the tool's own code and can react to
// runtime state (eg the bound session's interaction mode). When it returns
// requiresConfirmation=false together with a non-empty resolvedResult, the core
// uses resolvedResult as the tool output and continues without pausing for the
// user; when resolvedResult is empty the tool's Run is invoked normally.
type ConfirmationResolver func(input interface{}, init map[string]interface{}) (requiresConfirmation bool, resolvedResult string)

type Definition struct {
	Name                 string
	FunctionName         string
	Description          string
	AdminOnly            bool
	RequiresInit         bool
	InitSchema           map[string]interface{}
	RequiresConfirmation bool
	// Repeatable marks an observation or input tool whose every call must be
	// dispatched even when the exact name+arguments was already invoked in the
	// same turn (for example computer_use_screenshot/computer_use_key, whose
	// result reflects new state or whose side effect must happen again). The
	// core's per-turn duplicate-call cache skips repeatable tools.
	Repeatable                     bool
	StopOnFirstConfirmableToolCall bool
	ConfirmationBlockMessage       string
	InputType                      interface{}
	// InputSchema is the full JSON schema describing the call arguments, as
	// exposed to the model. It is the stable counterpart of the core's
	// (backend/api/msgmate/tools) ToolDefinition.InputSchema, so integrations can
	// build callable tools without importing the core.
	InputSchema    map[string]interface{}
	RequiredParams []string
	Parameters     map[string]interface{}
	Run            RunFunc
	// ResolveConfirmation, when set, overrides RequiresConfirmation at call
	// time (code-defined, never user config).
	ResolveConfirmation ConfirmationResolver
	// ConfirmationPolicy is the optional static half of the confirmation
	// contract (ci#1688): the reason shown to the user and whether the approval
	// request gets its own message. Nil keeps the uniform default (derived
	// reason, approval folded into the confirm-action payload), so an existing
	// definition never has to set it.
	ConfirmationPolicy *ConfirmationPolicy
}
