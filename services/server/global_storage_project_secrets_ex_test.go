package server

import (
	"context"
	"testing"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/pkg/infisicalpam/pamtest"
	"github.com/semaphoreui/semaphore/pro_interfaces"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGlobalSecretStorageServiceValidatesProjectScopes(t *testing.T) {
	store, service, _ := newGlobalStorageFixture(t)
	project, err := store.CreateProject(db.Project{Name: "scoped project"})
	require.NoError(t, err)
	params := func() db.MapStringAnyField {
		return db.MapStringAnyField{"url": "https://app.infisical.com", "client_id": "client-id",
			"secret_scopes": []any{map[string]any{"project_id": "infra", "environment": "prod", "path": "apps"}}}
	}
	create := func(name string, projects []db.GlobalSecretStorageSecretProject) (db.GlobalSecretStorage, error) {
		return service.Create(db.GlobalSecretStorage{Name: name, Type: db.SecretStorageTypeInfisical, Secret: "s", Params: params(), SecretProjects: projects})
	}

	created, err := create("inside", []db.GlobalSecretStorageSecretProject{{ProjectID: project.ID, Scopes: []db.GlobalSecretStorageScope{
		{ProjectID: "infra", Environment: "prod", Path: "/apps/web/"},
	}}})
	require.NoError(t, err)
	assert.Equal(t, []db.GlobalSecretStorageSecretProject{{ProjectID: project.ID, Scopes: []db.GlobalSecretStorageScope{
		{ProjectID: "infra", Environment: "prod", Path: "apps/web"},
	}}}, created.SecretProjects, "project scope folders are normalized")

	for name, projects := range map[string][]db.GlobalSecretStorageSecretProject{
		"wider than the storage": {{ProjectID: project.ID, Scopes: []db.GlobalSecretStorageScope{{ProjectID: "infra", Environment: "prod"}}}},
		"other environment":      {{ProjectID: project.ID, Scopes: []db.GlobalSecretStorageScope{{ProjectID: "infra", Environment: "dev", Path: "apps"}}}},
		"folder name prefix":     {{ProjectID: project.ID, Scopes: []db.GlobalSecretStorageScope{{ProjectID: "infra", Environment: "prod", Path: "applications"}}}},
		"no scopes":              {{ProjectID: project.ID}},
		"invalid project":        {{ProjectID: 0, Scopes: []db.GlobalSecretStorageScope{{ProjectID: "infra", Environment: "prod", Path: "apps"}}}},
		"project listed twice": {
			{ProjectID: project.ID, Scopes: []db.GlobalSecretStorageScope{{ProjectID: "infra", Environment: "prod", Path: "apps"}}},
			{ProjectID: project.ID, Scopes: []db.GlobalSecretStorageScope{{ProjectID: "infra", Environment: "prod", Path: "apps/web"}}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := create("refused "+name, projects)
			assert.Error(t, err)
		})
	}
}

func TestProjectSecretSourceServiceReadsOnlyInsideTheProjectScopes(t *testing.T) {
	fake := pamtest.Start(t, pamtest.Options{Secrets: map[string]pamtest.FakeSecret{
		pamtest.SecretKey("proj-1", "prod", "/apps/web", "DB_PASSWORD"):     {Value: "web-value", Version: 1},
		pamtest.SecretKey("proj-1", "prod", "/apps/billing", "DB_PASSWORD"): {Value: "billing-value", Version: 1},
	}})
	store, service, encryption := newGlobalStorageFixture(t)
	granted, err := store.CreateProject(db.Project{Name: "granted"})
	require.NoError(t, err)
	other, err := store.CreateProject(db.Project{Name: "other"})
	require.NoError(t, err)
	storage, err := service.Create(db.GlobalSecretStorage{
		Name: "Shared", Type: db.SecretStorageTypeInfisical, Secret: pamtest.ClientSecret,
		Params: infisicalParams(fake.URL(), fake.APICACert),
		SecretProjects: []db.GlobalSecretStorageSecretProject{{ProjectID: granted.ID, Scopes: []db.GlobalSecretStorageScope{
			{ProjectID: "proj-1", Environment: "prod", Path: "apps/web"},
		}}},
	})
	require.NoError(t, err)
	router := NewGlobalCredentialProviderRouter(nil, store, encryption, nil)
	sources := NewProjectSecretSourceService(store, NewSecretBrowseService(store, store, store, encryption, nil), router)
	reference := func(path string) db.GlobalCredentialExternalReference {
		return db.GlobalCredentialExternalReference{
			Provider: db.GlobalCredentialProviderInfisical, ProviderID: db.GlobalSecretStorageProviderID(storage.ID),
			Mount: "proj-1", Environment: "prod", Path: path, Field: "DB_PASSWORD",
		}
	}

	t.Run("the granted project lists the storage with its own scopes", func(t *testing.T) {
		listed, err := sources.ListProjectSecretSources(granted.ID)
		require.NoError(t, err)
		assert.Equal(t, []ProjectSecretSource{{
			Provider: "infisical", ProviderID: db.GlobalSecretStorageProviderID(storage.ID), Name: "Shared", Source: "database",
			Scopes: []db.GlobalSecretStorageScope{{ProjectID: "proj-1", Environment: "prod", Path: "apps/web"}}, Unattended: false,
		}}, listed)
		none, err := sources.ListProjectSecretSources(other.ID)
		require.NoError(t, err)
		assert.Empty(t, none)
	})

	t.Run("reads inside the project scope", func(t *testing.T) {
		value, err := sources.ReadProjectSecret(context.Background(), granted.ID, reference("apps/web"), false)
		require.NoError(t, err)
		assert.Equal(t, "web-value", string(value))
	})

	t.Run("refuses outside the project scope, other projects and wrong providers", func(t *testing.T) {
		_, err := sources.ReadProjectSecret(context.Background(), granted.ID, reference("apps/billing"), false)
		assert.ErrorIs(t, err, ErrProjectSecretNotGranted, "inside the storage scope but outside the project's")
		_, err = sources.ReadProjectSecret(context.Background(), other.ID, reference("apps/web"), false)
		assert.ErrorIs(t, err, ErrProjectSecretNotGranted)
		wrongProvider := reference("apps/web")
		wrongProvider.Provider = "vault"
		assert.ErrorIs(t, sources.AuthorizeProjectSecret(granted.ID, wrongProvider), ErrProjectSecretNotGranted)
		configured := reference("apps/web")
		configured.ProviderID = "primary"
		assert.ErrorIs(t, sources.AuthorizeProjectSecret(granted.ID, configured), ErrProjectSecretNotGranted)
	})

	t.Run("schedules and integrations need the unattended grant", func(t *testing.T) {
		_, err := sources.ReadProjectSecret(context.Background(), granted.ID, reference("apps/web"), true)
		assert.ErrorIs(t, err, ErrProjectSecretNotGranted)
		current, err := store.GetGlobalSecretStorage(storage.ID)
		require.NoError(t, err)
		current.SecretProjects[0].Unattended = true
		_, err = store.UpdateGlobalSecretStorage(current, current.Revision)
		require.NoError(t, err)
		value, err := sources.ReadProjectSecret(context.Background(), granted.ID, reference("apps/web"), true)
		require.NoError(t, err)
		assert.Equal(t, "web-value", string(value))
	})

	t.Run("narrowing the storage narrows the project", func(t *testing.T) {
		current, err := store.GetGlobalSecretStorage(storage.ID)
		require.NoError(t, err)
		current.Params["secret_scopes"] = []any{map[string]any{"project_id": "proj-1", "environment": "prod", "path": "apps/billing"}}
		// Written below the service: a stored state whose project scope no
		// longer lies inside the storage's scopes.
		_, err = store.UpdateGlobalSecretStorage(current, current.Revision)
		require.NoError(t, err)
		_, err = sources.ReadProjectSecret(context.Background(), granted.ID, reference("apps/web"), false)
		assert.ErrorIs(t, err, ErrProjectSecretNotGranted)
		listed, err := sources.ListProjectSecretSources(granted.ID)
		require.NoError(t, err)
		assert.Empty(t, listed)
	})
}

type scopeRecordingBrowse struct {
	SecretBrowseService
	scopes []db.GlobalSecretStorageScope
}

func (b *scopeRecordingBrowse) BrowseGlobalStorageWithin(_ context.Context, _ int, _ pro_interfaces.SecretBrowseLocation, scopes []db.GlobalSecretStorageScope) ([]pro_interfaces.SecretBrowseNode, error) {
	b.scopes = scopes
	return []pro_interfaces.SecretBrowseNode{}, nil
}

func TestProjectSecretSourceServiceBrowsesWithTheProjectScopes(t *testing.T) {
	store, service, _ := newGlobalStorageFixture(t)
	project, err := store.CreateProject(db.Project{Name: "browsing"})
	require.NoError(t, err)
	storage, err := service.Create(db.GlobalSecretStorage{
		Name: "Shared", Type: db.SecretStorageTypeInfisical, Secret: "s", Params: infisicalParams("https://app.infisical.com", nil),
		SecretProjects: []db.GlobalSecretStorageSecretProject{{ProjectID: project.ID, Scopes: []db.GlobalSecretStorageScope{
			{ProjectID: "proj-1", Environment: "prod", Path: "apps/web"},
		}}},
	})
	require.NoError(t, err)
	browse := &scopeRecordingBrowse{}
	sources := NewProjectSecretSourceService(store, browse, nil)

	_, err = sources.BrowseProjectSecretSource(context.Background(), project.ID, db.GlobalSecretStorageProviderID(storage.ID), pro_interfaces.SecretBrowseLocation{})
	require.NoError(t, err)
	assert.Equal(t, []db.GlobalSecretStorageScope{{ProjectID: "proj-1", Environment: "prod", Path: "apps/web"}}, browse.scopes)

	_, err = sources.BrowseProjectSecretSource(context.Background(), project.ID+1, db.GlobalSecretStorageProviderID(storage.ID), pro_interfaces.SecretBrowseLocation{})
	assert.ErrorIs(t, err, ErrProjectSecretNotGranted, "another project cannot browse the storage")
}

// revokingReader removes the project's grant while the store answers, as a
// concurrent administrator would.
type revokingReader struct {
	revoke func()
}

func (r revokingReader) ResolveGlobalCredentialExternal(context.Context, db.GlobalCredentialExternalReference) (pro_interfaces.GlobalCredentialExternalResult, error) {
	r.revoke()
	return pro_interfaces.GlobalCredentialExternalResult{Value: []byte("late-value")}, nil
}

func TestProjectSecretSourceServiceDropsAReadWhoseGrantEndedMeanwhile(t *testing.T) {
	store, service, _ := newGlobalStorageFixture(t)
	project, err := store.CreateProject(db.Project{Name: "racing"})
	require.NoError(t, err)
	storage, err := service.Create(db.GlobalSecretStorage{
		Name: "Shared", Type: db.SecretStorageTypeInfisical, Secret: "s", Params: infisicalParams("https://app.infisical.com", nil),
		SecretProjects: []db.GlobalSecretStorageSecretProject{{ProjectID: project.ID, Scopes: []db.GlobalSecretStorageScope{
			{ProjectID: "proj-1", Environment: "prod", Path: "apps/web"},
		}}},
	})
	require.NoError(t, err)
	reader := revokingReader{revoke: func() {
		current, err := store.GetGlobalSecretStorage(storage.ID)
		require.NoError(t, err)
		current.SecretProjects = nil
		_, err = store.UpdateGlobalSecretStorage(current, current.Revision)
		require.NoError(t, err)
	}}
	sources := NewProjectSecretSourceService(store, nil, reader)

	value, err := sources.ReadProjectSecret(context.Background(), project.ID, db.GlobalCredentialExternalReference{
		Provider: db.GlobalCredentialProviderInfisical, ProviderID: db.GlobalSecretStorageProviderID(storage.ID),
		Mount: "proj-1", Environment: "prod", Path: "apps/web", Field: "DB_PASSWORD",
	}, false)

	assert.ErrorIs(t, err, ErrProjectSecretNotGranted)
	assert.Nil(t, value)
}
