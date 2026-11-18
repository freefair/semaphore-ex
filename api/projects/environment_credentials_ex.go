package projects

import (
	"errors"
	"net/http"
	"time"

	"github.com/semaphoreui/semaphore/api/helpers"
	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/pkg/common_errors"
	"github.com/semaphoreui/semaphore/services/server"
)

// validateEnvironmentCredentialChanges checks the references a request adds
// or changes. Unchanged references are not re-validated, so a Variable Group
// stays editable after a grant expires; the task is still blocked at dispatch
// because the resolver authorizes every use again.
func validateEnvironmentCredentialChanges(r *http.Request, env db.Environment, previous []db.EnvironmentCredential) (int, error) {
	if err := db.ValidateEnvironmentCredentials(env.Credentials); err != nil {
		return http.StatusBadRequest, err
	}
	unchanged := make(map[db.EnvironmentCredential]struct{}, len(previous))
	for _, reference := range previous {
		unchanged[reference] = struct{}{}
	}
	var changed []db.EnvironmentCredential
	for _, reference := range env.Credentials {
		if _, ok := unchanged[reference]; !ok {
			changed = append(changed, reference)
		}
	}
	if len(changed) == 0 {
		return http.StatusOK, nil
	}

	// Adding a reference prepares the use of the value, so it needs the same
	// project permission a user needs to consume the credential in a task.
	// Unattended tasks (schedules, integrations) check no user at dispatch;
	// this check is what ties their references to an authorized person.
	user := helpers.UserFromContext(r)
	permissions, _ := helpers.GetFromContext(r, "permissions").(db.ProjectUserPermission)
	if user == nil || (!user.Admin && !permissions.Can(db.CanListGrantedCredentials|db.CanConsumeGrantedCredentials)) {
		return http.StatusForbidden, errors.New("referencing global credentials requires the permissions to list and consume granted credentials")
	}

	store := helpers.Store(r)
	now := time.Now().UTC()
	for _, reference := range changed {
		if reference.IsStorageSecret() {
			// A direct secret must lie inside the scopes a global storage
			// grants this project now; dispatch checks them again.
			repo, ok := store.(db.GlobalSecretStorageRepository)
			if !ok || server.NewProjectSecretSourceService(repo, nil, nil).AuthorizeProjectSecret(env.ProjectID, reference.Secret) != nil {
				return http.StatusBadRequest, common_errors.NewValidationError("the secret for " + reference.Name + " is not granted to this project")
			}
			continue
		}
		credential, err := store.GetGlobalCredential(reference.CredentialID)
		if err != nil {
			return http.StatusBadRequest, common_errors.NewValidationError("global credential for " + reference.Name + " is not granted to this project")
		}
		grant, err := store.GetGlobalCredentialGrantForProject(credential.ID, env.ProjectID)
		if err != nil || !grant.IsEffectiveAt(env.ProjectID, db.GlobalCredentialGrantOperationReference|db.GlobalCredentialGrantOperationConsume, credential.Enabled, now) {
			return http.StatusBadRequest, common_errors.NewValidationError("global credential for " + reference.Name + " is not granted to this project")
		}
	}
	return http.StatusOK, nil
}

// writeEnvironmentCredentialError answers a rejected reference change. The
// message names the reference, never the credential's value or provider path.
func writeEnvironmentCredentialError(w http.ResponseWriter, status int, err error) {
	helpers.WriteJSON(w, status, map[string]string{"error": err.Error()})
}
