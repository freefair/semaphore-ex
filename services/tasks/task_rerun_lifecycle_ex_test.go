package tasks

import (
	"testing"
	"time"

	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/pkg/task_logger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A rerun posts the earlier task back as the new one. Its end time and runner
// assignment must not survive, or no runner ever claims the new task.
func TestAddTaskStartsARerunWithAFreshLifecycle(t *testing.T) {
	store, pool, user, template := createExecutorImageTaskFixture(t, db.RunnerExecutorDocker, true)
	started := time.Date(2026, time.November, 18, 9, 0, 0, 0, time.UTC)
	ended := started.Add(time.Minute)
	runnerID := 3
	previous := db.Task{
		ID: 41, TemplateID: template.ID, Status: task_logger.TaskSuccessStatus, Message: "deploy again",
		Start: &started, End: &ended, RunnerID: &runnerID, AssignmentGeneration: 2,
		RunnerAssignedAt: &started, RecoveryReason: "runner_lost",
		PlacementDecision: &db.RunnerPlacementDecision{},
	}

	created, err := pool.AddTask(previous, &user.ID, user.Username, template.ProjectID, false)
	require.NoError(t, err)
	<-pool.register

	assert.NotEqual(t, 41, created.ID)
	stored, err := store.GetTask(template.ProjectID, created.ID)
	require.NoError(t, err)
	assert.Equal(t, task_logger.TaskWaitingStatus, stored.Status)
	assert.Nil(t, stored.Start)
	assert.Nil(t, stored.End)
	assert.Nil(t, stored.RunnerID)
	assert.Nil(t, stored.RunnerAssignedAt)
	assert.Zero(t, stored.AssignmentGeneration)
	assert.Empty(t, stored.RecoveryReason)
	assert.Equal(t, "deploy again", stored.Message, "what the person typed stays")

	_, claimed, err := store.ClaimTaskStart(template.ProjectID, created.ID, stored.AssignmentGeneration)
	require.NoError(t, err)
	assert.True(t, claimed, "the rerun can be claimed for a runner")
}
