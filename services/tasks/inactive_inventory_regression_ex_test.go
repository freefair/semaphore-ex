package tasks

import (
	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/util"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestInactiveInventoryRepositoryDoesNotRestrictPreparation(t *testing.T) {
	previous := util.Config
	util.Config = &util.ConfigType{Dirs: &util.ConfigDirs{Repos: "/srv/allowed"}}
	t.Cleanup(func() { util.Config = previous })
	id := 1
	for _, tt := range []struct {
		name string
		kind db.InventoryType
		id   *int
	}{
		{"static", db.InventoryStatic, &id}, {"static yaml", db.InventoryStaticYaml, &id}, {"file without selection", db.InventoryFile, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := &LocalExecutor{Repository: db.Repository{GitURL: "/srv/allowed/project"}, Inventory: db.Inventory{Type: tt.kind, RepositoryID: tt.id, Repository: &db.Repository{GitURL: "/outside"}}}
			require.NoError(t, e.validateLocalRepositoryPaths())
		})
	}
}
