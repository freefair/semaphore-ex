package db

import (
	"regexp"
	"strings"
	"time"

	"github.com/semaphoreui/semaphore/pkg/common_errors"
)

// EnvironmentCredentialTarget selects how a referenced global credential
// reaches the task: as an extra variable or as a process environment variable.
type EnvironmentCredentialTarget string

const (
	EnvironmentCredentialTargetVar EnvironmentCredentialTarget = "var"
	EnvironmentCredentialTargetEnv EnvironmentCredentialTarget = "env"
)

// MaxEnvironmentCredentials bounds the references of one Variable Group. A
// task's combined bindings are bounded again by MaxTaskGlobalCredentialBindings.
const MaxEnvironmentCredentials = 64

// EnvironmentCredential references a global credential granted to the
// project. It is value-free: the value is resolved for each task at dispatch,
// after the grant and the task's actor are authorized again. The reference
// deliberately outlives a deleted credential, so the task is blocked instead
// of running without the value.
//
// A reference names either a global credential (CredentialID) or one secret
// of a global secret storage the project may read directly (Secret). The
// secret reference is value-free as well and is authorized again for each
// task against the project's current scopes.
type EnvironmentCredential struct {
	Name         string                            `json:"name"`
	Target       EnvironmentCredentialTarget       `json:"target"`
	CredentialID int                               `json:"credential_id"`
	Secret       GlobalCredentialExternalReference `json:"secret,omitzero"`
}

// IsStorageSecret reports whether the reference reads a secret of a global
// secret storage instead of a global credential.
func (c EnvironmentCredential) IsStorageSecret() bool {
	return c.CredentialID == 0 && !c.Secret.IsZero()
}

// ValidateGlobalStorageSecretReference checks the shape of a direct secret
// reference: it must name a global secret storage by its stable identity.
// Whether the project may read it is checked against its scopes.
func ValidateGlobalStorageSecretReference(reference GlobalCredentialExternalReference) error {
	if _, ok := ParseGlobalSecretStorageProviderID(reference.ProviderID); !ok {
		return common_errors.NewValidationError("a secret reference needs a global secret storage")
	}
	if err := reference.Validate(); err != nil {
		return common_errors.NewValidationError("the secret reference is incomplete")
	}
	return nil
}

// IsValidEnvironmentCredentialName reports whether name is usable for target.
// Extra variable names follow the existing task binding rule (lowercase);
// environment variable names follow POSIX, so Terraform's TF_VAR_<name>
// form with a lowercase variable name works.
func IsValidEnvironmentCredentialName(target EnvironmentCredentialTarget, name string) bool {
	switch target {
	case EnvironmentCredentialTargetVar:
		return regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`).MatchString(name)
	case EnvironmentCredentialTargetEnv:
		return regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`).MatchString(name) && name != "SEMAPHORE_JWT"
	default:
		return false
	}
}

// ValidateEnvironmentCredentials checks the structure of a Variable Group's
// references. Whether each credential is granted to the project is checked by
// the API, which knows the project and the user.
func ValidateEnvironmentCredentials(credentials []EnvironmentCredential) error {
	if len(credentials) > MaxEnvironmentCredentials {
		return common_errors.NewValidationError("a variable group can reference at most 64 global credentials")
	}
	names := make(map[string]struct{}, len(credentials))
	for _, credential := range credentials {
		switch {
		case credential.CredentialID > 0 && !credential.Secret.IsZero():
			return common_errors.NewValidationError("global credential reference " + credential.Name + " names a credential and a secret; choose one")
		case credential.CredentialID > 0:
		case credential.IsStorageSecret():
			if err := ValidateGlobalStorageSecretReference(credential.Secret); err != nil {
				return common_errors.NewValidationError("global credential reference " + credential.Name + ": " + err.Error())
			}
		default:
			return common_errors.NewValidationError("global credential reference " + credential.Name + " needs a credential or a secret")
		}
		if !IsValidEnvironmentCredentialName(credential.Target, credential.Name) {
			return common_errors.NewValidationError("global credential reference name " + credential.Name + " is invalid: " +
				"extra variables use lowercase letters, digits and _; environment variables use letters, digits and _ and do not start with a digit")
		}
		// Names are compared case-insensitively: MySQL's default collations
		// would otherwise reject TOKEN beside token while SQLite and
		// PostgreSQL accept it.
		folded := strings.ToLower(credential.Name)
		if _, duplicate := names[folded]; duplicate {
			return common_errors.NewValidationError("global credential reference name " + credential.Name + " is used twice")
		}
		names[folded] = struct{}{}
	}
	return nil
}

// CredentialPrincipalKind names the trigger a credential principal belongs to.
type CredentialPrincipalKind string

const (
	CredentialPrincipalSchedule    CredentialPrincipalKind = "schedule"
	CredentialPrincipalIntegration CredentialPrincipalKind = "integration"
)

// CredentialPrincipalClaimLifetime is how long a claim stays valid without
// renewal. A running change renews its claim well within it, so another
// change can take a claim over only when its holder died or stalled.
const CredentialPrincipalClaimLifetime = 5 * time.Minute

// TaskCredentialPrincipalRepository records who answers for the global
// credentials a schedule or an integration consumes. Their tasks have no
// starting user; the principal is the user who last created or changed the
// trigger, and the resolver checks that user's permissions at dispatch.
// *SqlDb implements it; callers obtain it by type assertion.
type TaskCredentialPrincipalRepository interface {
	// SetScheduleCredentialPrincipal and SetIntegrationCredentialPrincipal
	// record the principal of a newly created trigger. A trigger that
	// already has a row, because a change reached it first, keeps it.
	SetScheduleCredentialPrincipal(scheduleID int, userID int) error
	SetIntegrationCredentialPrincipal(integrationID int, userID int) error
	// BeginCredentialPrincipalChange claims a trigger for one change and
	// removes its principal until the change finishes. ok is false while
	// another change holds a fresh claim.
	BeginCredentialPrincipalChange(kind CredentialPrincipalKind, triggerID int) (token string, ok bool, err error)
	// RenewCredentialPrincipalChange extends a claim the change still holds.
	RenewCredentialPrincipalChange(kind CredentialPrincipalKind, triggerID int, token string) error
	// FinishCredentialPrincipalChange makes userID the principal if the
	// claim is still this change's.
	FinishCredentialPrincipalChange(kind CredentialPrincipalKind, triggerID int, token string, userID int) error
	// AbortCredentialPrincipalChange releases the claim and leaves the
	// trigger without principal.
	AbortCredentialPrincipalChange(kind CredentialPrincipalKind, triggerID int, token string) error
	// GetTaskCredentialPrincipal returns the principal of the schedule or
	// integration that started the task; ok is false when there is none or
	// a change is in progress.
	GetTaskCredentialPrincipal(task Task) (userID int, ok bool, err error)
}

// GlobalCredentialReference names one Variable Group that references a global
// credential, so an administrator sees what a deletion leaves broken.
type GlobalCredentialReference struct {
	ProjectID       int                         `db:"project_id" json:"project_id"`
	ProjectName     string                      `db:"project_name" json:"project_name"`
	EnvironmentID   int                         `db:"environment_id" json:"environment_id"`
	EnvironmentName string                      `db:"environment_name" json:"environment_name"`
	Name            string                      `db:"name" json:"name"`
	Target          EnvironmentCredentialTarget `db:"target" json:"target"`
}

// GlobalCredentialGrantDependent names one project a deletion removes a grant
// from, whatever the grant's status.
type GlobalCredentialGrantDependent struct {
	ProjectID   int                         `db:"project_id" json:"project_id"`
	ProjectName string                      `db:"project_name" json:"project_name"`
	Status      GlobalCredentialGrantStatus `db:"status" json:"status"`
}

// GlobalCredentialReferenceRepository lists what depends on a global
// credential. *SqlDb implements it; callers obtain it by type assertion so
// db.Store stays unchanged for upstream merges.
type GlobalCredentialReferenceRepository interface {
	GetGlobalCredentialReferences(credentialID int) ([]GlobalCredentialReference, error)
	GetGlobalCredentialGrantDependents(credentialID int) ([]GlobalCredentialGrantDependent, error)
}
