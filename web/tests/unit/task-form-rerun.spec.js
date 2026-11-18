import { expect } from 'chai';
import TaskForm from '@/components/TaskForm.vue';

describe('TaskForm rerun', () => {
  it('starts from the earlier task inputs without its lifecycle', () => {
    const context = {
      template: { id: 5 },
      canOverrideSSHKeys: false,
      normalizeSelectValues: () => {},
      clearDeploymentWindowBlock: () => {},
    };

    TaskForm.methods.assignItem.call(context, {
      id: 41,
      template_id: 5,
      status: 'success',
      created: '2026-11-18T09:00:00Z',
      start: '2026-11-18T09:00:01Z',
      end: '2026-11-18T09:01:00Z',
      user_id: 2,
      schedule_id: 7,
      assignment_generation: 2,
      runner_assigned_at: '2026-11-18T09:00:01Z',
      recovery_reason: 'runner_lost',
      message: 'deploy again',
      git_branch: 'main',
      environment: '{"region":"eu"}',
      params: { limit: 'web' },
    });

    expect(context.item).to.not.have.any.keys(
      'id',
      'status',
      'created',
      'start',
      'end',
      'user_id',
      'schedule_id',
      'assignment_generation',
      'runner_assigned_at',
      'recovery_reason',
    );
    expect(context.item.message).to.equal('deploy again');
    expect(context.item.git_branch).to.equal('main');
    expect(context.item.params).to.deep.equal({ limit: 'web' });
    expect(context.editedEnvironment).to.deep.equal({ region: 'eu' });
  });
});
