package types

import "fmt"

// ServiceTier represents a serviceTier request or reply. Its zero value
// means omitted. It is comparable and preserves the provider's exact ID.
type ServiceTier struct {
	id      string
	present bool
	null    bool
}

// ServiceTierID selects a nonblank provider tier ID. The special ID "default"
// requests standard speed, even when the model has a catalog default.
func ServiceTierID(id string) ServiceTier { return ServiceTier{id: id, present: true} }

// NullServiceTier clears a persistent override. In ServiceTierForTurn,
// null inherits the thread's selection.
func NullServiceTier() ServiceTier { return ServiceTier{present: true, null: true} }

// IsSet reports whether the field is present, including an explicit null.
func (t ServiceTier) IsSet() bool { return t.present }

// IsNull reports whether the field is explicitly null.
func (t ServiceTier) IsNull() bool { return t.null }

// ID returns the tier ID, or an empty string for an omitted or null tier.
func (t ServiceTier) ID() string { return t.id }

// ThreadServiceTierMismatchError reports a thread whose reply could not
// confirm the requested tier. Reported is unset for missing or invalid
// evidence. The provider may already have created the thread.
type ThreadServiceTierMismatchError struct {
	ThreadID  string
	Requested ServiceTier
	Reported  ServiceTier
}

func (e *ThreadServiceTierMismatchError) Error() string {
	if !e.Reported.IsSet() {
		return fmt.Sprintf("codex: thread %q did not report a valid serviceTier", e.ThreadID)
	}
	return fmt.Sprintf("codex: thread %q reported a different serviceTier than requested", e.ThreadID)
}

// UnsupportedTurnServiceTierError indicates that the CLI predates the
// one-turn selector. No turn was sent.
type UnsupportedTurnServiceTierError struct {
	CLIVersion string
}

func (e *UnsupportedTurnServiceTierError) Error() string {
	return fmt.Sprintf("serviceTierForTurn is not supported by Codex CLI %s", e.CLIVersion)
}
