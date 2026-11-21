package server

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/pkg/common_errors"
	pro "github.com/semaphoreui/semaphore/pro/services/server"
)

// A Key Store key can read its value from a secret that a global secret
// storage grants the key's project directly. The key keeps only the
// value-free reference; every read authorizes it against the project's
// current scopes.

func decodeGlobalStorageKeyReference(key *db.AccessKey) (db.GlobalCredentialExternalReference, error) {
	var reference db.GlobalCredentialExternalReference
	if key == nil || key.SourceStorageKey == nil || json.Unmarshal([]byte(*key.SourceStorageKey), &reference) != nil {
		return reference, common_errors.NewValidationError("choose a secret of a global storage")
	}
	if err := db.ValidateGlobalStorageSecretReference(reference); err != nil {
		return reference, err
	}
	return reference, nil
}

// normalizeGlobalStorageKeyReference checks that the project may read the
// referenced secret, stores the reference canonically and keeps no value.
func normalizeGlobalStorageKeyReference(key *db.AccessKey, storageRepo db.SecretStorageRepository) error {
	if key.ProjectID == nil {
		return common_errors.NewValidationError("a key that reads a global storage belongs to a project")
	}
	reference, err := decodeGlobalStorageKeyReference(key)
	if err != nil {
		return err
	}
	repo, ok := storageRepo.(db.GlobalSecretStorageRepository)
	if !ok {
		return common_errors.NewValidationError("the secret is not granted to this project")
	}
	sources := NewProjectSecretSourceService(repo, nil, nil)
	if sources.AuthorizeProjectSecret(*key.ProjectID, reference) != nil {
		return common_errors.NewValidationError("the secret is not granted to this project")
	}
	// A key is read without knowing who started the task, so it reads as
	// unattended use; a key that could never be read is refused here.
	if sources.AuthorizeUnattendedProjectSecret(*key.ProjectID, reference) != nil {
		return common_errors.NewValidationError("Key Store keys need a grant that allows schedules and integrations")
	}
	encoded, err := json.Marshal(reference)
	if err != nil {
		return err
	}
	canonical := string(encoded)
	key.SourceStorageKey = &canonical
	key.SourceStorageID = nil
	key.String = ""
	key.LoginPassword = db.LoginPassword{}
	key.SshKey = db.SshKey{}
	key.Secret = nil
	return nil
}

type globalStorageKeyDeserializer struct {
	storages   db.SecretStorageRepository
	encryption AccessKeyEncryptionService
}

func newGlobalStorageKeyDeserializer(storages db.SecretStorageRepository, encryption AccessKeyEncryptionService) AccessKeyDeserializer {
	return &globalStorageKeyDeserializer{storages: storages, encryption: encryption}
}

func (d *globalStorageKeyDeserializer) SerializeSecret(*db.AccessKey) error {
	return ErrReadOnlyStorage
}

func (d *globalStorageKeyDeserializer) DeleteSecret(*db.AccessKey) error {
	return ErrReadOnlyStorage
}

// DeserializeSecret reads the referenced secret with the storage's
// credential. Errors never carry the reference or a provider message.
func (d *globalStorageKeyDeserializer) DeserializeSecret(key *db.AccessKey) (string, error) {
	unavailable := errors.New("the secret of the global storage could not be read")
	reference, err := decodeGlobalStorageKeyReference(key)
	if err != nil || key.ProjectID == nil {
		return "", unavailable
	}
	repo, ok := d.storages.(db.GlobalSecretStorageRepository)
	if !ok {
		return "", unavailable
	}
	reader := NewProjectSecretSourceService(repo, nil,
		NewGlobalCredentialProviderRouter(nil, repo, d.encryption, pro.NewGlobalKVStore()))
	// Key reads have no task context, so they are unattended: only a grant
	// that allows schedules and integrations lets them through.
	value, err := reader.ReadProjectSecret(context.Background(), *key.ProjectID, reference, true)
	if err != nil {
		return "", unavailable
	}
	defer zeroBytes(value)
	return string(value), nil
}
