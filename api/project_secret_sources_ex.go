package api

import (
	"errors"
	"net/http"

	"github.com/gorilla/mux"
	"github.com/semaphoreui/semaphore/api/helpers"
	"github.com/semaphoreui/semaphore/api/projects"
	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/pro_interfaces"
	"github.com/semaphoreui/semaphore/services/server"
)

// ProjectSecretSourceController lists and browses the global secret storages
// that grant a project direct secret reads, limited to the project's scopes.
type ProjectSecretSourceController struct {
	service server.ProjectSecretSourceService
}

func NewProjectSecretSourceController(service server.ProjectSecretSourceService) *ProjectSecretSourceController {
	return &ProjectSecretSourceController{service: service}
}

// registerProjectSecretSourceRoutes wires the project routes. Picking a
// secret prepares its use in a task, so it needs the same permissions as
// referencing a granted global credential.
func registerProjectSecretSourceRoutes(
	authenticatedAPI *mux.Router,
	controller *ProjectSecretSourceController,
	auditFacade pro_interfaces.AuditServiceFacade,
	delegatedProjectRolesSnapshot func(http.Handler) http.Handler,
) {
	reference := func(handler http.HandlerFunc) http.Handler {
		return delegatedProjectRolesSnapshot(projects.ProjectMiddleware(EnhancedProjectPermissionAuditMiddleware(auditFacade)(
			projects.GetMustHavePermissionMiddleware(db.CanListGrantedCredentials)(
				projects.GetMustHavePermissionMiddleware(db.CanConsumeGrantedCredentials)(handler),
			),
		)))
	}
	authenticatedAPI.Path("/project/{project_id}/global-secret-sources").Handler(reference(controller.List)).Methods("GET", "HEAD")
	authenticatedAPI.Path("/project/{project_id}/global-secret-sources/{provider_id}/browse").Handler(reference(controller.Browse)).Methods("GET", "HEAD")
}

func (c *ProjectSecretSourceController) List(w http.ResponseWriter, r *http.Request) {
	project := helpers.GetFromContext(r, "project").(db.Project)
	sources, err := c.service.ListProjectSecretSources(project.ID)
	if err != nil {
		helpers.WriteError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, sources)
}

func (c *ProjectSecretSourceController) Browse(w http.ResponseWriter, r *http.Request) {
	project := helpers.GetFromContext(r, "project").(db.Project)
	nodes, err := c.service.BrowseProjectSecretSource(r.Context(), project.ID, mux.Vars(r)["provider_id"], secretBrowseLocation(r))
	if errors.Is(err, server.ErrProjectSecretNotGranted) {
		helpers.WriteErrorStatus(w, "This storage grants the project no secrets", http.StatusNotFound)
		return
	}
	writeSecretBrowseResult(w, nodes, err)
}
