package threadconfig

import (
	"encoding/json"
	"errors"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// Settings holds the thread-scoped values common to start, fork and resume.
// Each request retains its own expectations. Each reply yields a new snapshot.
type Settings struct {
	Cwd               string
	ApprovalsReviewer types.ApprovalsReviewer
	ServiceTier       types.ServiceTier
	Policy            Policy
}

func (s Settings) params() (map[string]any, error) {
	params := make(map[string]any)
	if s.Cwd != "" {
		params["cwd"] = s.Cwd
	}
	switch s.ApprovalsReviewer {
	case "":
	case types.ApprovalsReviewerUser, types.ApprovalsReviewerAutoReview, types.ApprovalsReviewerGuardianSubagent:
		params["approvalsReviewer"] = string(s.ApprovalsReviewer)
	default:
		return nil, errors.New("approvalsReviewer must be user, auto_review, guardian_subagent or empty")
	}
	if err := setServiceTier(params, "serviceTier", s.ServiceTier); err != nil {
		return nil, err
	}
	return params, nil
}

// readback verifies explicit choices before registration. Keep reported
// spellings on the handle, normalizing aliases only for comparison.
func (s Settings) readback(result json.RawMessage, id, cwd string) (Settings, error) {
	reported := reportedSettings(result)
	if s.ApprovalsReviewer != "" && canonicalReviewer(s.ApprovalsReviewer) != canonicalReviewer(reported.ApprovalsReviewer) {
		return Settings{}, &types.ThreadReviewerMismatchError{
			ThreadID: id, Requested: s.ApprovalsReviewer, Reported: reported.ApprovalsReviewer,
		}
	}
	if !matchesServiceTier(s.ServiceTier, reported.ServiceTier) {
		return Settings{}, &types.ThreadServiceTierMismatchError{
			ThreadID: id, Requested: s.ServiceTier, Reported: reported.ServiceTier,
		}
	}
	reported.Cwd = cwd
	return reported, nil
}

// Struct tags also match case-insensitively. Only exact wire keys are
// evidence, even if another field differs solely in case.
func reportedSettings(result json.RawMessage) Settings {
	fields, duplicates := jsonrpc.ObjectFields(result)
	var reviewer types.ApprovalsReviewer
	if err := json.Unmarshal(fields["approvalsReviewer"], &reviewer); err != nil {
		reviewer = ""
	}
	return Settings{
		ApprovalsReviewer: reviewer,
		ServiceTier:       reportedServiceTier(fields["serviceTier"]),
		Policy: Policy{
			sandbox:           string(fields["sandbox"]),
			approval:          string(fields["approvalPolicy"]),
			ambiguousSandbox:  duplicates["sandbox"] || jsonrpc.HasAlias(fields, "sandbox"),
			ambiguousApproval: duplicates["approvalPolicy"] || jsonrpc.HasAlias(fields, "approvalPolicy"),
		},
	}
}

func canonicalReviewer(value types.ApprovalsReviewer) types.ApprovalsReviewer {
	if value == types.ApprovalsReviewerGuardianSubagent {
		return types.ApprovalsReviewerAutoReview
	}
	return value
}
