package types

import "fmt"

// ThreadPolicyMismatchError reports that the app-server created a thread
// without confirming a requested creation policy. The SDK does not
// register the thread. Callers can use ThreadID to inspect or archive it.
type ThreadPolicyMismatchError struct {
	ThreadID string
	Field    string
}

func (e *ThreadPolicyMismatchError) Error() string {
	if e.Field == "sandbox" || e.Field == "approvalPolicy" {
		return fmt.Sprintf("codex: thread %q created without confirming requested %s", e.ThreadID, e.Field)
	}
	return fmt.Sprintf("codex: thread %q created without confirming requested workspace-write policy (%s)", e.ThreadID, e.Field)
}

// ThreadResumeSettingsMismatchError reports that the app-server resumed a
// thread but its reply did not confirm the requested reasoning effort.
// Codex can retain an already loaded thread's settings. Apply resume
// overrides on a connection where the persisted thread has not been loaded.
type ThreadResumeSettingsMismatchError struct {
	ThreadID string
}

func (e *ThreadResumeSettingsMismatchError) Error() string {
	return fmt.Sprintf("codex: thread %q resumed without confirming requested reasoning effort; resume it when it is unloaded", e.ThreadID)
}

// ThreadResumeModelUnavailableError reports that thread/read could not
// identify the thread's model. Resuming with a reasoning override without
// that model could change the configuration, so no resume request was sent.
type ThreadResumeModelUnavailableError struct {
	ThreadID string
}

func (e *ThreadResumeModelUnavailableError) Error() string {
	return fmt.Sprintf("codex: thread %q has no readable model for a reasoning-effort resume", e.ThreadID)
}

// WebSearchModeDisallowedError reports that managed Codex requirements
// disallow an SDK-requested web-search mode. No thread request was sent.
type WebSearchModeDisallowedError struct {
	Mode WebSearchMode
}

func (e *WebSearchModeDisallowedError) Error() string {
	return fmt.Sprintf("codex: web-search mode %q is disallowed by provider-managed requirements", e.Mode)
}

// ThreadReviewerMismatchError reports that the provider did not confirm a
// requested reviewer. The thread may exist even though no handle was returned.
// Reported is empty for absent, null or malformed reviewer evidence.
type ThreadReviewerMismatchError struct {
	ThreadID  string
	Requested ApprovalsReviewer
	Reported  ApprovalsReviewer
}

func (e *ThreadReviewerMismatchError) Error() string {
	if e.Reported == "" {
		return fmt.Sprintf("codex: thread %q did not report a valid approvalsReviewer for the requested reviewer %q", e.ThreadID, e.Requested)
	}
	return fmt.Sprintf("codex: thread %q reported a different approvalsReviewer than requested (%q)", e.ThreadID, e.Requested)
}

// UnsupportedProjectTrustGuardError means the connected CLI could not prove
// support for disableImplicitProjectTrust. No thread/start was sent.
type UnsupportedProjectTrustGuardError struct {
	Cause error
}

// Error omits probe paths and schema contents.
func (*UnsupportedProjectTrustGuardError) Error() string {
	return "thread/start: cannot verify disableImplicitProjectTrust support on the connected Codex runtime"
}

// Unwrap preserves the underlying probe error for programmatic inspection.
func (e *UnsupportedProjectTrustGuardError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}
