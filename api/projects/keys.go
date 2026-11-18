package projects

import (
	"errors"
	"fmt"
	"github.com/semaphoreui/semaphore/api/helpers"
	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/services/audit"
	"github.com/semaphoreui/semaphore/services/server"
	"net/http"
)

type KeyController struct {
	accessKeyService server.AccessKeyService
}

func NewKeyController(
	accessKeyService server.AccessKeyService,
) *KeyController {
	return &KeyController{
		accessKeyService: accessKeyService,
	}
}

// KeyMiddleware ensures a key exists and loads it to the context
func KeyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		project := helpers.GetFromContext(r, "project").(db.Project)
		keyID, ok := helpers.GetIntParamOrAbort("key_id", w, r)
		if !ok {
			return
		}

		key, err := helpers.Store(r).GetAccessKey(project.ID, keyID)

		if err != nil {
			helpers.WriteError(w, err)
			return
		}

		// Task-bound survey-secret keys are internal: they must not be
		// readable or mutable through the generic key endpoints.
		if key.Owner == db.AccessKeyTaskSecret {
			helpers.WriteError(w, db.ErrNotFound)
			return
		}

		r = helpers.SetContextValue(r, "accessKey", key)
		next.ServeHTTP(w, r)
	})
}

func GetKeyRefs(w http.ResponseWriter, r *http.Request) {
	key := helpers.GetFromContext(r, "accessKey").(db.AccessKey)
	refs, err := helpers.Store(r).GetAccessKeyRefs(*key.ProjectID, key.ID)
	if err != nil {
		helpers.WriteError(w, err)
		return
	}

	helpers.WriteJSON(w, http.StatusOK, refs)
}

// GetKeys retrieves sorted keys from the database
func GetKeys(w http.ResponseWriter, r *http.Request) {
	if key := helpers.GetFromContext(r, "accessKey"); key != nil {
		k := key.(db.AccessKey)
		server.ExposeRuntimeSecretReference(&k)
		helpers.WriteJSON(w, http.StatusOK, accessKeyReadDTOFor(r, k))
		return
	}

	project := helpers.GetFromContext(r, "project").(db.Project)
	var keys []db.AccessKey

	keys, err := helpers.Store(r).GetAccessKeys(project.ID, db.GetAccessKeyOptions{}, helpers.QueryParams(r.URL))

	if err != nil {
		helpers.WriteError(w, err)
		return
	}
	response := make([]accessKeyReadDTO, 0, len(keys))
	for index := range keys {
		server.ExposeRuntimeSecretReference(&keys[index])
		response = append(response, accessKeyReadDTOFor(r, keys[index]))
	}

	helpers.WriteJSON(w, http.StatusOK, response)
}

// AddKey adds a new key to the database
func (c *KeyController) AddKey(w http.ResponseWriter, r *http.Request) {
	project := helpers.GetFromContext(r, "project").(db.Project)
	var key db.AccessKey

	if !helpers.Bind(w, r, &key) {
		return
	}

	if key.ProjectID == nil || *key.ProjectID != project.ID {
		helpers.WriteJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Project ID in body and URL must be the same",
		})
		return
	}
	if key.GenerateSSHKey {
		helpers.WriteJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Generated SSH keys must use the dedicated generation action",
		})
		return
	}

	// Plain cannot be passed via a request
	key.Plain = nil
	key.IgnorePlain = true
	key.Synchronized = false

	// Task-bound survey-secret keys are created internally at task start only.
	if key.Owner == db.AccessKeyTaskSecret {
		helpers.WriteJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Invalid key owner",
		})
		return
	}

	if !key.Type.IsValid() {
		helpers.WriteJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Invalid key type",
		})
		return
	}
	if !requireGlobalStorageKeyPermission(w, r, key) {
		return
	}

	//if err := key.Validate(true); err != nil {
	//	helpers.WriteJSON(w, http.StatusBadRequest, map[string]string{
	//		"error": err.Error(),
	//	})
	//	return
	//}

	newKey, err := c.accessKeyService.Create(key)

	if err != nil {
		helpers.WriteError(w, err)
		return
	}

	helpers.EventLog(r, helpers.EventLogCreate, helpers.EventLogItem{
		UserID:      helpers.UserFromContext(r).ID,
		ProjectID:   *newKey.ProjectID,
		ObjectType:  db.EventKey,
		ObjectID:    newKey.ID,
		Description: fmt.Sprintf("Access Key %s created", key.Name),
	})

	helpers.Audit(r).Record(r.Context(), audit.Event{
		Kind:      audit.SecretCredentialCreate,
		Target:    audit.ResourceTarget(audit.TargetCredential, newKey.ID, key.Name),
		ProjectID: *newKey.ProjectID,
		Metadata:  audit.CredentialMetadata{Type: string(key.Type)},
	})

	// Reload key to drop sensitive fields
	key, err = helpers.Store(r).GetAccessKey(*newKey.ProjectID, newKey.ID)
	if err != nil {
		helpers.WriteError(w, err)
		return
	}
	server.ExposeRuntimeSecretReference(&key)

	helpers.WriteJSON(w, http.StatusCreated, accessKeyReadDTOFrom(key))
}

// UpdateKey updates key in database
// nolint: gocyclo
func (c *KeyController) UpdateKey(w http.ResponseWriter, r *http.Request) {
	var key db.AccessKey
	oldKey := helpers.GetFromContext(r, "accessKey").(db.AccessKey)

	if !helpers.Bind(w, r, &key) {
		return
	}

	// access key ID and project ID in the body and the path must be the same
	if key.ID != oldKey.ID {
		helpers.WriteJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Access key id in URL and in body must be the same",
		})
		return
	}

	if oldKey.ProjectID == nil || key.ProjectID == nil || *key.ProjectID != *oldKey.ProjectID {
		helpers.WriteJSON(w, http.StatusBadRequest, map[string]string{
			"error": "You can not move access key to other project",
		})
		return
	}
	if key.GenerateSSHKey {
		helpers.WriteJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Generated SSH keys must use the dedicated rotation action",
		})
		return
	}
	if key.OverrideSecret {
		if _, generated := server.ParseGeneratedSSHKeyMetadata(oldKey.Plain); generated {
			helpers.WriteJSON(w, http.StatusBadRequest, map[string]string{
				"error": "Generated SSH keys must be replaced with the explicit rotate action",
			})
			return
		}
	}

	// The type is stored only together with the secret, but it is checked
	// unconditionally: the audit event below reports it and a client has no
	// reason to send a type the server cannot store.
	if !key.Type.IsValid() {
		helpers.WriteJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Invalid key type",
		})
		return
	}

	if key.OverrideSecret && !requireGlobalStorageKeyPermission(w, r, key) {
		return
	}

	if oldKey.Synchronized {
		if key.Name != oldKey.Name || key.Type != oldKey.Type {
			helpers.WriteJSON(w, http.StatusBadRequest, map[string]string{
				"error": "Name and type of synchronized key cannot be changed",
			})
			return
		}
	}

	// Plain cannot be passed via a request
	key.Plain = nil
	key.IgnorePlain = true
	key.Synchronized = oldKey.Synchronized

	if err := clearRepositoryCachesForKey(r, key); err != nil {
		helpers.WriteError(w, err)
		return
	}

	err := c.accessKeyService.Update(key)
	if err != nil {
		helpers.WriteError(w, err)
		return
	}

	helpers.EventLog(r, helpers.EventLogUpdate, helpers.EventLogItem{
		UserID:      helpers.UserFromContext(r).ID,
		ProjectID:   *oldKey.ProjectID,
		ObjectType:  db.EventKey,
		ObjectID:    oldKey.ID,
		Description: fmt.Sprintf("Access Key %s updated", key.Name),
	})

	// The type is stored only together with the secret.
	storedType := oldKey.Type
	if key.OverrideSecret {
		storedType = key.Type
	}
	helpers.Audit(r).Record(r.Context(), audit.Event{
		Kind:      audit.SecretCredentialUpdate,
		Target:    audit.ResourceTarget(audit.TargetCredential, oldKey.ID, key.Name),
		ProjectID: *oldKey.ProjectID,
		Metadata:  audit.CredentialMetadata{Type: string(storedType)},
	})

	w.WriteHeader(http.StatusNoContent)
}

// RemoveKey deletes a key from the database
func (c *KeyController) RemoveKey(w http.ResponseWriter, r *http.Request) {
	key := helpers.GetFromContext(r, "accessKey").(db.AccessKey)

	err := c.accessKeyService.Delete(*key.ProjectID, key.ID)
	if errors.Is(err, db.ErrInvalidOperation) {
		helpers.WriteJSON(w, http.StatusBadRequest, map[string]any{
			"error": "Access Key is in use by project settings or templates",
			"inUse": true,
		})
		return
	}

	if err != nil {
		helpers.WriteError(w, err)
		return
	}

	helpers.EventLog(r, helpers.EventLogDelete, helpers.EventLogItem{
		UserID:      helpers.UserFromContext(r).ID,
		ProjectID:   *key.ProjectID,
		ObjectType:  db.EventKey,
		ObjectID:    key.ID,
		Description: fmt.Sprintf("Access Key %s deleted", key.Name),
	})

	helpers.Audit(r).Record(r.Context(), audit.Event{
		Kind:      audit.SecretCredentialDelete,
		Target:    audit.ResourceTarget(audit.TargetCredential, key.ID, key.Name),
		ProjectID: *key.ProjectID,
	})

	w.WriteHeader(http.StatusNoContent)
}
