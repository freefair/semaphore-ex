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
	refused    map[string]bool
}

func (r *projectSecretReaderStub) ReadProjectSecret(_ context.Context, projectID int, reference db.GlobalCredentialExternalReference) ([]byte, error) {
	r.projectIDs = append(r.projectIDs, projectID)
	if r.refused[reference.Field] {
		return nil, errors.New("the secret is not granted to this project")
	}
	return []byte("value-of-" + reference.Field), nil
}

func storageSecret(field string) db.GlobalCredentialExternalReference {
	return db.GlobalCredentialExternalReference{
		Provider: db.GlobalCredentialProviderInfisical, ProviderID: db.GlobalSecretStorageProviderID(2),
		Mount: "infra", Environment: "prod", Path: "apps/web", Field: field,
	}
}

func TestResolveTaskGlobalCredentialsReadsStorageSecretsWithTheProjectGrant(t *testing.T) {
	resolver := &taskCredentialBindingRecorder{}
	reader := &projectSecretReaderStub{}
	pool := &TaskPool{globalCredentialResolver: resolver, projectSecretReader: reader, logger: make(chan logRecord, 4)}
	runner := &TaskRunner{
		Task: db.Task{ID: 3, ProjectID: 4, TemplateID: 5},
		Environment: db.Environment{Credentials: []db.EnvironmentCredential{
			{Name: "DB_PASSWORD", Target: db.EnvironmentCredentialTargetEnv, Secret: storageSecret("DB_PASSWORD")},
			{Name: "license_key", Target: db.EnvironmentCredentialTargetVar, CredentialID: 7},
		}},
		pool: pool,
	}

	merged, err := pool.ResolveTaskGlobalCredentials(context.Background(), runner, nil, `{"survey":"kept"}`)

	require.NoError(t, err)
	assert.Equal(t, []int{4}, reader.projectIDs, "the secret is read for the task's project")
	assert.Equal(t, []pro_interfaces.GlobalCredentialTaskBinding{{CredentialID: 7, Target: "license_key"}}, resolver.bindings,
		"a storage secret is not a credential binding")
	assert.JSONEq(t, `{"survey":"kept","DB_PASSWORD":"value-of-DB_PASSWORD","license_key":"value-of-license_key"}`, merged)
	assert.ElementsMatch(t, []string{"DB_PASSWORD", "license_key"}, runner.GlobalCredentialBindingTargets(), "storage secrets are redacted too")

	runner.SetTaskCredentialRedaction(merged)
	runner.Log("output contains value-of-DB_PASSWORD")
	record := <-pool.logger
	assert.NotContains(t, record.output, "value-of-DB_PASSWORD")
}

func TestResolveTaskGlobalCredentialsBlocksUnreadableStorageSecrets(t *testing.T) {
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
			pool := &TaskPool{projectSecretReader: tt.reader, logger: make(chan logRecord, 4)}
			runner := &TaskRunner{
				Task: db.Task{ID: 3, ProjectID: 4, TemplateID: 5},
				Environment: db.Environment{Credentials: []db.EnvironmentCredential{
					{Name: "DB_PASSWORD", Target: db.EnvironmentCredentialTargetEnv, Secret: storageSecret("DB_PASSWORD")},
				}},
				pool: pool,
			}
			if tt.reader == nil {
				pool.projectSecretReader = nil
			}
			merged, err := pool.ResolveTaskGlobalCredentials(context.Background(), runner, nil, tt.survey)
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
