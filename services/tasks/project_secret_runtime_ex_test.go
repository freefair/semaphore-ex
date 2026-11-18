package tasks

import (
	"context"
	"errors"
	"testing"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/pro_interfaces"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type projectSecretReaderStub struct {
	projectIDs []int
	unattended []bool
	refused    map[string]bool
}

func (r *projectSecretReaderStub) ReadProjectSecret(_ context.Context, projectID int, reference db.GlobalCredentialExternalReference, unattended bool) ([]byte, error) {
	r.projectIDs = append(r.projectIDs, projectID)
	r.unattended = append(r.unattended, unattended)
	if r.refused[reference.Field] {
		return nil, errors.New("the secret is not granted to this project")
	}
	return []byte("value-of-" + reference.Field), nil
}

// secretActorStore answers only what the direct-secret authorization asks;
// any other store call panics through the nil embedded interface.
type secretActorStore struct {
	db.Store
	permissions map[int]db.TemplatePermissionContext
	principal   int
	disabled    map[int]bool
}

func (s *secretActorStore) GetTemplatePermissionContext(_ int, _ int, userID int) (db.TemplatePermissionContext, error) {
	permission, ok := s.permissions[userID]
	if !ok {
		return db.TemplatePermissionContext{}, db.ErrNotFound
	}
	return permission, nil
}

func (s *secretActorStore) GetUser(userID int) (db.User, error) {
	return db.User{ID: userID, Disabled: s.disabled[userID]}, nil
}

func (s *secretActorStore) GetTaskViewers(int, int, *int) ([]int, error) {
	return nil, nil
}

func (s *secretActorStore) GetTaskCredentialPrincipal(db.Task) (int, bool, error) {
	return s.principal, s.principal > 0, nil
}

func consumer() db.TemplatePermissionContext {
	return db.TemplatePermissionContext{
		ProjectPermissions:   db.CanListGrantedCredentials | db.CanConsumeGrantedCredentials,
		EffectivePermissions: db.CanRunTemplate,
	}
}

func storageSecret(field string) db.GlobalCredentialExternalReference {
	return db.GlobalCredentialExternalReference{
		Provider: db.GlobalCredentialProviderInfisical, ProviderID: db.GlobalSecretStorageProviderID(2),
		Mount: "infra", Environment: "prod", Path: "apps/web", Field: field,
	}
}

func storageSecretRunner(pool *TaskPool, userID *int) *TaskRunner {
	return &TaskRunner{
		Task: db.Task{ID: 3, ProjectID: 4, TemplateID: 5, UserID: userID},
		Environment: db.Environment{Credentials: []db.EnvironmentCredential{
			{Name: "DB_PASSWORD", Target: db.EnvironmentCredentialTargetEnv, Secret: storageSecret("DB_PASSWORD")},
		}},
		pool: pool,
	}
}

func TestResolveTaskGlobalCredentialsReadsStorageSecretsWithTheProjectGrant(t *testing.T) {
	resolver := &taskCredentialBindingRecorder{}
	reader := &projectSecretReaderStub{}
	store := &secretActorStore{permissions: map[int]db.TemplatePermissionContext{7: consumer()}}
	pool := &TaskPool{store: store, globalCredentialResolver: resolver, projectSecretReader: reader, logger: make(chan logRecord, 4)}
	starter := 7
	runner := storageSecretRunner(pool, &starter)
	runner.Environment.Credentials = append(runner.Environment.Credentials,
		db.EnvironmentCredential{Name: "license_key", Target: db.EnvironmentCredentialTargetVar, CredentialID: 7})

	merged, err := pool.ResolveTaskGlobalCredentials(context.Background(), runner, nil, `{"survey":"kept"}`)

	require.NoError(t, err)
	assert.Equal(t, []int{4}, reader.projectIDs, "the secret is read for the task's project")
	assert.Equal(t, []bool{false}, reader.unattended, "a person started the task")
	assert.Equal(t, []pro_interfaces.GlobalCredentialTaskBinding{{CredentialID: 7, Target: "license_key"}}, resolver.bindings,
		"a storage secret is not a credential binding")
	assert.JSONEq(t, `{"survey":"kept","DB_PASSWORD":"value-of-DB_PASSWORD","license_key":"value-of-license_key"}`, merged)
	assert.ElementsMatch(t, []string{"DB_PASSWORD", "license_key"}, runner.GlobalCredentialBindingTargets(), "storage secrets are redacted too")

	runner.SetTaskCredentialRedaction(merged)
	runner.Log("output contains value-of-DB_PASSWORD")
	record := <-pool.logger
	assert.NotContains(t, record.output, "value-of-DB_PASSWORD")
}

func TestStorageSecretsFollowTheActorRulesOfGlobalCredentials(t *testing.T) {
	starter, runnerOnly := 7, 8
	tests := []struct {
		name           string
		userID         *int
		principal      int
		disabled       bool
		wantRead       bool
		wantUnattended bool
	}{
		{name: "starter who may consume", userID: &starter, wantRead: true},
		{name: "starter who may only run the template", userID: &runnerOnly},
		{name: "schedule with a consuming principal", principal: starter, wantRead: true, wantUnattended: true},
		{name: "schedule without a principal"},
		{name: "schedule whose principal is disabled", principal: starter, disabled: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := &projectSecretReaderStub{}
			store := &secretActorStore{
				permissions: map[int]db.TemplatePermissionContext{
					starter:    consumer(),
					runnerOnly: {EffectivePermissions: db.CanRunTemplate},
				},
				principal: tt.principal,
				disabled:  map[int]bool{starter: tt.disabled},
			}
			pool := &TaskPool{store: store, projectSecretReader: reader, logger: make(chan logRecord, 4)}

			_, err := pool.ResolveTaskGlobalCredentials(context.Background(), storageSecretRunner(pool, tt.userID), nil, "")

			if !tt.wantRead {
				assert.Error(t, err)
				assert.Empty(t, reader.projectIDs, "nothing is read for an actor who may not consume")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, []bool{tt.wantUnattended}, reader.unattended)
		})
	}
}

func TestResolveTaskGlobalCredentialsBlocksUnreadableStorageSecrets(t *testing.T) {
	starter := 7
	tests := []struct {
		name   string
		reader ProjectSecretReader
		survey string
	}{
		{"no longer granted", &projectSecretReaderStub{refused: map[string]bool{"DB_PASSWORD": true}}, ""},
		{"no reader on this server", nil, ""},
		{"survey answer of the same name", &projectSecretReaderStub{}, `{"DB_PASSWORD":"survey"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &secretActorStore{permissions: map[int]db.TemplatePermissionContext{starter: consumer()}}
			pool := &TaskPool{store: store, projectSecretReader: tt.reader, logger: make(chan logRecord, 4)}
			if tt.reader == nil {
				pool.projectSecretReader = nil
			}
			merged, err := pool.ResolveTaskGlobalCredentials(context.Background(), storageSecretRunner(pool, &starter), nil, tt.survey)
			assert.Error(t, err)
			assert.Empty(t, merged)
			record := <-pool.logger
			assert.NotContains(t, record.output, "infra", "the log names the reference, not the location")
		})
	}
}

func TestLocalExecutorDeliversStorageSecretsLikeCredentials(t *testing.T) {
	executor := &LocalExecutor{
		Template: db.Template{App: db.AppTerraform},
		Environment: db.Environment{Credentials: []db.EnvironmentCredential{
			{Name: "DB_PASSWORD", Target: db.EnvironmentCredentialTargetEnv, Secret: storageSecret("DB_PASSWORD")},
			{Name: "license", Target: db.EnvironmentCredentialTargetVar, Secret: storageSecret("LICENSE")},
		}},
		Secret: `{"DB_PASSWORD":"db","license":"lic"}`,
	}
	vars, err := executor.credentialEnvVars()
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"DB_PASSWORD=db", "TF_VAR_license=lic"}, vars)
}
