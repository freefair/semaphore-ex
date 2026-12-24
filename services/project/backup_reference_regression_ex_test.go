package project

import (
	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/db/sql"
	"github.com/semaphoreui/semaphore/util"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestBackupOmitsGlobalKeyReferencesButKeepsOtherSources(t *testing.T) {
	global, file := db.AccessKeySourceStorageGlobal, db.AccessKeySourceStorageFile
	globalRef, fileRef := "global-location-sensitive", "file-source-location"
	backup := BackupFormat{Keys: []BackupAccessKey{
		{AccessKey: db.AccessKey{Name: "global", Type: db.AccessKeyString, SourceStorageType: &global, SourceStorageKey: &globalRef}},
		{AccessKey: db.AccessKey{Name: "file", Type: db.AccessKeyString, SourceStorageType: &file, SourceStorageKey: &fileRef}},
	}}
	encoded, err := backup.Marshal()
	require.NoError(t, err)
	require.NotContains(t, encoded, globalRef)
	require.Contains(t, encoded, fileRef)
	var restored BackupFormat
	require.NoError(t, restored.Unmarshal(encoded))
	require.Len(t, restored.Keys, 2)
	require.Nil(t, restored.Keys[0].SourceStorageKey)
	require.Nil(t, restored.Keys[0].SourceStorageType)
	require.True(t, restored.Keys[0].IsEmpty())
	require.Equal(t, &fileRef, restored.Keys[1].SourceStorageKey)
	require.Equal(t, &file, restored.Keys[1].SourceStorageType)
	require.Equal(t, &globalRef, backup.Keys[0].SourceStorageKey)
	previous := util.Config
	store := sql.InitConfigCreateTestStore()
	t.Cleanup(func() { store.Close(); util.Config = previous })
	project, err := store.CreateProject(db.Project{Name: "restored-placeholder"})
	require.NoError(t, err)
	destination := BackupDB{store: store, meta: project}
	require.NoError(t, restored.Keys[0].Restore(&destination))
	require.Len(t, destination.keys, 1)
	saved, err := store.GetAccessKey(project.ID, destination.keys[0].ID)
	require.NoError(t, err)
	require.True(t, saved.IsEmpty())
	require.Nil(t, saved.SourceStorageKey)
	require.Nil(t, saved.SourceStorageType)
}
