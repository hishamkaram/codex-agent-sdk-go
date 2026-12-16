package threadconfig

import (
	"encoding/json"
	"errors"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// Settings holds the thread-scoped values common to start, fork and resume.
// Each request retains its own expectations. Each reply yields a new snapshot.
type Settings struct {
	Cwd               string
	ApprovalsReviewer types.ApprovalsReviewer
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
	return params, nil
}

// readback checks the provider's reported reviewer before registration.
// Keep the wire spelling on the handle, normalizing aliases only for comparison.
func (s Settings) readback(result json.RawMessage, id, cwd string) (Settings, error) {
	reported := reportedReviewer(result)
	if s.ApprovalsReviewer != "" && canonicalReviewer(s.ApprovalsReviewer) != canonicalReviewer(reported) {
		return Settings{}, &types.ThreadReviewerMismatchError{
			ThreadID: id, Requested: s.ApprovalsReviewer, Reported: reported,
		}
	}
	return Settings{Cwd: cwd, ApprovalsReviewer: reported}, nil
}

// Struct tags also match case-insensitively. Only the exact wire key is
// evidence, even if another field differs from it solely in case.
func reportedReviewer(result json.RawMessage) types.ApprovalsReviewer {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(result, &fields); err != nil {
		return ""
	}
	var reviewer types.ApprovalsReviewer
	if err := json.Unmarshal(fields["approvalsReviewer"], &reviewer); err != nil {
		return ""
	}
	return reviewer
}

func canonicalReviewer(value types.ApprovalsReviewer) types.ApprovalsReviewer {
	if value == types.ApprovalsReviewerGuardianSubagent {
		return types.ApprovalsReviewerAutoReview
	}
	return value
}
