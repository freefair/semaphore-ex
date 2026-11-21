package server

import (
	"encoding/json"
	"testing"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/pkg/infisicalpam/pamtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func globalKeyReference(t *testing.T, storageID int, path string) *string {
	t.Helper()
	encoded, err := json.Marshal(db.GlobalCredentialExternalReference{
		Provider: db.GlobalCredentialProviderInfisical, ProviderID: db.GlobalSecretStorageProviderID(storageID),
		Mount: "proj-1", Environment: "prod", Path: path, Field: "DEPLOY_TOKEN",
	})
	require.NoError(t, err)
	value := string(encoded)
	return &value
}

func TestKeyStoreKeyReadsASecretTheGlobalStorageGrantsTheProject(t *testing.T) {
	fake := pamtest.Start(t, pamtest.Options{Secrets: map[string]pamtest.FakeSecret{
		pamtest.SecretKey("proj-1", "prod", "/apps/web", "DEPLOY_TOKEN"):     {Value: "token-value", Version: 1},
		pamtest.SecretKey("proj-1", "prod", "/apps/billing", "DEPLOY_TOKEN"): {Value: "billing-value", Version: 1},
	}})
	store, storages, _ := newGlobalStorageFixture(t)
	// Wired as in production: the store serves project and global storages.
	encryption := NewAccessKeyEncryptionService(store, store, store, store)
	granted, err := store.CreateProject(db.Project{Name: "granted"})
	require.NoError(t, err)
	other, err := store.CreateProject(db.Project{Name: "other"})
	require.NoError(t, err)
	storage, err := storages.Create(db.GlobalSecretStorage{
		Name: "Shared", Type: db.SecretStorageTypeInfisical, Secret: pamtest.ClientSecret,
		Params: infisicalParams(fake.URL(), fake.APICACert),
		SecretProjects: []db.GlobalSecretStorageSecretProject{{ProjectID: granted.ID, Scopes: []db.GlobalSecretStorageScope{
			{ProjectID: "proj-1", Environment: "prod", Path: "apps/web"},
		}}},
	})
	require.NoError(t, err)
	keys := NewAccessKeyService(store, encryption, store)
	source := db.AccessKeySourceStorageGlobal

	// A key is read without knowing who started the task, so the grant must
	// allow unattended use before a key may read from the storage at all.
	_, err = keys.Create(db.AccessKey{
		Name: "attended only", Type: db.AccessKeyString, ProjectID: &granted.ID,
		SourceStorageType: &source, SourceStorageKey: globalKeyReference(t, storage.ID, "apps/web"),
	})
	require.ErrorContains(t, err, "schedules and integrations")
	unattended, err := store.GetGlobalSecretStorage(storage.ID)
	require.NoError(t, err)
	unattended.SecretProjects[0].Unattended = true
	_, err = store.UpdateGlobalSecretStorage(unattended, unattended.Revision)
	require.NoError(t, err)

	created, err := keys.Create(db.AccessKey{
		Name: "deploy", Type: db.AccessKeyString, ProjectID: &granted.ID, String: "must-not-be-stored",
		SourceStorageType: &source, SourceStorageKey: globalKeyReference(t, storage.ID, "apps/web"),
	})
	require.NoError(t, err)
	assert.Nil(t, created.SourceStorageID)

	stored, err := store.GetAccessKey(granted.ID, created.ID)
	require.NoError(t, err)
	assert.False(t, stored.IsEmpty())
	require.NoError(t, encryption.DeserializeSecret(&stored))
	assert.Equal(t, "token-value", stored.String, "the value is read from the storage at use")

	t.Run("refuses a secret outside the project scope", func(t *testing.T) {
		_, err := keys.Create(db.AccessKey{
			Name: "billing", Type: db.AccessKeyString, ProjectID: &granted.ID,
			SourceStorageType: &source, SourceStorageKey: globalKeyReference(t, storage.ID, "apps/billing"),
		})
		assert.Error(t, err)
	})

	t.Run("refuses a project without a grant", func(t *testing.T) {
		_, err := keys.Create(db.AccessKey{
			Name: "foreign", Type: db.AccessKeyString, ProjectID: &other.ID,
			SourceStorageType: &source, SourceStorageKey: globalKeyReference(t, storage.ID, "apps/web"),
		})
		assert.Error(t, err)
	})

	t.Run("stops reading when the grant ends", func(t *testing.T) {
		current, err := store.GetGlobalSecretStorage(storage.ID)
		require.NoError(t, err)
		current.SecretProjects = nil
		_, err = store.UpdateGlobalSecretStorage(current, current.Revision)
		require.NoError(t, err)
		again, err := store.GetAccessKey(granted.ID, created.ID)
		require.NoError(t, err)
		err = encryption.DeserializeSecret(&again)
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "apps/web", "the error carries no location")
		assert.Empty(t, again.String)
	})
}
