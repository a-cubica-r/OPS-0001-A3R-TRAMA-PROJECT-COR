// Package failure defines errors that carry a stable code and a dictionary
// key. The code is for logs, tests and the exit-code mapping; the text shown
// to the user is translated from Key at the edge (internal/cli).
package failure

import "errors"

// Stable error codes. They are part of the observable contract and must not
// change once released.
const (
	CodeCLIUnknownAction   = "E_CLI_UNKNOWN_ACTION"
	CodeCLIUnknownSubject  = "E_CLI_UNKNOWN_SUBJECT"
	CodeCLIUnknownFlag     = "E_CLI_UNKNOWN_FLAG"
	CodeCLIMissingAction   = "E_CLI_MISSING_ACTION"
	CodeCLIMissingValue    = "E_CLI_MISSING_VALUE"
	CodeCLIArgPosition     = "E_CLI_ARG_POSITION"
	CodeCLITooManyArgs     = "E_CLI_TOO_MANY_ARGS"
	CodeCLIMissingArg      = "E_CLI_MISSING_ARG"
	CodeCLIMultipleActions = "E_CLI_MULTIPLE_ACTIONS"
	CodeCLIDuplicateFlag   = "E_CLI_DUPLICATE_FLAG"
	CodeCLIInvalidValue    = "E_CLI_INVALID_VALUE"
	CodeCLIFlagConflict    = "E_CLI_FLAG_CONFLICT"
	CodeCLINotImplemented  = "E_CLI_NOT_IMPLEMENTED"
	CodeURLInvalid         = "E_URL_INVALID"
	CodeURLScheme          = "E_URL_SCHEME"
	CodeFormatInvalid      = "E_FORMAT_INVALID"
	CodeFormatNewer        = "E_FORMAT_NEWER"
	CodeStoreRead          = "E_STORE_READ"
	CodeStoreWrite         = "E_STORE_WRITE"
	CodeStoreNotFound      = "E_STORE_NOT_FOUND"
	CodeProjectNotFound    = "E_PROJECT_NOT_FOUND"
	CodeMigrateMissing     = "E_MIGRATE_MISSING"
	CodeMigrateBroken      = "E_MIGRATE_BROKEN"
	CodeMigratePending     = "E_MIGRATE_PENDING"
	CodeMigrateFailed      = "E_MIGRATE_FAILED"
	CodeImportExists       = "E_IMPORT_EXISTS"
	CodeImportSource       = "E_IMPORT_SOURCE"
	CodeImportUnknown      = "E_IMPORT_UNKNOWN"
	CodeConfigInvalidLang  = "E_CONFIG_INVALID_LANG"
	CodeConfigNoDir        = "E_CONFIG_NO_DIR"
	CodeConfigUnreadable   = "E_CONFIG_UNREADABLE"
	CodeGitMissing         = "E_GIT_MISSING"
	CodeGitTooOld          = "E_GIT_TOO_OLD"
	CodeGitTimeout         = "E_GIT_TIMEOUT"
	CodeGitAuth            = "E_GIT_AUTH"
	CodeGitFailed          = "E_GIT_FAILED"
	CodeGuardPath          = "E_GUARD_PATH"
	CodeRepoBusy           = "E_REPO_BUSY"
	CodeRepoExists         = "E_REPO_EXISTS"
	CodeRepoNotFound       = "E_REPO_NOT_FOUND"
	CodeRepoMissingClones  = "E_REPO_MISSING_CLONES"
	CodeRepoFetchFailed    = "E_REPO_FETCH_FAILED"
	CodeRepoInvalidName    = "E_REPO_INVALID_NAME"
	CodeRepoMissing        = "E_REPO_MISSING"
	CodeLoomNoRemote       = "E_LOOM_NO_REMOTE"
	CodeLoomSecretSuspect  = "E_LOOM_SECRET_SUSPECT"
	CodeLoomBehind         = "E_LOOM_BEHIND"
	CodeLoomDirty          = "E_LOOM_DIRTY"
	CodeLoomDiverged       = "E_LOOM_DIVERGED"
	CodeGitIdentity        = "E_GIT_IDENTITY"
	CodeGitHookFailed      = "E_GIT_HOOK_FAILED"
	CodePointerForeign     = "E_POINTER_FOREIGN"
	CodePointerNotOurs     = "E_POINTER_NOT_OURS"
	CodePointerMissing     = "E_POINTER_MISSING"
	CodeAgentNotDeclared   = "E_AGENT_NOT_DECLARED"
	CodeAgentUnknown       = "E_AGENT_UNKNOWN"
	CodeAgentActive        = "E_AGENT_ACTIVE"
	CodeAgentNotActive     = "E_AGENT_NOT_ACTIVE"
	CodeSkillMissing       = "E_SKILL_MISSING"
	CodeSkillInvalid       = "E_SKILL_INVALID"
	CodeSkillExists        = "E_SKILL_EXISTS"
	CodeSkillSource        = "E_SKILL_SOURCE"
	CodeMCPUnknown         = "E_MCP_UNKNOWN"
	CodeProjectDirNotEmpty = "E_PROJECT_DIR_NOT_EMPTY"
	CodeProjectInvalidName = "E_PROJECT_INVALID_NAME"
	CodeProjectInsideRepo  = "E_PROJECT_INSIDE_REPO"
	CodeProjectNested      = "E_PROJECT_NESTED"
)

// Error is a failure with a stable code, an i18n key and its parameters.
type Error struct {
	Code   string
	Key    string
	Params map[string]string
}

// New returns a failure error.
func New(code, key string, params map[string]string) *Error {
	return &Error{Code: code, Key: key, Params: params}
}

// Error implements the error interface. It returns the stable code, which is
// meant for logs and tests; user-facing text comes from the i18n dictionary.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Code != "" {
		return e.Code
	}
	return e.Key
}

// Is reports whether err or any error it wraps is a *Error with the given code.
func Is(err error, code string) bool {
	var target *Error
	if !errors.As(err, &target) {
		return false
	}
	return target != nil && target.Code == code
}
