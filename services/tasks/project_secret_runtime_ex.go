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
	ReadProjectSecret(ctx context.Context, projectID int, reference db.GlobalCredentialExternalReference, unattended bool) ([]byte, error)
}

// projectSecretActor returns the user a task's direct secrets are read for:
// the person who started it, or for schedules and integrations the principal
// who answers for them. unattended reports the latter. 0 means nobody may.
func (p *TaskPool) projectSecretActor(task db.Task) (actorID int, unattended bool) {
	if task.UserID != nil && *task.UserID > 0 {
		return *task.UserID, false
	}
	principals, ok := p.store.(interface {
		GetTaskCredentialPrincipal(task db.Task) (userID int, ok bool, err error)
	})
	if !ok {
		return 0, true
	}
	userID, found, err := principals.GetTaskCredentialPrincipal(task)
	if err != nil || !found {
		return 0, true
	}
	// A disabled user answers for nothing.
	user, err := p.store.GetUser(userID)
	if err != nil || user.Disabled {
		return 0, true
	}
	return userID, true
}

// authorizeProjectSecretActor applies the rule global credentials follow: the
// actor may run the template and consume granted secrets.
func (p *TaskPool) authorizeProjectSecretActor(task db.Task, actorID int) bool {
	if actorID <= 0 {
		return false
	}
	permission, err := p.store.GetTemplatePermissionContext(task.ProjectID, task.TemplateID, actorID)
	return err == nil && permission.EffectivePermissions.Can(db.CanRunTemplate) &&
		permission.ProjectPermissions.Can(db.CanConsumeGrantedCredentials)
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
	actorID, unattended := p.projectSecretActor(runner.Task)
	if !p.authorizeProjectSecretActor(runner.Task, actorID) {
		runner.Log("Global secrets: whoever runs this task may not use the secrets of global storages; they need the permissions to run the template and to consume granted credentials")
		return errors.New("project secret actor not permitted")
	}
	for _, reference := range references {
		value, err := p.projectSecretReader.ReadProjectSecret(ctx, runner.Task.ProjectID, reference.Secret, unattended)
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
