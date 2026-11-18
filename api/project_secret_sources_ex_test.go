package api

import (
	"net/http"
	"testing"

	"github.com/semaphoreui/semaphore/db"
	"github.com/stretchr/testify/assert"
)

// Picking a global storage's secret prepares its use in a task, so it takes
// both permissions a person needs to reference a granted credential.
func TestProjectSecretSourceRoutesNeedListAndConsume(t *testing.T) {
	fixture := newProjectPermissionFixture(t)
	both := fixture.customActor(t, "secret_sources_both", db.CanListGrantedCredentials|db.CanConsumeGrantedCredentials)
	listOnly := fixture.customActor(t, "secret_sources_list", db.CanListGrantedCredentials)
	consumeOnly := fixture.customActor(t, "secret_sources_consume", db.CanConsumeGrantedCredentials)

	for _, path := range []string{
		"/api/project/{project_id}/global-secret-sources",
		"/api/project/{project_id}/global-secret-sources/storage-1/browse",
	} {
		route := projectPermissionRoute{method: http.MethodGet, path: path}
		t.Run(path, func(t *testing.T) {
			assert.Equal(t, http.StatusForbidden, fixture.request(t, route, listOnly).Code)
			assert.Equal(t, http.StatusForbidden, fixture.request(t, route, consumeOnly).Code)
			assert.NotEqual(t, http.StatusForbidden, fixture.request(t, route, both).Code)
		})
	}
	listed := fixture.request(t, projectPermissionRoute{method: http.MethodGet, path: "/api/project/{project_id}/global-secret-sources"}, both)
	assert.Equal(t, http.StatusOK, listed.Code)
	assert.JSONEq(t, `[]`, listed.Body.String(), "no storage grants this project anything")
	browsed := fixture.request(t, projectPermissionRoute{method: http.MethodGet, path: "/api/project/{project_id}/global-secret-sources/storage-1/browse"}, both)
	assert.Equal(t, http.StatusNotFound, browsed.Code, "an ungranted storage cannot be browsed")
}
