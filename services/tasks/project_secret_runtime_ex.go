package tasks

import (
	"context"
	"errors"
	"sort"

	"github.com/semaphoreui/semaphore/db"
)

// ProjectSecretReader reads a secret a global storage grants the project
// directly. It authorizes the reference against the project's current scopes
// before reading.
type ProjectSecretReader interface {
	ReadProjectSecret(ctx context.Context, projectID int, reference db.GlobalCredentialExternalReference) ([]byte, error)
}

// taskStorageSecretReferences returns the Variable Group references that read
// a secret of a global storage directly, ordered by name.
func (t *TaskRunner) taskStorageSecretReferences() []db.EnvironmentCredential {
	references := make([]db.EnvironmentCredential, 0)
	for _, reference := range t.Environment.Credentials {
		if reference.IsStorageSecret() {
			references = append(references, reference)
		}
	}
	sort.Slice(references, func(left, right int) bool { return references[left].Name < references[right].Name })
	return references
}

// injectProjectSecrets reads each direct secret with the project's grant as
// of now and adds it to the dispatch-local task-secret payload. A secret the
// project may no longer read, or cannot be read, blocks the task; the log
// names the reference, never the location or a value.
func (p *TaskPool) injectProjectSecrets(
	ctx context.Context,
	runner *TaskRunner,
	references []db.EnvironmentCredential,
	injector *taskGlobalCredentialInjector,
) error {
	if len(references) == 0 {
		return nil
	}
	if p.projectSecretReader == nil {
		runner.Log("Global secrets: secrets of global storages cannot be read on this server")
		return errors.New("project secret reader unavailable")
	}
	for _, reference := range references {
		value, err := p.projectSecretReader.ReadProjectSecret(ctx, runner.Task.ProjectID, reference.Secret)
		if err != nil {
			runner.Log("Global secrets: " + reference.Name + " could not be read; check that a global storage still grants it to this project")
			return errors.New("project secret " + reference.Name + " unavailable")
		}
		err = injector.InjectGlobalCredential(ctx, reference.Name, value)
		zeroProjectSecret(value)
		if err != nil {
			runner.Log("Global secrets: " + reference.Name + ": " + err.Error())
			return err
		}
	}
	return nil
}

func zeroProjectSecret(value []byte) {
	for index := range value {
		value[index] = 0
	}
}
