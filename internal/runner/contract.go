// Package runner is bai-runner's work: the RunAgent activity of a background
// agent run. trm-worker's AgentRunWorkflow (namespace cai-agents) authorizes
// the run, mints a one-repo token and schedules RunAgent on task queue
// cai-agents-run, where bai-runner polls; it then opens the pull request.
//
// bai-runner holds no long-lived GitHub credential: only the token in each
// RunnerInput, scoped to one repo, contents:write, revoked after the run.
package runner

// Contract with trm-worker (internal/agentrun). Keep the names and JSON in
// step with it.
const (
	ActivityName = "RunAgent"
	BranchPrefix = "bai/"
)

// Error types (Temporal ApplicationError types) RunAgent fails with.
const (
	ErrInvalidInput     = "invalid_input"
	ErrCloneFailed      = "clone_failed"
	ErrAgentFailed      = "agent_failed"
	ErrDisallowedChange = "disallowed_change"
	ErrCheckFailed      = "check_failed"
	ErrPushFailed       = "push_failed"
)

// Input is RunAgent's input (trm-worker's agentrun.RunnerInput).
type Input struct {
	Repo      string   `json:"repo"`
	Base      string   `json:"base"`
	Branch    string   `json:"branch"`
	Prompt    string   `json:"prompt"`
	AgentType string   `json:"agentType,omitempty"`
	Model     string   `json:"model,omitempty"`
	Allowed   []string `json:"allowed,omitempty"`
	Check     string   `json:"check,omitempty"`
	// CommitMessage is the message of the one commit pushed.
	CommitMessage string `json:"commitMessage"`
	// Token is a GitHub installation token for Repo only.
	Token string `json:"token"`
}

// Result is RunAgent's result (trm-worker's agentrun.RunnerResult).
type Result struct {
	Pushed  bool     `json:"pushed"`
	Changed []string `json:"changed,omitempty"`
	Summary string   `json:"summary,omitempty"`
}
