package tasks

import (
	"testing"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/util"
	"github.com/stretchr/testify/require"
)

func TestSharedPrepareRejectsLocalRepositoriesOutsideAllowedRoot(t *testing.T) {
	previous := util.Config
	util.Config = &util.ConfigType{Dirs: &util.ConfigDirs{Repos: "/srv/allowed"}}
	t.Cleanup(func() { util.Config = previous })
	id := 1
	for _, tt := range []struct {
		name       string
		repository db.Repository
		inventory  *db.Repository
	}{
		{name: "task repository", repository: db.Repository{GitURL: "/outside"}},
		{name: "inventory repository", repository: db.Repository{GitURL: "/srv/allowed/project"}, inventory: &db.Repository{GitURL: "/outside"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			executor := &LocalExecutor{Repository: tt.repository, Inventory: db.Inventory{Type: db.InventoryFile, RepositoryID: &id, Repository: tt.inventory}}
			err := executor.prepare("", nil, "", false)
			require.ErrorContains(t, err, "repository path must be inside")
			require.ErrorContains(t, executor.Prepare("", nil, ""), "repository path must be inside")
			_, err = executor.PrepareContainerTask("", nil, "")
			require.ErrorContains(t, err, "repository path must be inside")
		})
	}
}
