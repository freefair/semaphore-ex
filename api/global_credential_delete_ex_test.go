package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/pro_interfaces"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type globalCredentialReferenceStub struct {
	grants     []db.GlobalCredentialGrantDependent
	references []db.GlobalCredentialReference
}

func (s globalCredentialReferenceStub) GetGlobalCredentialReferences(int) ([]db.GlobalCredentialReference, error) {
	return s.references, nil
}

func (s globalCredentialReferenceStub) GetGlobalCredentialGrantDependents(int) ([]db.GlobalCredentialGrantDependent, error) {
	return s.grants, nil
}

func newGlobalCredentialDeleteTestController(service *globalCredentialFacadeStub) *GlobalCredentialDeleteController {
	return NewGlobalCredentialDeleteController(NewGlobalCredentialController(service), globalCredentialReferenceStub{
		grants: []db.GlobalCredentialGrantDependent{{ProjectID: 4, ProjectName: "Web", Status: db.GlobalCredentialGrantStatusActive}},
		references: []db.GlobalCredentialReference{{
			ProjectID: 4, ProjectName: "Web", EnvironmentID: 8, EnvironmentName: "Production",
			Name: "deploy_token", Target: db.EnvironmentCredentialTargetVar,
		}},
	})
}

func TestGlobalCredentialDeleteRequiresTheTypedName(t *testing.T) {
	tests := []struct {
		name       string
		target     string
		wantStatus int
		wantDelete bool
	}{
		{"matching name deletes", "/global-credentials/7?expected_revision=2&confirm_name=Deploy", http.StatusNoContent, true},
		{"other name is refused", "/global-credentials/7?expected_revision=2&confirm_name=deploy", http.StatusBadRequest, false},
		{"missing name is refused", "/global-credentials/7?expected_revision=2", http.StatusBadRequest, false},
		{"ambiguous revision is refused", "/global-credentials/7?expected_revision=1&expected_revision=2&confirm_name=Deploy", http.StatusBadRequest, false},
		{"unknown parameter is refused", "/global-credentials/7?expected_revision=2&confirm_name=Deploy&force=1", http.StatusBadRequest, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := &globalCredentialFacadeStub{}
			response := httptest.NewRecorder()
			newGlobalCredentialDeleteTestController(service).Delete(response,
				globalCredentialRequest(http.MethodDelete, tt.target, "", map[string]string{"credential_id": "7"}))
			assert.Equal(t, tt.wantStatus, response.Code, response.Body.String())
			if tt.wantDelete {
				assert.Equal(t, 42, service.actorID)
				assert.Equal(t, 7, service.credentialID)
				assert.Equal(t, 2, service.revision)
			} else {
				assert.Zero(t, service.credentialID, "nothing is deleted without a matching confirmation")
			}
		})
	}
}

func TestGlobalCredentialDeleteMapsServiceErrors(t *testing.T) {
	service := &globalCredentialFacadeStub{err: pro_interfaces.ErrGlobalCredentialNotFound}
	response := httptest.NewRecorder()
	newGlobalCredentialDeleteTestController(service).Delete(response,
		globalCredentialRequest(http.MethodDelete, "/global-credentials/7?expected_revision=2&confirm_name=Deploy", "", map[string]string{"credential_id": "7"}))
	assert.Equal(t, http.StatusNotFound, response.Code)
}

func TestGlobalCredentialDependentsListGrantsAndReferences(t *testing.T) {
	response := httptest.NewRecorder()
	newGlobalCredentialDeleteTestController(&globalCredentialFacadeStub{}).Dependents(response,
		globalCredentialRequest(http.MethodGet, "/global-credentials/7/dependents", "", map[string]string{"credential_id": "7"}))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	assert.JSONEq(t, `{
		"grants":[{"project_id":4,"project_name":"Web","status":"active"}],
		"references":[{"project_id":4,"project_name":"Web","environment_id":8,"environment_name":"Production","name":"deploy_token","target":"var"}]
	}`, response.Body.String())
}
