package projects

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/semaphoreui/semaphore/db"
	"github.com/stretchr/testify/assert"
)

// A key that reads a global storage's secret takes the permissions a person
// needs to reference a granted credential, on creation and on replacement.
func TestGlobalStorageKeysNeedListAndConsume(t *testing.T) {
	reference := `{\"provider\":\"infisical\",\"provider_id\":\"storage-1\",\"mount\":\"infra\",\"environment\":\"prod\",\"path\":\"\",\"version\":0,\"field\":\"TOKEN\"}`
	for _, tt := range []struct {
		name        string
		permissions db.ProjectUserPermission
		allowed     bool
	}{
		{"key editor only", db.CanCreateAccessKeys | db.CanUpdateAccessKeys, false},
		{"list without consume", db.CanCreateAccessKeys | db.CanListGrantedCredentials, false},
		{"list and consume", db.CanCreateAccessKeys | db.CanListGrantedCredentials | db.CanConsumeGrantedCredentials, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockAccessKeyService{}
			ctrl := NewKeyController(svc)
			f := newResourceFixture(t)
			f.user.Admin = false
			body := `{"name":"deploy","type":"string","source_storage_type":"global","source_storage_key":"` + reference +
				`","project_id":` + strconv.Itoa(f.project.ID) + `}`
			r, _ := f.request(http.MethodPost, body, map[string]any{"permissions": tt.permissions}, nil)
			w := httptest.NewRecorder()

			ctrl.AddKey(w, r)

			if tt.allowed {
				assert.NotEqual(t, http.StatusForbidden, w.Code, w.Body.String())
			} else {
				assert.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
			}
		})
	}
}

func TestGlobalStorageKeyLocationIsShownOnlyToConsumers(t *testing.T) {
	f := newResourceFixture(t)
	source := db.AccessKeySourceStorageGlobal
	location := `{"provider":"openbao","provider_id":"storage-1","mount":"secret","path":"apps/web/db","version":1,"field":"password"}`
	key := db.AccessKey{ID: 3, Name: "deploy", Type: db.AccessKeyString, ProjectID: &f.project.ID, SourceStorageType: &source, SourceStorageKey: &location}
	f.user.Admin = false
	for _, tt := range []struct {
		name        string
		permissions db.ProjectUserPermission
		visible     bool
	}{
		{"key viewer", db.CanViewAccessKeys, false},
		{"consumer", db.CanViewAccessKeys | db.CanListGrantedCredentials | db.CanConsumeGrantedCredentials, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := f.request(http.MethodGet, "", map[string]any{"permissions": tt.permissions}, nil)
			dto := accessKeyReadDTOFor(r, key)
			assert.Equal(t, &source, dto.SourceStorageType, "everyone sees that the key reads a global storage")
			if tt.visible {
				assert.Equal(t, &location, dto.SourceStorageKey)
			} else {
				assert.Nil(t, dto.SourceStorageKey)
			}
		})
	}
}
