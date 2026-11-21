package server

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/pkg/common_errors"
	"github.com/semaphoreui/semaphore/pro_interfaces"
)

// A global secret storage can grant projects direct reads of its secrets.
// Each project has its own scopes, and every project scope lies inside one of
// the storage's scopes. A project's secret is read only where both its own
// scopes and the storage's current scopes admit it, so narrowing the storage
// later narrows every project with it.

// normalizeGlobalSecretStorageSecretProjects validates the project grants of
// a storage against the storage's scopes and returns them in project order.
func normalizeGlobalSecretStorageSecretProjects(
	storageType db.SecretStorageType,
	storageScopes []db.GlobalSecretStorageScope,
	projects []db.GlobalSecretStorageSecretProject,
) ([]db.GlobalSecretStorageSecretProject, error) {
	result := make([]db.GlobalSecretStorageSecretProject, 0, len(projects))
	seen := make(map[int]struct{}, len(projects))
	for _, project := range projects {
		if project.ProjectID <= 0 {
			return nil, common_errors.NewValidationError("project IDs are invalid")
		}
		if _, duplicate := seen[project.ProjectID]; duplicate {
			return nil, common_errors.NewValidationError("a project is listed twice for secret reads")
		}
		seen[project.ProjectID] = struct{}{}
		if len(project.Scopes) == 0 {
			return nil, common_errors.NewValidationError("each project needs at least one scope to read secrets")
		}
		if len(project.Scopes) > db.MaxGlobalSecretStorageScopes {
			return nil, common_errors.NewValidationError("too many secret scopes for one project")
		}
		params := db.MapStringAnyField{globalStorageParamScopes: scopesParam(project.Scopes)}
		scopes, err := globalStorageScopes(storageType, params)
		if err != nil {
			return nil, err
		}
		for _, scope := range scopes {
			if !scopeInsideAny(storageScopes, scope) {
				return nil, common_errors.NewValidationError("a project scope must lie inside one of the storage's scopes")
			}
		}
		result = append(result, db.GlobalSecretStorageSecretProject{ProjectID: project.ProjectID, Scopes: scopes, Unattended: project.Unattended})
	}
	sort.Slice(result, func(left, right int) bool { return result[left].ProjectID < result[right].ProjectID })
	return result, nil
}

func scopeInsideAny(outer []db.GlobalSecretStorageScope, inner db.GlobalSecretStorageScope) bool {
	for _, scope := range outer {
		if db.ScopeContains(scope, inner) {
			return true
		}
	}
	return false
}

// EffectiveProjectSecretScopes returns the project's scopes of a storage that
// the storage's current scopes still contain.
func EffectiveProjectSecretScopes(storage db.GlobalSecretStorage, projectID int) []db.GlobalSecretStorageScope {
	storageScopes := GlobalSecretStorageScopes(storage)
	effective := make([]db.GlobalSecretStorageScope, 0)
	for _, project := range storage.SecretProjects {
		if project.ProjectID != projectID {
			continue
		}
		for _, scope := range project.Scopes {
			if scopeInsideAny(storageScopes, scope) {
				effective = append(effective, scope)
			}
		}
	}
	return effective
}

// ProjectSecretSource is one global storage a project may read secrets from,
// as the project's pickers show it: value-free, with the project's scopes.
type ProjectSecretSource struct {
	Provider   string                        `json:"provider"`
	ProviderID string                        `json:"provider_id"`
	Name       string                        `json:"name"`
	Source     string                        `json:"source"`
	Scopes     []db.GlobalSecretStorageScope `json:"scopes"`
	// Unattended tells whether schedules, integrations and Key Store keys
	// may read from the source.
	Unattended bool `json:"unattended"`
}

// ProjectSecretSourceService lists, browses and reads the secrets global
// storages grant to a project.
type ProjectSecretSourceService interface {
	ListProjectSecretSources(projectID int) ([]ProjectSecretSource, error)
	BrowseProjectSecretSource(ctx context.Context, projectID int, providerID string, location pro_interfaces.SecretBrowseLocation) ([]pro_interfaces.SecretBrowseNode, error)
	// AuthorizeProjectSecret checks that the project may read the reference
	// now; it reads nothing.
	AuthorizeProjectSecret(projectID int, reference db.GlobalCredentialExternalReference) error
	// AuthorizeUnattendedProjectSecret also requires the grant's unattended
	// permission, as reads without a starting user do.
	AuthorizeUnattendedProjectSecret(projectID int, reference db.GlobalCredentialExternalReference) error
	// ReadProjectSecret authorizes the reference again and reads its value.
	// unattended reads (schedules, integrations) also need the grant's
	// unattended permission.
	ReadProjectSecret(ctx context.Context, projectID int, reference db.GlobalCredentialExternalReference, unattended bool) ([]byte, error)
}

// ErrProjectSecretNotGranted is returned for every reference the project may
// not read, without saying whether the storage, the grant or a scope is
// missing.
var ErrProjectSecretNotGranted = errors.New("the secret is not granted to this project")

type projectSecretSourceService struct {
	repo   db.GlobalSecretStorageRepository
	browse SecretBrowseService
	reader pro_interfaces.GlobalCredentialExternalAdapter
}

// NewProjectSecretSourceService serves a project's direct secret reads.
// reader resolves references through the global storages (see
// NewGlobalCredentialProviderRouter), which applies the storage's scopes once
// more.
func NewProjectSecretSourceService(repo db.GlobalSecretStorageRepository, browse SecretBrowseService, reader pro_interfaces.GlobalCredentialExternalAdapter) ProjectSecretSourceService {
	return &projectSecretSourceService{repo: repo, browse: browse, reader: reader}
}

func (s *projectSecretSourceService) ListProjectSecretSources(projectID int) ([]ProjectSecretSource, error) {
	storages, err := s.repo.GetGlobalSecretStoragesForProjectSecrets(projectID)
	if err != nil {
		return nil, err
	}
	sources := make([]ProjectSecretSource, 0, len(storages))
	for _, storage := range storages {
		scopes := EffectiveProjectSecretScopes(storage, projectID)
		if len(scopes) == 0 {
			continue
		}
		sources = append(sources, ProjectSecretSource{
			Provider: string(storage.Type), ProviderID: db.GlobalSecretStorageProviderID(storage.ID),
			Name: storage.Name, Source: "database", Scopes: scopes,
			Unattended: projectGrantAllowsUnattended(storage, projectID),
		})
	}
	return sources, nil
}

// projectStorage loads a storage by provider identity and the project's
// effective scopes in it; a storage without scopes for the project is not
// granted.
func (s *projectSecretSourceService) projectStorage(projectID int, providerID string) (db.GlobalSecretStorage, []db.GlobalSecretStorageScope, error) {
	storageID, ok := db.ParseGlobalSecretStorageProviderID(providerID)
	if !ok || projectID <= 0 {
		return db.GlobalSecretStorage{}, nil, ErrProjectSecretNotGranted
	}
	storage, err := s.repo.GetGlobalSecretStorage(storageID)
	if err != nil {
		return db.GlobalSecretStorage{}, nil, ErrProjectSecretNotGranted
	}
	scopes := EffectiveProjectSecretScopes(storage, projectID)
	if len(scopes) == 0 {
		return db.GlobalSecretStorage{}, nil, ErrProjectSecretNotGranted
	}
	return storage, scopes, nil
}

func (s *projectSecretSourceService) BrowseProjectSecretSource(
	ctx context.Context,
	projectID int,
	providerID string,
	location pro_interfaces.SecretBrowseLocation,
) ([]pro_interfaces.SecretBrowseNode, error) {
	storage, scopes, err := s.projectStorage(projectID, providerID)
	if err != nil {
		return nil, err
	}
	return s.browse.BrowseGlobalStorageWithin(ctx, storage.ID, location, scopes)
}

func (s *projectSecretSourceService) AuthorizeProjectSecret(projectID int, reference db.GlobalCredentialExternalReference) error {
	return s.authorize(projectID, reference, false)
}

func (s *projectSecretSourceService) AuthorizeUnattendedProjectSecret(projectID int, reference db.GlobalCredentialExternalReference) error {
	return s.authorize(projectID, reference, true)
}

func (s *projectSecretSourceService) authorize(projectID int, reference db.GlobalCredentialExternalReference, unattended bool) error {
	if db.ValidateGlobalStorageSecretReference(reference) != nil {
		return ErrProjectSecretNotGranted
	}
	storage, scopes, err := s.projectStorage(projectID, reference.ProviderID)
	if err != nil {
		return err
	}
	if !strings.EqualFold(string(storage.Type), reference.Provider) {
		return ErrProjectSecretNotGranted
	}
	if unattended && !projectGrantAllowsUnattended(storage, projectID) {
		return ErrProjectSecretNotGranted
	}
	for _, scope := range scopes {
		if scope.Admits(reference) {
			return nil
		}
	}
	return ErrProjectSecretNotGranted
}

func projectGrantAllowsUnattended(storage db.GlobalSecretStorage, projectID int) bool {
	for _, project := range storage.SecretProjects {
		if project.ProjectID == projectID {
			return project.Unattended
		}
	}
	return false
}

// ReadProjectSecret authorizes the reference, reads it, and authorizes it
// once more afterwards: a grant removed or narrowed while the store answered
// must not let that answer through.
func (s *projectSecretSourceService) ReadProjectSecret(ctx context.Context, projectID int, reference db.GlobalCredentialExternalReference, unattended bool) ([]byte, error) {
	if err := s.authorize(projectID, reference, unattended); err != nil {
		return nil, err
	}
	if s.reader == nil {
		return nil, errors.New("global secret storages are unavailable")
	}
	result, err := s.reader.ResolveGlobalCredentialExternal(ctx, reference)
	if err != nil {
		return nil, err
	}
	if err = s.authorize(projectID, reference, unattended); err != nil {
		zeroBytes(result.Value)
		return nil, err
	}
	return result.Value, nil
}
