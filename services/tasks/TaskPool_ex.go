package tasks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/semaphoreui/semaphore/db"
	"github.com/semaphoreui/semaphore/db_lib"
	"github.com/semaphoreui/semaphore/pkg/random"
	"github.com/semaphoreui/semaphore/pkg/task_logger"
	"github.com/semaphoreui/semaphore/pkg/tz"
	"github.com/semaphoreui/semaphore/pro_interfaces"
	"github.com/semaphoreui/semaphore/services/audit"
	"github.com/semaphoreui/semaphore/util"
	log "github.com/sirupsen/logrus"
	"strconv"
)

// Store exposes the pool's project-scoped persistence boundary to dispatch
// adapters that need to resolve a short-lived runtime integration credential.
func (p *TaskPool) Store() db.Store { return p.store }

// ConfigurePolicyGuardrailAdmission enables the optional Enhanced policy
// boundary; nil preserves Community task-pool behavior.
func (p *TaskPool) ConfigurePolicyGuardrailAdmission(service pro_interfaces.PolicyGuardrailAdmissionService) {
	if p != nil {
		p.policyGuardrailAdmission = service
	}
}

// SetExecutionPreflightReviewTokenIssuer replaces the review-token issuer.
// Production pools derive it from the shared cookie signing key; tests may
// inject a deterministic issuer without changing process-wide configuration.
func (p *TaskPool) SetExecutionPreflightReviewTokenIssuer(issuer *ExecutionPreflightReviewTokenIssuer) {
	p.executionPreflightIssuer = issuer
}

// SetGlobalCredentialRuntimeResolver installs the edition-provided runtime
// authority. Community installs a fail-closed stub; a nil resolver is also
// fail-closed whenever a task has persisted global credential bindings.
func (p *TaskPool) SetGlobalCredentialRuntimeResolver(resolver pro_interfaces.GlobalCredentialRuntimeResolver) {
	p.globalCredentialResolver = resolver
}

// SetProjectSecretReader installs the reader of secrets that global storages
// grant to projects directly. Without one, a task that references such a
// secret is blocked.
func (p *TaskPool) SetProjectSecretReader(reader ProjectSecretReader) {
	p.projectSecretReader = reader
}

// ConfigureCrossProjectWorkflowTaskStore attaches the Enhanced transactional
// dispatch fence. It is configured during service wiring before the pool is
// used and is intentionally absent from the Community db.Store interface.
func (p *TaskPool) ConfigureCrossProjectWorkflowTaskStore(store pro_interfaces.CrossProjectWorkflowTaskStore) {
	p.crossProjectTaskStore = store
}

// ConfigureDeploymentWindowAdmission enables the Enhanced execution-admission
// fence. Community leaves it unset and continues through its existing path.
func (p *TaskPool) ConfigureDeploymentWindowAdmission(service pro_interfaces.DeploymentWindowAdmissionService) {
	p.deploymentWindowAdmission = service
}

// ConfigureDeploymentWindowAudit attaches an optional best-effort recorder.
// It is separate from admission so an audit outage can never authorize,
// reject, repeat, or roll back an execution decision.
func (p *TaskPool) ConfigureDeploymentWindowAudit(audit pro_interfaces.AuditServiceFacade) {
	if p != nil {
		p.deploymentWindowAudit = audit
	}
}

// DeploymentWindowAdmissionEnabled lets a durable scheduler fail closed when
// admission is active but no terminal occurrence store is wired. Community
// leaves the service nil and retains its existing non-HA behavior.
func (p *TaskPool) DeploymentWindowAdmissionEnabled() bool {
	return p != nil && p.deploymentWindowAdmission != nil
}

// SetExecutorImageCapabilityResolver injects the replaceable-edition entitlement decision.
func (p *TaskPool) SetExecutorImageCapabilityResolver(resolver func(*db.User) bool) {
	p.executorImageAvailable = resolver
}

// SetTaskControlLifecycle installs the optional Enhanced HA ownership port.
// Community and single-node builds leave it nil.
func (p *TaskPool) SetTaskControlLifecycle(lifecycle TaskControlLifecycle) {
	p.taskControlLifecycle = lifecycle
}

type unfinishedRunnerTaskSource interface {
	GetUnfinishedRunnerTasks(context.Context, int) ([]db.Task, error)
}

// GetRunnerTasks returns the SQL-authoritative assignments in HA mode. Local
// task state is only a process cache and cannot decide which node a runner's
// long-lived HTTP connection reaches after owner recovery.
func (p *TaskPool) GetRunnerTasks(ctx context.Context, runnerID int) ([]*TaskRunner, error) {
	local := make(map[int]*TaskRunner)
	for _, task := range p.state.RunningRange() {
		if task.Task.RunnerID != nil && *task.Task.RunnerID == runnerID {
			local[task.Task.ID] = task
		}
	}
	if !util.HAEnabled() {
		result := make([]*TaskRunner, 0, len(local))
		for _, task := range local {
			result = append(result, task)
		}
		return result, nil
	}
	source, ok := p.store.(unfinishedRunnerTaskSource)
	if !ok {
		return nil, errors.New("HA runner task recovery is unavailable")
	}
	assigned, err := source.GetUnfinishedRunnerTasks(ctx, runnerID)
	if err != nil {
		return nil, err
	}
	result := make([]*TaskRunner, 0, len(assigned))
	for _, task := range assigned {
		if current := local[task.ID]; current != nil &&
			current.Task.AssignmentGeneration == task.AssignmentGeneration && current.Task.Status == task.Status {
			result = append(result, current)
			continue
		}
		hydrated, hydrateErr := p.HydrateTaskRunnerFromDB(task.ID)
		if hydrateErr != nil {
			return nil, hydrateErr
		}
		if hydrated.Task.RunnerID == nil || *hydrated.Task.RunnerID != runnerID || hydrated.Task.Status.IsFinished() {
			continue
		}
		result = append(result, hydrated)
	}
	return result, nil
}

// GetOwnedRunningTasks returns only work whose task-state claim belongs to
// this process. Enhanced HA uses it to backfill durable task controls during
// rolling upgrades without claiming another node's shared running work.
func (p *TaskPool) GetOwnedRunningTasks() []*TaskRunner {
	return p.state.OwnedRunningRange()
}

func (p *TaskPool) writeStructuredDebug(record pro_interfaces.DebugLogRecord) {
	debugWriter, ok := p.logWriteService.(pro_interfaces.DebugLogService)
	if !ok {
		return
	}
	if err := debugWriter.WriteDebug(record); err != nil {
		log.WithError(err).WithFields(log.Fields{
			"context": record.Component, "event_type": record.EventType,
		}).Warn("failed to enqueue structured debug log")
	}
}

// discardSupersededTask removes a stale dispatcher's local bookkeeping after
// another server won the SQL start claim. It deliberately does not release the
// task-control lifecycle: that lifecycle belongs to the winning assignment.
func (p *TaskPool) discardSupersededTask(t *TaskRunner) {
	p.state.RemoveActive(t.Task.ProjectID, t.Task.ID)
	p.state.DeleteRunning(t.Task.ID)
	p.state.DeleteClaim(t.Task.ID)
	if t.Alias != "" {
		p.state.DeleteAlias(t.Alias)
	}
}

// AddTaskWithDeploymentWindowAdmission claims a server-derived Enhanced
// decision immediately before the normal persistence path. Its task fence is
// consumed by SqlDb atomically with task creation; a configured Enhanced path
// can therefore never silently fall back to an unbound CreateTask call.
func (p *TaskPool) AddTaskWithDeploymentWindowAdmission(
	taskObj db.Task,
	userID *int,
	username string,
	projectID int,
	needAlias bool,
	request pro_interfaces.DeploymentWindowAdmissionRequest,
) (db.Task, error) {
	actor := audit.SystemActor(audit.ComponentTaskRunner)
	if userID != nil {
		actor = audit.UserActor(*userID, username, "", "")
	}
	return p.AddTaskWithDeploymentWindowAdmissionFrom(
		audit.WithActor(context.Background(), actor), audit.TriggerWorkflow,
		taskObj, userID, username, projectID, needAlias, request,
	)
}

func (p *TaskPool) AddTaskWithDeploymentWindowAdmissionFrom(
	ctx context.Context,
	trigger string,
	taskObj db.Task,
	userID *int,
	username string,
	projectID int,
	needAlias bool,
	request pro_interfaces.DeploymentWindowAdmissionRequest,
) (db.Task, error) {
	if p.policyGuardrailAdmission == nil && p.deploymentWindowAdmission == nil {
		return p.addTaskWithAudit(ctx, trigger, taskObj, nil, userID, username, projectID, needAlias, nil, nil)
	}
	if request.ProjectID != projectID || request.TemplateID == nil || *request.TemplateID != taskObj.TemplateID {
		return db.Task{}, errors.New("deployment window admission is unavailable")
	}
	var policyTemplateSnapshot *db.Template
	if p.policyGuardrailAdmission != nil {
		template, err := p.store.GetTemplate(projectID, taskObj.TemplateID)
		if err != nil {
			return db.Task{}, err
		}
		claim, freshTemplate, executionSnapshot, err := p.claimAutomaticTaskPolicyGuardrailAdmission(taskObj, template, projectID, request.Source, request.DecisionKey)
		if err != nil {
			return db.Task{}, err
		}
		if claim.Record.TaskID != nil {
			existing, getErr := p.store.GetTask(projectID, *claim.Record.TaskID)
			if getErr != nil || !taskMatchesPolicyGuardrailClaim(existing, taskObj, projectID) {
				return db.Task{}, errors.New("policy guardrail evaluation is bound to a different task")
			}
			return existing, nil
		}
		if !claim.Evaluation.Allowed {
			return db.Task{}, &pro_interfaces.PolicyGuardrailDeniedError{Evaluation: claim.Evaluation}
		}
		if executionSnapshot == nil {
			return db.Task{}, errors.New("automatic policy execution snapshot is unavailable")
		}
		encoded, encodeErr := db.EncodeTaskExecutionSnapshot(*executionSnapshot)
		if encodeErr != nil {
			return db.Task{}, errors.New("automatic policy execution snapshot is invalid")
		}
		taskObj.ExecutionSnapshotJSON = &encoded
		policyEvaluationID := claim.Record.ID
		taskObj.PolicyGuardrailEvaluationID = &policyEvaluationID
		templateCopy := freshTemplate
		policyTemplateSnapshot = &templateCopy
	}
	if p.deploymentWindowAdmission == nil {
		return p.addTaskWithAudit(ctx, trigger, taskObj, policyTemplateSnapshot, userID, username, projectID, needAlias, nil, nil)
	}
	claim, err := p.deploymentWindowAdmission.Claim(request)
	if err != nil {
		return db.Task{}, err
	}
	p.recordDeploymentWindowAdmission(claim)
	if claim.Decision.TaskID != nil {
		existing, getErr := p.store.GetTask(projectID, *claim.Decision.TaskID)
		if getErr != nil || existing.TemplateID != taskObj.TemplateID || existing.ProjectID != projectID ||
			!sameTaskBindingID(existing.WorkflowRunID, taskObj.WorkflowRunID) || !sameTaskBindingID(existing.WorkflowNodeID, taskObj.WorkflowNodeID) {
			return db.Task{}, errors.New("deployment window decision is bound to a different task")
		}
		return existing, nil
	}
	if claim.Decision.State == string(pro_interfaces.DeploymentWindowDecisionBlocked) {
		return db.Task{}, &pro_interfaces.DeploymentWindowBlockedError{
			DecisionID: claim.Decision.ID, Reason: pro_interfaces.DeploymentWindowReason(claim.Decision.Reason), NextEligibleAt: claim.Decision.NextEligibleAt, NextEligibleKnown: claim.Decision.NextEligibleKnown,
			AuditDecision: &claim.Decision, AuditInserted: claim.Inserted,
		}
	}
	if claim.Decision.State != string(pro_interfaces.DeploymentWindowDecisionAllowed) && claim.Decision.State != string(pro_interfaces.DeploymentWindowDecisionOverridden) || claim.Decision.ID <= 0 {
		return db.Task{}, errors.New("deployment window admission did not allow execution")
	}
	decisionID := claim.Decision.ID
	taskObj.DeploymentWindowDecisionID = &decisionID
	created, err := p.addTaskWithAudit(ctx, trigger, taskObj, policyTemplateSnapshot, userID, username, projectID, needAlias, nil, nil)
	if err == nil {
		p.recordDeploymentWindowTaskBinding(claim.Decision, created)
	}
	return created, err
}

// RecordDeploymentWindowScheduleOccurrenceBinding records a terminal blocked
// occurrence only after its lease CAS has committed. A replayed decision is
// intentionally ignored, so scheduler restarts cannot multiply audit events.
func (p *TaskPool) RecordDeploymentWindowScheduleOccurrenceBinding(blocked *pro_interfaces.DeploymentWindowBlockedError) {
	if p == nil || blocked == nil || !blocked.AuditInserted || blocked.AuditDecision == nil {
		return
	}
	p.recordDeploymentWindowAudit(*blocked.AuditDecision, pro_interfaces.AuditActionDeploymentWindowBinding)
}

func (p *TaskPool) recordDeploymentWindowAudit(decision db.DeploymentWindowDecisionRecord, action pro_interfaces.AuditAction) {
	if p == nil || p.deploymentWindowAudit == nil {
		return
	}
	event, err := pro_interfaces.NewDeploymentWindowAuditEvent(decision, action, "internal", decision.ActorUserID)
	if err != nil {
		return
	}
	if err = p.deploymentWindowAudit.Record(context.Background(), event); err != nil {
		log.WithFields(event.SafeFields()).Error("Failed to record deployment window audit event")
	}
}

func (p *TaskPool) recordDeploymentWindowAdmission(claim pro_interfaces.DeploymentWindowAdmissionClaim) {
	if p == nil || p.deploymentWindowAudit == nil || !claim.Inserted {
		return
	}
	actorID := claim.Decision.ActorUserID
	event, err := pro_interfaces.NewDeploymentWindowAuditEvent(claim.Decision, pro_interfaces.AuditActionDeploymentWindowAdmission, "internal", actorID)
	if err != nil {
		return
	}
	if err = p.deploymentWindowAudit.Record(context.Background(), event); err != nil {
		log.WithFields(event.SafeFields()).Error("Failed to record deployment window admission audit event")
	}
}

// recordDeploymentWindowOverrideForbidden records the bounded denial without
// copying the caller's override category or reference into the audit stream.
func (p *TaskPool) recordDeploymentWindowOverrideForbidden(projectID, actorID int) {
	if p == nil || p.deploymentWindowAudit == nil || projectID <= 0 || actorID <= 0 {
		return
	}
	event := pro_interfaces.AuditEvent{
		CorrelationID: "internal", ActorID: &actorID, ProjectID: &projectID,
		Action:     pro_interfaces.AuditActionDeploymentWindowAdmission,
		TargetType: pro_interfaces.AuditTargetDeploymentWindow,
		TargetID:   "project:" + strconv.Itoa(projectID), Outcome: pro_interfaces.AuditOutcomeDenied,
		Source: pro_interfaces.AuditSourceAPI, Reason: pro_interfaces.AuditReasonDeploymentWindowOverrideForbidden,
	}
	if err := event.Validate(); err != nil {
		return
	}
	if err := p.deploymentWindowAudit.Record(context.Background(), event); err != nil {
		log.WithFields(event.SafeFields()).Error("Failed to record forbidden deployment window override audit event")
	}
}

func (p *TaskPool) recordDeploymentWindowTaskBinding(decision db.DeploymentWindowDecisionRecord, task db.Task) {
	if p == nil || p.deploymentWindowAudit == nil || task.ID <= 0 {
		return
	}
	decision.TaskID = &task.ID
	event, err := pro_interfaces.NewDeploymentWindowAuditEvent(decision, pro_interfaces.AuditActionDeploymentWindowBinding, "internal", decision.ActorUserID)
	if err != nil {
		return
	}
	if err = p.deploymentWindowAudit.Record(context.Background(), event); err != nil {
		log.WithFields(event.SafeFields()).Error("Failed to record deployment window task binding audit event")
	}
}

func (p *TaskPool) claimDeploymentWindowTaskAdmission(task *db.Task, request pro_interfaces.DeploymentWindowAdmissionRequest) (pro_interfaces.DeploymentWindowAdmissionClaim, error) {
	if task == nil || p.deploymentWindowAdmission == nil {
		return pro_interfaces.DeploymentWindowAdmissionClaim{}, errors.New("deployment window admission is unavailable")
	}
	claim, err := p.deploymentWindowAdmission.Claim(request)
	if err != nil {
		return pro_interfaces.DeploymentWindowAdmissionClaim{}, err
	}
	p.recordDeploymentWindowAdmission(claim)
	if claim.Decision.State == string(pro_interfaces.DeploymentWindowDecisionBlocked) {
		return pro_interfaces.DeploymentWindowAdmissionClaim{}, &pro_interfaces.DeploymentWindowBlockedError{
			DecisionID: claim.Decision.ID, Reason: pro_interfaces.DeploymentWindowReason(claim.Decision.Reason), NextEligibleAt: claim.Decision.NextEligibleAt, NextEligibleKnown: claim.Decision.NextEligibleKnown,
			AuditDecision: &claim.Decision, AuditInserted: claim.Inserted,
		}
	}
	if (claim.Decision.State != string(pro_interfaces.DeploymentWindowDecisionAllowed) && claim.Decision.State != string(pro_interfaces.DeploymentWindowDecisionOverridden)) || claim.Decision.ID <= 0 {
		return pro_interfaces.DeploymentWindowAdmissionClaim{}, errors.New("deployment window admission did not allow execution")
	}
	decisionID := claim.Decision.ID
	task.DeploymentWindowDecisionID = &decisionID
	return claim, nil
}

func sameTaskBindingID(left, right *int) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func workflowAuditContext(userID *int, username string) context.Context {
	actor := audit.SystemActor(audit.ComponentTaskRunner)
	if userID != nil {
		actor = audit.UserActor(*userID, username, "", "")
	}
	return audit.WithActor(context.Background(), actor)
}

// AddWorkflowTask creates a normal task while freezing the template selected
// by the workflow run snapshot. The rest of task validation, persistence,
// placement, queueing, logging, and completion remains the standard TaskPool
// path.
func (p *TaskPool) AddWorkflowTask(
	taskObj db.Task,
	template db.Template,
	userID *int,
	username string,
	projectID int,
	needAlias bool,
) (newTask db.Task, err error) {
	if err = p.requirePolicyGuardrailTaskAdmission(taskObj); err != nil {
		return db.Task{}, err
	}
	if template.ID <= 0 || template.ID != taskObj.TemplateID || template.ProjectID != projectID {
		return db.Task{}, fmt.Errorf("workflow task template snapshot does not match the task")
	}
	snapshot, err := json.Marshal(template)
	if err != nil {
		return db.Task{}, fmt.Errorf("encode workflow task template snapshot: %w", err)
	}
	encoded := string(snapshot)
	taskObj.WorkflowTemplateSnapshot = &encoded
	return p.addTask(taskObj, &template, userID, username, projectID, needAlias, nil, nil, workflowAuditContext(userID, username), audit.TriggerWorkflow)
}

// AddWorkflowTaskWithDeploymentWindowDecision is the workflow service's
// explicit post-claim boundary. It refuses to make a task durable unless this
// pool has admission enabled and the already-claimed decision remains attached
// for the SQL transaction to consume.
func (p *TaskPool) AddWorkflowTaskWithDeploymentWindowDecision(
	taskObj db.Task,
	template db.Template,
	userID *int,
	username string,
	projectID int,
	needAlias bool,
) (db.Task, error) {
	if err := p.requirePolicyGuardrailTaskAdmission(taskObj); err != nil {
		return db.Task{}, err
	}
	if p.deploymentWindowAdmission == nil || taskObj.DeploymentWindowDecisionID == nil {
		return db.Task{}, errors.New("workflow task deployment window decision is required")
	}
	return p.AddWorkflowTask(taskObj, template, userID, username, projectID, needAlias)
}

func (p *TaskPool) AddWorkflowTaskFenced(
	taskObj db.Task,
	template db.Template,
	userID *int,
	username string,
	projectID int,
	needAlias bool,
	lease pro_interfaces.WorkflowReconciliationLease,
) (newTask db.Task, err error) {
	if err = p.requirePolicyGuardrailTaskAdmission(taskObj); err != nil {
		return db.Task{}, err
	}
	if template.ID <= 0 || template.ID != taskObj.TemplateID || template.ProjectID != projectID {
		return db.Task{}, fmt.Errorf("workflow task template snapshot does not match the task")
	}
	snapshot, err := json.Marshal(template)
	if err != nil {
		return db.Task{}, fmt.Errorf("encode workflow task template snapshot: %w", err)
	}
	encoded := string(snapshot)
	taskObj.WorkflowTemplateSnapshot = &encoded
	return p.addTask(taskObj, &template, userID, username, projectID, needAlias, &lease, nil, workflowAuditContext(userID, username), audit.TriggerWorkflow)
}

// AddWorkflowTaskFencedWithDeploymentWindowDecision is the HA variant of the
// explicit post-claim boundary. The decision is atomically bound along with
// the task and current workflow-node lease in the SQL store.
func (p *TaskPool) AddWorkflowTaskFencedWithDeploymentWindowDecision(
	taskObj db.Task,
	template db.Template,
	userID *int,
	username string,
	projectID int,
	needAlias bool,
	lease pro_interfaces.WorkflowReconciliationLease,
) (db.Task, error) {
	if err := p.requirePolicyGuardrailTaskAdmission(taskObj); err != nil {
		return db.Task{}, err
	}
	if p.deploymentWindowAdmission == nil || taskObj.DeploymentWindowDecisionID == nil {
		return db.Task{}, errors.New("fenced workflow task deployment window decision is required")
	}
	return p.AddWorkflowTaskFenced(taskObj, template, userID, username, projectID, needAlias, lease)
}

// AddCrossProjectWorkflowTaskFenced persists a consumer-scoped workflow task
// only through the Enhanced grant-aware SQL fence. It reconstructs the owner
// template from the immutable version snapshot and never falls back to the
// normal local-template path.
func (p *TaskPool) AddCrossProjectWorkflowTaskFenced(
	taskObj db.Task,
	provenance db.CrossProjectTemplateProvenance,
	userID *int,
	username string,
	consumerProjectID int,
	lease *pro_interfaces.WorkflowReconciliationLease,
) (db.Task, error) {
	if err := p.requirePolicyGuardrailTaskAdmission(taskObj); err != nil {
		return db.Task{}, err
	}
	if p.crossProjectTaskStore == nil {
		return db.Task{}, errors.New("cross-project workflow task fencing is unavailable")
	}
	if consumerProjectID <= 0 || taskObj.WorkflowRunID == nil || taskObj.WorkflowNodeID == nil ||
		(taskObj.ProjectID != 0 && taskObj.ProjectID != consumerProjectID) || provenance.Validate() != nil ||
		taskObj.TemplateID != provenance.Reference.TemplateID {
		return db.Task{}, errors.New("cross-project workflow task provenance is invalid")
	}
	template, err := provenance.TemplateSnapshot.ReconstructTemplate(
		provenance.Reference.OwnerProjectID, provenance.Reference.TemplateID,
	)
	if err != nil {
		return db.Task{}, fmt.Errorf("reconstruct cross-project workflow template: %w", err)
	}
	encodedTemplate, err := json.Marshal(template)
	if err != nil {
		return db.Task{}, fmt.Errorf("encode cross-project workflow template snapshot: %w", err)
	}
	provenanceCopy := provenance
	taskProvenance := db.WorkflowTemplateProvenance{CrossProject: &provenanceCopy}
	encodedProvenance, err := taskProvenance.CanonicalJSON()
	if err != nil {
		return db.Task{}, fmt.Errorf("encode cross-project workflow task provenance: %w", err)
	}
	taskObj.TemplateID = template.ID
	taskObj.WorkflowTemplateSnapshot = stringPointer(string(encodedTemplate))
	taskObj.WorkflowTemplateProvenance = &taskProvenance
	taskObj.WorkflowTemplateProvenanceJSON = stringPointer(encodedProvenance)
	return p.addTask(
		taskObj, &template, userID, username, consumerProjectID,
		template.App.NeedTaskAlias(), lease, &provenanceCopy, workflowAuditContext(userID, username), audit.TriggerWorkflow,
	)
}

// AddCrossProjectWorkflowTaskFencedWithDeploymentWindowDecision is the
// consumer-side post-claim boundary. Its store validates that the decision is
// scoped to the consumer run/node before either task or node linkage commits.
func (p *TaskPool) AddCrossProjectWorkflowTaskFencedWithDeploymentWindowDecision(
	taskObj db.Task,
	provenance db.CrossProjectTemplateProvenance,
	userID *int,
	username string,
	consumerProjectID int,
	lease *pro_interfaces.WorkflowReconciliationLease,
) (db.Task, error) {
	if err := p.requirePolicyGuardrailTaskAdmission(taskObj); err != nil {
		return db.Task{}, err
	}
	if p.deploymentWindowAdmission == nil || taskObj.DeploymentWindowDecisionID == nil {
		return db.Task{}, errors.New("cross-project workflow task deployment window decision is required")
	}
	return p.AddCrossProjectWorkflowTaskFenced(taskObj, provenance, userID, username, consumerProjectID, lease)
}

func stringPointer(value string) *string {
	return &value
}

func (p *TaskPool) addTask(
	taskObj db.Task,
	templateSnapshot *db.Template,
	userID *int,
	username string,
	projectID int,
	needAlias bool,
	workflowLease *pro_interfaces.WorkflowReconciliationLease,
	crossProjectProvenance *db.CrossProjectTemplateProvenance,
	auditContext context.Context,
	auditTrigger string,
) (newTask db.Task, err error) {
	if err = p.requirePolicyGuardrailTaskAdmission(taskObj); err != nil {
		return db.Task{}, err
	}
	if p.deploymentWindowAdmission != nil && taskObj.DeploymentWindowDecisionID == nil {
		return db.Task{}, errors.New("deployment window decision is required before task persistence")
	}
	taskObj.Created = tz.Now()
	taskObj.Status = task_logger.TaskWaitingStatus
	resetTaskLifecycle(&taskObj)
	taskObj.UserID = userID
	taskObj.ProjectID = projectID
	extraSecretVars := taskObj.Secret
	taskObj.Secret = ""

	var tpl db.Template
	if templateSnapshot == nil {
		tpl, err = p.store.GetTemplate(projectID, taskObj.TemplateID)
		if err != nil {
			return
		}
	} else {
		tpl = *templateSnapshot
	}
	if taskObj.IsInventoryRefresh() {
		taskObj.Version = nil
	}
	if taskObj.BuildTaskID != nil {
		buildTask, buildErr := p.store.GetTask(projectID, *taskObj.BuildTaskID)
		if buildErr != nil {
			err = buildErr
			return
		}
		if buildTask.IsInventoryRefresh() {
			err = errors.New("inventory refresh tasks cannot be selected as builds")
			return
		}
	}
	// Group IDs are authored only on the template. Resolve them through the
	// catalog using the execution project, never the request payload. A
	// cross-project template grant does not implicitly grant this project's use
	// of the owner's task groups. Freeze the resulting immutable IDs onto the
	// task.
	taskObj.TaskGroupKeys = nil
	if len(tpl.TaskGroups) > 0 {
		groupsStore, ok := p.store.(db.TaskGroupManager)
		if !ok {
			return db.Task{}, errors.New("task group catalog is unavailable")
		}
		groups, groupErr := groupsStore.ResolveTaskGroups(projectID, tpl.TaskGroups)
		if groupErr != nil {
			return db.Task{}, groupErr
		}
		taskObj.TaskGroupKeys = db.TaskGroupKeys(groups)
	}

	requestedImage, err := tpl.ResolveExecutorImage()
	if err != nil {
		return newTask, err
	}
	if requestedImage != nil {
		var user *db.User
		if userID != nil {
			loadedUser, userErr := p.store.GetUser(*userID)
			if userErr != nil {
				return newTask, userErr
			}
			user = &loadedUser
		}
		if p.executorImageAvailable == nil || !p.executorImageAvailable(user) {
			return newTask, db.ErrExecutorImageCapabilityUnavailable
		}
		if err = p.validateExecutorImageCompatibility(taskObj, tpl); err != nil {
			return newTask, err
		}
	}

	err = taskObj.ValidateNewTask(tpl)
	if err != nil {
		return
	}
	taskObj.RequestedExecutorImage = requestedImage
	taskObj.ResolvedExecutorImage = taskObj.RequestedExecutorImage

	// A task-supplied commit hash redirects the checkout away from the
	// template's pinned branch, so it is honored only when the template allows
	// branch overrides — the same gate used for task.GitBranch (see
	// resolveGitBranch). Otherwise a user who may only run tasks could pin a
	// branch-locked template to an arbitrary commit/ref.
	if !tpl.AllowOverrideBranchInTask {
		taskObj.CommitHash = nil
	}

	if tpl.Type == db.TemplateBuild && !taskObj.IsInventoryRefresh() { // get next version for TaskRunner if it is a Build
		if crossProjectProvenance != nil {
			// A consumer-owned external task must not derive its build identity
			// from mutable owner task history. The exact published build-template
			// dependency remains in immutable provenance instead.
			taskObj.Version = tpl.StartVersion
		} else {
			var latest *string
			beforeID := 0
			for latest == nil {
				builds, queryErr := p.store.GetTemplateTasks(tpl.ProjectID, tpl.ID, db.RetrieveQueryParams{Count: 100, BeforeID: beforeID})
				if queryErr != nil {
					err = queryErr
					return
				}
				if len(builds) == 0 {
					break
				}
				for _, build := range builds {
					if !build.Task.IsInventoryRefresh() && build.Version != nil {
						latest = build.Version
						break
					}
				}
				if latest != nil || len(builds) < 100 {
					break
				}
				beforeID = builds[len(builds)-1].ID
			}
			if latest == nil {
				taskObj.Version = tpl.StartVersion
			} else {
				taskObj.Version = new(db.GetNextBuildVersion(*tpl.StartVersion, *latest))
			}
		}
	}

	if crossProjectProvenance != nil {
		if workflowLease != nil && (workflowLease.ProjectID != taskObj.ProjectID || workflowLease.WorkflowRunID != *taskObj.WorkflowRunID) {
			return db.Task{}, errors.New("cross-project workflow reconciliation ownership is invalid")
		}
		newTask, err = p.crossProjectTaskStore.CreateCrossProjectWorkflowTaskFenced(taskObj, *crossProjectProvenance, workflowLease)
	} else if workflowLease != nil {
		creator, ok := p.store.(interface {
			CreateWorkflowTaskFenced(db.Task, int, pro_interfaces.WorkflowReconciliationLease) (db.Task, error)
		})
		if !ok {
			return db.Task{}, errors.New("workflow task fencing is unavailable")
		}
		newTask, err = creator.CreateWorkflowTaskFenced(taskObj, util.Config.MaxTasksPerTemplate, *workflowLease)
	} else {
		newTask, err = p.store.CreateTask(taskObj, util.Config.MaxTasksPerTemplate)
	}
	if err != nil {
		return
	}
	p.recorder().Record(auditContext, audit.Event{
		Kind: audit.TaskExecutionCreate, Target: audit.ResourceTarget(audit.TargetTask, newTask.ID, tpl.Name),
		ProjectID: projectID, Metadata: taskCreateMetadata(auditTrigger, newTask),
	})

	taskRunner := NewTaskRunner(newTask, p, username, p.keyInstallationService)

	if needAlias {
		// A unique, randomly-generated identifier that persists throughout the task's lifecycle.
		taskRunner.Alias = random.String(32)
	}

	err = taskRunner.populateDetails()
	if err != nil {
		taskRunner.Log("Error: " + err.Error())
		taskRunner.SetStatus(task_logger.TaskFailStatus)
		taskRunner.recordComplete(audit.SystemActor(audit.ComponentTaskRunner))
		return
	}

	// Persist survey secret variables as a task-bound, expiring access key so
	// any HA node can decrypt them at dispatch time (local or remote runner).
	// The plaintext never reaches the task row, API payloads, or events.
	if hasSurveySecrets(extraSecretVars) {
		err = p.encryptionService.CreateTaskSurveySecrets(
			projectID, newTask.ID, extraSecretVars, taskSecretExpireAt())
		if err != nil {
			taskRunner.Log("Error: failed to store survey secrets: " + err.Error())
			taskRunner.SetStatus(task_logger.TaskFailStatus)
			taskRunner.recordComplete(audit.SystemActor(audit.ComponentTaskRunner))
			return
		}
	}

	var job Job

	if util.Config.IsUseRemoteRunner() ||
		len(taskRunner.Template.EffectiveRunnerTags()) > 0 ||
		taskRunner.Inventory.RunnerTag != nil ||
		taskRunner.Task.ResolvedExecutorImage != nil {

		tags, matchMode, legacyTag := runnerPlacementPolicy(taskRunner.Template, taskRunner.Inventory)

		job = &RemoteJob{
			RunnerTag:          legacyTag,
			RunnerTags:         tags,
			RunnerTagMatchMode: matchMode,
			ExecutorImage:      taskRunner.Task.ResolvedExecutorImage,
			Task:               taskRunner.Task,
			taskPool:           p,
		}
	} else {
		app := db_lib.CreateApp(
			taskRunner.Template,
			taskRunner.Repository,
			taskRunner.Inventory,
			taskRunner)

		job = &LocalExecutor{
			Task:             taskRunner.Task,
			Template:         taskRunner.Template,
			Inventory:        taskRunner.Inventory,
			Repository:       taskRunner.Repository,
			Environment:      taskRunner.Environment,
			Secret:           extraSecretVars,
			Logger:           app.SetLogger(taskRunner),
			App:              app,
			KeyInstaller:     p.keyInstallationService,
			RepoLock:         p.repoLock,
			OutputsCollector: p.outputsCollector,
		}
	}

	taskRunner.setJob(job)

	p.register <- taskRunner

	taskRunner.createTaskEvent()

	return
}

func (p *TaskPool) addTaskWithAudit(
	ctx context.Context,
	trigger string,
	taskObj db.Task,
	templateSnapshot *db.Template,
	userID *int,
	username string,
	projectID int,
	needAlias bool,
	workflowLease *pro_interfaces.WorkflowReconciliationLease,
	crossProjectProvenance *db.CrossProjectTemplateProvenance,
) (db.Task, error) {
	return p.addTask(taskObj, templateSnapshot, userID, username, projectID, needAlias, workflowLease, crossProjectProvenance, ctx, trigger)
}

// requirePolicyGuardrailTaskAdmission closes internal persistence paths after
// Enhanced policy admission is configured. The evaluation record itself is
// subsequently validated and bound atomically by the persistence store.
func (p *TaskPool) requirePolicyGuardrailTaskAdmission(taskObj db.Task) error {
	if p != nil && p.policyGuardrailAdmission != nil &&
		(taskObj.PolicyGuardrailEvaluationID == nil || *taskObj.PolicyGuardrailEvaluationID <= 0) {
		return errors.New("policy guardrail evaluation is required before task persistence")
	}
	return nil
}

// resetTaskLifecycle clears what the server owns over a task's life. A new
// task built from an earlier one (a rerun) would otherwise carry that task's
// end time and runner assignment, and runner placement, which takes only
// tasks without an end, would never pick it up.
func resetTaskLifecycle(task *db.Task) {
	task.ID = 0
	task.Start = nil
	task.End = nil
	task.RunnerID = nil
	task.AssignmentGeneration = 0
	task.RunnerAssignedAt = nil
	task.RecoveryReason = ""
	task.PlacementDecision = nil
}
