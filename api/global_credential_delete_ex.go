package api

import (
	"net/http"
	"strconv"

	"github.com/semaphoreui/semaphore/api/helpers"
	"github.com/semaphoreui/semaphore/db"
)

// GlobalCredentialDependentsDTO lists what deleting a global credential
// affects: the grants it removes and the Variable Group references it leaves
// broken.
type GlobalCredentialDependentsDTO struct {
	Grants     []db.GlobalCredentialGrantDependent `json:"grants"`
	References []db.GlobalCredentialReference      `json:"references"`
}

// GlobalCredentialDeleteController serves the confirmation of a deletion. It
// is separate from GlobalCredentialController because the dependents are read
// from the store directly; the service facade stays unchanged.
type GlobalCredentialDeleteController struct {
	credentials *GlobalCredentialController
	repository  db.GlobalCredentialReferenceRepository
}

func NewGlobalCredentialDeleteController(credentials *GlobalCredentialController, repository db.GlobalCredentialReferenceRepository) *GlobalCredentialDeleteController {
	return &GlobalCredentialDeleteController{credentials: credentials, repository: repository}
}

func (c *GlobalCredentialDeleteController) Dependents(w http.ResponseWriter, r *http.Request) {
	id, ok := globalCredentialID(w, r, "credential_id")
	if !ok {
		return
	}
	if _, ok = globalCredentialQuery(w, r); !ok {
		return
	}
	if _, err := c.credentials.service.GetGlobalCredential(r.Context(), id); err != nil {
		c.credentials.write(w, http.StatusOK, nil, err)
		return
	}
	grants, err := c.repository.GetGlobalCredentialGrantDependents(id)
	if err != nil {
		helpers.WriteError(w, err)
		return
	}
	references, err := c.repository.GetGlobalCredentialReferences(id)
	if err != nil {
		helpers.WriteError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, GlobalCredentialDependentsDTO{Grants: grants, References: references})
}

// Delete removes the credential together with its grants. The caller confirms
// by sending the credential's current name; a mismatch is refused before
// anything changes, so a stale or mistyped confirmation cannot delete.
func (c *GlobalCredentialDeleteController) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := globalCredentialID(w, r, "credential_id")
	if !ok {
		return
	}
	query, ok := globalCredentialQuery(w, r, "expected_revision", "confirm_name")
	if !ok {
		return
	}
	revision, err := strconv.Atoi(query.Get("expected_revision"))
	if err != nil || revision <= 0 {
		helpers.WriteErrorStatus(w, "Invalid global credential revision", http.StatusBadRequest)
		return
	}
	credential, err := c.credentials.service.GetGlobalCredential(r.Context(), id)
	if err != nil {
		c.credentials.write(w, http.StatusNoContent, nil, err)
		return
	}
	if query.Get("confirm_name") != credential.DisplayName {
		helpers.WriteErrorStatus(w, "Type the credential's name to confirm the deletion", http.StatusBadRequest)
		return
	}
	err = c.credentials.service.DeleteGlobalCredential(r.Context(), helpers.UserFromContext(r).ID, id, revision)
	c.credentials.write(w, http.StatusNoContent, nil, err)
}
