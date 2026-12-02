// Package types defines the public API types for the Codex Agent SDK: events,
// items, options, approvals, and typed errors with Is*() helpers.
package types

import (
	"errors"
	"fmt"
)

var (
	// ErrClientAlreadyConnected is wrapped when a Client cannot start a second
	// app-server lifecycle.
	ErrClientAlreadyConnected = errors.New("codex: client already connected")
	// ErrClientClosed is wrapped when a Client operation is attempted after
	// Close begins.
	ErrClientClosed = errors.New("codex: client closed")
	// ErrClientNotConnected is wrapped when an operation requires Connect first.
	ErrClientNotConnected = errors.New("codex: client not connected")
	// ErrThreadClosed is wrapped when a Thread operation is attempted after the
	// owning client closed or the thread was otherwise retired.
	ErrThreadClosed = errors.New("codex: thread closed")
	// ErrCompactResultPending is wrapped when a previous compaction result
	// still owns the thread's compaction subscription.
	ErrCompactResultPending = errors.New("codex: a compaction result is already pending")
)

// CLINotFoundError is returned when the codex CLI binary cannot be located or
// does not meet the SDK's minimum version requirement.
type CLINotFoundError struct {
	Message string
}

// Error implements the error interface.
func (e *CLINotFoundError) Error() string {
	if e == nil {
		return "<nil CLINotFoundError>"
	}
	return e.Message
}

// NewCLINotFoundError constructs a CLINotFoundError.
func NewCLINotFoundError(msg string) *CLINotFoundError {
	return &CLINotFoundError{Message: msg}
}

// IsCLINotFoundError reports whether err is a *CLINotFoundError.
func IsCLINotFoundError(err error) bool {
	var e *CLINotFoundError
	return errors.As(err, &e)
}

// CLIConnectionError is returned when the subprocess pipe setup, spawn, or
// initial JSON-RPC handshake fails.
type CLIConnectionError struct {
	Message string
	Cause   error
}

// Error implements the error interface.
func (e *CLIConnectionError) Error() string {
	if e == nil {
		return "<nil CLIConnectionError>"
	}
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}

// Unwrap exposes the wrapped cause for errors.Is / errors.As.
func (e *CLIConnectionError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// NewCLIConnectionError constructs a CLIConnectionError.
func NewCLIConnectionError(msg string, cause error) *CLIConnectionError {
	return &CLIConnectionError{Message: msg, Cause: cause}
}

// IsCLIConnectionError reports whether err is a *CLIConnectionError.
func IsCLIConnectionError(err error) bool {
	var e *CLIConnectionError
	return errors.As(err, &e)
}

// ProcessError is returned when the codex subprocess exits non-zero or is
// killed by a signal. The captured stderr tail is included for diagnostics.
type ProcessError struct {
	Message  string
	ExitCode int
	Stderr   string
}

// Error implements the error interface.
func (e *ProcessError) Error() string {
	if e == nil {
		return "<nil ProcessError>"
	}
	if e.Stderr != "" {
		return fmt.Sprintf("%s: exit=%d stderr=%q", e.Message, e.ExitCode, e.Stderr)
	}
	return fmt.Sprintf("%s: exit=%d", e.Message, e.ExitCode)
}

// NewProcessError constructs a ProcessError.
func NewProcessError(msg string, exitCode int, stderr string) *ProcessError {
	return &ProcessError{Message: msg, ExitCode: exitCode, Stderr: stderr}
}

// IsProcessError reports whether err is a *ProcessError.
func IsProcessError(err error) bool {
	var e *ProcessError
	return errors.As(err, &e)
}

// JSONDecodeError wraps a JSON parse failure on inbound CLI output.
type JSONDecodeError struct {
	Raw   string
	Cause error
}

// Error implements the error interface.
func (e *JSONDecodeError) Error() string {
	if e == nil {
		return "<nil JSONDecodeError>"
	}
	snippet := e.Raw
	if len(snippet) > 200 {
		snippet = snippet[:200] + "…"
	}
	return fmt.Sprintf("json decode: %v (raw=%q)", e.Cause, snippet)
}

// Unwrap exposes the wrapped cause.
func (e *JSONDecodeError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// NewJSONDecodeError constructs a JSONDecodeError.
func NewJSONDecodeError(raw string, cause error) *JSONDecodeError {
	return &JSONDecodeError{Raw: raw, Cause: cause}
}

// IsJSONDecodeError reports whether err is a *JSONDecodeError.
func IsJSONDecodeError(err error) bool {
	var e *JSONDecodeError
	return errors.As(err, &e)
}

// MessageParseError is returned when a message is valid JSON but does not
// match the expected SDK shape (missing discriminator, wrong type, etc.).
type MessageParseError struct {
	Message string
	Raw     string
}

// Error implements the error interface.
func (e *MessageParseError) Error() string {
	if e == nil {
		return "<nil MessageParseError>"
	}
	snippet := e.Raw
	if len(snippet) > 200 {
		snippet = snippet[:200] + "…"
	}
	return fmt.Sprintf("message parse: %s (raw=%q)", e.Message, snippet)
}

// NewMessageParseError constructs a MessageParseError.
func NewMessageParseError(msg, raw string) *MessageParseError {
	return &MessageParseError{Message: msg, Raw: raw}
}

// IsMessageParseError reports whether err is a *MessageParseError.
func IsMessageParseError(err error) bool {
	var e *MessageParseError
	return errors.As(err, &e)
}

// RPCError is returned when a JSON-RPC request receives a server-side error
// response ({"error":{"code":-32000,"message":"...",...}}).
type RPCError struct {
	Code    int
	Message string
	Data    []byte
}

// Error implements the error interface.
func (e *RPCError) Error() string {
	if e == nil {
		return "<nil RPCError>"
	}
	return fmt.Sprintf("rpc error %d: %s", e.Code, e.Message)
}

// NewRPCError constructs an RPCError.
func NewRPCError(code int, message string, data []byte) *RPCError {
	return &RPCError{Code: code, Message: message, Data: data}
}

// IsRPCError reports whether err is a *RPCError.
func IsRPCError(err error) bool {
	var e *RPCError
	return errors.As(err, &e)
}

// ApprovalDeniedError is returned when a caller's approval callback denied a
// server-initiated request. Useful for callers that want to distinguish
// "deny" from other turn failures.
type ApprovalDeniedError struct {
	Method string
	Reason string
}

// Error implements the error interface.
func (e *ApprovalDeniedError) Error() string {
	if e == nil {
		return "<nil ApprovalDeniedError>"
	}
	if e.Reason == "" {
		return fmt.Sprintf("approval denied: %s", e.Method)
	}
	return fmt.Sprintf("approval denied for %s: %s", e.Method, e.Reason)
}

// NewApprovalDeniedError constructs an ApprovalDeniedError.
func NewApprovalDeniedError(method, reason string) *ApprovalDeniedError {
	return &ApprovalDeniedError{Method: method, Reason: reason}
}

// IsApprovalDeniedError reports whether err is a *ApprovalDeniedError.
func IsApprovalDeniedError(err error) bool {
	var e *ApprovalDeniedError
	return errors.As(err, &e)
}

// FeatureNotEnabledError is returned when a wire method requires a
// capability that the SDK did not negotiate at handshake time. The most
// common case is methods like `thread/backgroundTerminals/clean` which
// require the experimentalApi capability — set via
// CodexOptions.WithExperimentalAPI(true) before Connect.
//
// Verified live against codex 0.121.0 — error message:
//
//	"thread/backgroundTerminals/clean requires experimentalApi capability"
type FeatureNotEnabledError struct {
	Feature string // capability/feature name codex flagged
	Method  string // RPC method that demanded it
	Message string // verbatim message from codex
}

// Error implements the error interface.
func (e *FeatureNotEnabledError) Error() string {
	if e == nil {
		return "<nil FeatureNotEnabledError>"
	}
	if e.Method != "" {
		return fmt.Sprintf("%s requires %s: %s", e.Method, e.Feature, e.Message)
	}
	return fmt.Sprintf("feature not enabled (%s): %s", e.Feature, e.Message)
}

// NewFeatureNotEnabledError constructs a FeatureNotEnabledError.
func NewFeatureNotEnabledError(feature, method, msg string) *FeatureNotEnabledError {
	return &FeatureNotEnabledError{Feature: feature, Method: method, Message: msg}
}

// IsFeatureNotEnabledError reports whether err is a *FeatureNotEnabledError.
func IsFeatureNotEnabledError(err error) bool {
	var e *FeatureNotEnabledError
	return errors.As(err, &e)
}

// UnsupportedApprovalPolicyError reports that an installed CLI no longer
// accepts an approval policy retained by the SDK for older peers.
type UnsupportedApprovalPolicyError struct {
	Policy     ApprovalPolicy
	CLIVersion string
}

func (e *UnsupportedApprovalPolicyError) Error() string {
	if e == nil {
		return "<nil UnsupportedApprovalPolicyError>"
	}
	return fmt.Sprintf("approval policy %q is not supported by codex CLI %s", e.Policy, e.CLIVersion)
}

func NewUnsupportedApprovalPolicyError(
	policy ApprovalPolicy,
	cliVersion string,
) *UnsupportedApprovalPolicyError {
	return &UnsupportedApprovalPolicyError{Policy: policy, CLIVersion: cliVersion}
}

func IsUnsupportedApprovalPolicyError(err error) bool {
	var e *UnsupportedApprovalPolicyError
	return errors.As(err, &e)
}

// UnsupportedMCPStartupReadinessError reports that the connected Codex CLI
// predates support for per-server MCP startup_readiness configuration.
type UnsupportedMCPStartupReadinessError struct {
	Readiness  MCPStartupReadiness
	CLIVersion string
}

// Error implements the error interface.
func (e *UnsupportedMCPStartupReadinessError) Error() string {
	if e == nil {
		return "<nil UnsupportedMCPStartupReadinessError>"
	}
	return fmt.Sprintf("MCP startup readiness %q is not supported by codex CLI %s", e.Readiness, e.CLIVersion)
}

// NewUnsupportedMCPStartupReadinessError constructs an
// UnsupportedMCPStartupReadinessError.
func NewUnsupportedMCPStartupReadinessError(
	readiness MCPStartupReadiness,
	cliVersion string,
) *UnsupportedMCPStartupReadinessError {
	return &UnsupportedMCPStartupReadinessError{Readiness: readiness, CLIVersion: cliVersion}
}

// IsUnsupportedMCPStartupReadinessError reports whether err is an
// *UnsupportedMCPStartupReadinessError.
func IsUnsupportedMCPStartupReadinessError(err error) bool {
	var e *UnsupportedMCPStartupReadinessError
	return errors.As(err, &e)
}

// MCPServerOAuthRequiredError is returned by inventory methods (e.g.,
// ListMCPServerStatus) when one of the configured MCP servers needs the
// user to complete an OAuth handshake before tools can be listed. Call
// Client.MCPServerOAuthLogin (TODO v0.4.x) to begin the flow.
type MCPServerOAuthRequiredError struct {
	ServerName string
	Message    string
}

// Error implements the error interface.
func (e *MCPServerOAuthRequiredError) Error() string {
	if e == nil {
		return "<nil MCPServerOAuthRequiredError>"
	}
	if e.Message == "" {
		return fmt.Sprintf("MCP server %q requires OAuth", e.ServerName)
	}
	return fmt.Sprintf("MCP server %q requires OAuth: %s", e.ServerName, e.Message)
}

// NewMCPServerOAuthRequiredError constructs an MCPServerOAuthRequiredError.
func NewMCPServerOAuthRequiredError(serverName, msg string) *MCPServerOAuthRequiredError {
	return &MCPServerOAuthRequiredError{ServerName: serverName, Message: msg}
}

// IsMCPServerOAuthRequiredError reports whether err is a *MCPServerOAuthRequiredError.
func IsMCPServerOAuthRequiredError(err error) bool {
	var e *MCPServerOAuthRequiredError
	return errors.As(err, &e)
}

// AGENTSMDExistsError is returned by Client.InitAgentsMD when an
// AGENTS.md file already exists at the target path and the caller did
// NOT pass Overwrite=true.
type AGENTSMDExistsError struct {
	Path string
}

// Error implements the error interface.
func (e *AGENTSMDExistsError) Error() string {
	if e == nil {
		return "<nil AGENTSMDExistsError>"
	}
	return fmt.Sprintf("AGENTS.md already exists at %s (pass Overwrite: true to replace)", e.Path)
}

// NewAGENTSMDExistsError constructs an AGENTSMDExistsError.
func NewAGENTSMDExistsError(path string) *AGENTSMDExistsError {
	return &AGENTSMDExistsError{Path: path}
}

// IsAGENTSMDExistsError reports whether err is a *AGENTSMDExistsError.
func IsAGENTSMDExistsError(err error) bool {
	var e *AGENTSMDExistsError
	return errors.As(err, &e)
}

// ThreadHistoryError is returned for read-only persisted history failures.
type ThreadHistoryError struct {
	Code     string
	ThreadID string
	Message  string
	Cause    error
}

func (e *ThreadHistoryError) Error() string {
	if e == nil {
		return "<nil ThreadHistoryError>"
	}
	msg := e.Message
	if msg == "" {
		msg = e.Code
	}
	if e.ThreadID != "" {
		msg = fmt.Sprintf("%s (thread_id=%s)", msg, e.ThreadID)
	}
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", msg, e.Cause)
	}
	return msg
}

func (e *ThreadHistoryError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

const (
	ThreadHistoryInvalidThreadID    = "invalid_thread_id"
	ThreadHistoryNotFound           = "thread_not_found"
	ThreadHistoryUnsupportedPaging  = "unsupported_history_paging"
	ThreadHistoryMalformed          = "malformed_history"
	ThreadHistoryFeatureUnavailable = "feature_unavailable"
)

func NewThreadHistoryError(code, threadID, message string, cause error) *ThreadHistoryError {
	return &ThreadHistoryError{Code: code, ThreadID: threadID, Message: message, Cause: cause}
}

func IsThreadHistoryError(err error) bool {
	var e *ThreadHistoryError
	return errors.As(err, &e)
}

func IsInvalidThreadIDError(err error) bool {
	var e *ThreadHistoryError
	return errors.As(err, &e) && e != nil && e.Code == ThreadHistoryInvalidThreadID
}

func IsThreadNotFoundError(err error) bool {
	var e *ThreadHistoryError
	return errors.As(err, &e) && e != nil && e.Code == ThreadHistoryNotFound
}
