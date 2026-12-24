import { expect } from 'chai';
import axios from 'axios';
import './local-storage-fixture';
import GlobalCredentials from '@/views/GlobalCredentials.vue';
import GrantedCredentials from '@/views/project/GrantedCredentials.vue';
import SecretStorages from '@/views/project/SecretStorages.vue';
import { GLOBAL_PERMISSIONS, USER_PERMISSIONS } from '@/lib/constants';

describe('Global credential administration', () => {
  let originalGet;
  let originalPost;
  let originalDelete;

  beforeEach(() => {
    originalGet = axios.get;
    originalPost = axios.post;
    originalDelete = axios.delete;
  });

  afterEach(() => {
    axios.get = originalGet;
    axios.post = originalPost;
    axios.delete = originalDelete;
  });

  it('keeps administration and project permissions independent', () => {
    expect(GLOBAL_PERMISSIONS.manageCredentialMetadata).to.equal(16);
    expect(GLOBAL_PERMISSIONS.rotateCredentials).to.equal(32);
    expect(GLOBAL_PERMISSIONS.grantCredentials).to.equal(64);
    expect(USER_PERMISSIONS.listGrantedCredentials).to.equal(1024);
    expect(USER_PERMISSIONS.consumeGrantedCredentials).to.equal(2048);
  });

  it('submits local material write-only and clears it after success', async () => {
    let request;
    axios.post = async (url, body) => {
      request = { url, body };
      return { data: { id: 7 } };
    };
    const context = {
      createForm: GlobalCredentials.data().createForm,
      assertMaterial: GlobalCredentials.methods.assertMaterial,
      materialPayload: GlobalCredentials.methods.materialPayload,
      load: async () => {},
    };
    context.createForm.displayName = 'Registry';
    context.createForm.stringValue = 'must-not-remain';

    await GlobalCredentials.methods.createCredential.call(context);

    expect(request).to.deep.equal({
      url: '/api/global-credentials',
      body: {
        type: 'string',
        display_name: 'Registry',
        material: { string_value: 'must-not-remain' },
      },
    });
    expect(context.createForm.stringValue).to.equal('');
  });

  it('clears rotation material after a failed request and reports the error to the dialog', async () => {
    axios.post = async () => { throw new Error('failed'); };
    const context = {
      rotateForm: {
        id: 7,
        revision: 2,
        materialKind: 'local_encrypted',
        stringValue: 'must-not-remain',
      },
      assertMaterial: GlobalCredentials.methods.assertMaterial,
      materialPayload: GlobalCredentials.methods.materialPayload,
      load: async () => {},
    };

    let failure;
    try {
      await GlobalCredentials.methods.rotateCredential.call(context);
    } catch (error) {
      failure = error;
    }

    expect(failure.message).to.equal('failed');
    expect(context.rotateForm.stringValue).to.equal('');
  });

  it('serializes external references without a local value', () => {
    const result = GlobalCredentials.methods.materialPayload({
      materialKind: 'external_reference',
      provider: 'openbao',
      providerId: 'primary',
      mount: 'kv',
      path: 'team/registry',
      version: '3',
      field: 'token',
      stringValue: 'ignored',
    });

    expect(result).to.deep.equal({
      external_reference: {
        provider: 'openbao',
        provider_id: 'primary',
        mount: 'kv',
        path: 'team/registry',
        version: 3,
        field: 'token',
      },
    });
  });

  it('uses the dedicated selector endpoint when managing grants', async () => {
    const calls = [];
    axios.get = async (url) => {
      calls.push(url);
      return { data: [] };
    };
    const context = {
      grantCredential: { id: 9 },
      grants: [],
      grantProjects: [],
      grantError: null,
    };

    await GlobalCredentials.methods.loadGrants.call(context);
    expect(context.grantError).to.equal(null);

    expect(calls).to.have.members([
      '/api/global-credentials/9/grants?count=100&offset=0',
      '/api/global-credentials/grant-projects',
    ]);
  });

  it('uses revisions for revoke and delete operations', async () => {
    const requests = [];
    axios.post = async (url, body) => { requests.push({ method: 'post', url, body }); };
    axios.delete = async (url) => { requests.push({ method: 'delete', url }); };
    const context = {
      grantCredential: { id: 9 },
      grantSaving: false,
      grantError: null,
      loadGrants: async () => {},
      loadImpact: async () => {},
      changeGrants: GlobalCredentials.methods.changeGrants,
    };

    await GlobalCredentials.methods.setGrantStatus.call(context, { id: 4, revision: 3 }, 'revoke');
    await GlobalCredentials.methods.deleteGrant.call(context, { id: 4, revision: 4 });

    expect(requests).to.deep.equal([
      {
        method: 'post',
        url: '/api/global-credentials/9/grants/4/revoke',
        body: { revision: 3 },
      },
      {
        method: 'delete',
        url: '/api/global-credentials/9/grants/4?expected_revision=4',
      },
    ]);
  });

  it('refreshes impact immediately after creating a grant', async () => {
    const calls = [];
    axios.post = async () => ({ data: {} });
    axios.get = async (url) => {
      calls.push(url);
      if (url.endsWith('/impact')) {
        return { data: { credential_id: 9, active_grant_count: 1 } };
      }
      return { data: [] };
    };
    const context = {
      grantCredential: { id: 9 },
      grantForm: {
        projectId: 4, reference: true, consume: true, expiresAt: '',
      },
      grantSaving: false,
      grants: [],
      grantProjects: [],
      grantError: null,
      impact: { credential_id: 9, active_grant_count: 0 },
      loadGrants: GlobalCredentials.methods.loadGrants,
      loadImpact: GlobalCredentials.methods.loadImpact,
      changeGrants: GlobalCredentials.methods.changeGrants,
    };

    await GlobalCredentials.methods.createGrant.call(context);

    expect(context.grantError).to.equal(null);
    expect(calls).to.include('/api/global-credentials/9/impact');
    expect(context.impact.active_grant_count).to.equal(1);
  });

  it('does not render a fake version for denied pre-resolution attempts', () => {
    const context = { $t: (key) => key };
    expect(GlobalCredentials.methods.usageVersionLabel.call(context, {
      credential_version: 0,
      version_fingerprint: '',
    })).to.equal('gcNotResolved');
    expect(GlobalCredentials.methods.usageVersionLabel.call(context, { credential_version: 2 })).to.equal('v2');
  });

  it('loads value-free usage history and impact before credential changes', async () => {
    const calls = [];
    axios.get = async (url) => {
      calls.push(url);
      if (url.endsWith('/impact')) {
        return {
          data: {
            credential_id: 9,
            usage_count: 3,
            project_count: 2,
            active_grant_count: 1,
          },
        };
      }
      return {
        data: [{
          id: 4,
          snapshot: { credential_id: 9, task_id: 8, outcome: 'allowed' },
        }],
      };
    };
    const context = {
      usageCredential: null,
      usage: [],
      usageDialog: false,
      usageLoading: false,
      usageError: null,
      impact: null,
      enabledDialog: false,
      enabledTarget: null,
      loadImpact: GlobalCredentials.methods.loadImpact,
    };

    await GlobalCredentials.methods.openUsage.call(context, { id: 9, display_name: 'Registry' });
    await GlobalCredentials.methods.openEnabledChange.call(context, { id: 9 }, false);

    expect(calls).to.deep.equal([
      '/api/global-credentials/9/usage?count=100',
      '/api/global-credentials/9/impact',
    ]);
    expect(context.usage[0].snapshot)
      .not.to.have.any.keys('value', 'material', 'external_reference');
    expect(context.impact.usage_count).to.equal(3);
    expect(context.enabledTarget.enabled).to.equal(false);
    expect(context.enabledDialog).to.equal(true);
    expect(context.usageError).to.equal(null);
  });

  it('lists what a deletion affects before the name is typed', async () => {
    const dependents = {
      grants: [{ project_id: 4, project_name: 'Web', status: 'active' }],
      references: [{
        project_id: 4, project_name: 'Web', environment_id: 8, environment_name: 'Production', name: 'token', target: 'var',
      }],
    };
    axios.get = async (url) => {
      expect(url).to.equal('/api/global-credentials/9/dependents');
      return { data: dependents };
    };
    const context = {
      canGrant: true, deleteDialog: false, deleteTarget: null, deleteConfirmation: 'stale', dependents: null, pageError: null,
    };

    await GlobalCredentials.methods.openDelete.call(context, { id: 9, revision: 3, display_name: 'Registry' });

    expect(context.deleteDialog).to.equal(true);
    expect(context.deleteConfirmation).to.equal('');
    expect(context.dependents).to.deep.equal(dependents);
    const confirmed = (typed) => GlobalCredentials.computed.deleteConfirmed.call({
      deleteTarget: context.deleteTarget, dependents, deleteConfirmation: typed,
    });
    expect(confirmed('')).to.equal(false);
    expect(confirmed('registry')).to.equal(false);
    expect(confirmed('Registry')).to.equal(true);
  });

  it('shows counts instead of project names without the grant permission', async () => {
    const calls = [];
    axios.get = async (url) => {
      calls.push(url);
      return {
        data: {
          credential_id: 9, usage_count: 1, project_count: 1, active_grant_count: 2,
        },
      };
    };
    const context = {
      canGrant: false,
      deleteDialog: false,
      deleteTarget: null,
      deleteConfirmation: '',
      dependents: null,
      impact: null,
      loadImpact: GlobalCredentials.methods.loadImpact,
    };

    await GlobalCredentials.methods.openDelete.call(context, { id: 9, revision: 3, display_name: 'Registry' });

    expect(calls).to.deep.equal(['/api/global-credentials/9/impact']);
    expect(context.dependents).to.deep.equal({ restricted: true, grants: [], references: [] });
    expect(context.impact.active_grant_count).to.equal(2);
  });

  [true, false].forEach((canGrant) => {
    it(`keeps a failed deletion preview in its dialog (grant permission: ${canGrant})`, async () => {
      axios.get = async () => { throw new Error('Preview unavailable'); };
      const context = {
        canGrant,
        deleteDialog: false,
        deleteTarget: null,
        deleteConfirmation: '',
        dependents: null,
        deleteError: null,
        pageError: null,
        loadImpact: GlobalCredentials.methods.loadImpact,
      };
      await GlobalCredentials.methods.openDelete.call(context, { id: 9, display_name: 'Registry' });
      expect(context.deleteDialog).to.equal(true);
      expect(context.dependents).to.equal(null);
      expect(context.deleteError).to.equal('Preview unavailable');
      expect(context.pageError).to.equal(null);
      expect(GlobalCredentials.computed.deleteConfirmed.call(context)).to.equal(false);
    });
  });

  it('deletes with the revision and the typed name', async () => {
    let deleted;
    axios.delete = async (url) => { deleted = url; };
    let reloaded = false;
    const context = {
      deleteTarget: { id: 9, revision: 3, display_name: 'Deploy & Co' },
      deleteConfirmation: 'Deploy & Co',
      load: async () => { reloaded = true; },
    };

    await GlobalCredentials.methods.deleteCredential.call(context);

    expect(deleted).to.equal('/api/global-credentials/9?expected_revision=3&confirm_name=Deploy+%26+Co');
    expect(reloaded).to.equal(true);
  });
});

describe('Project granted credential selection', () => {
  let originalGet;

  beforeEach(() => { originalGet = axios.get; });
  afterEach(() => { axios.get = originalGet; });

  it('loads only project-scoped safe metadata and selects by stable ID', async () => {
    const calls = [];
    axios.get = async (url) => {
      calls.push(url);
      return { data: [{ credential_id: 11, display_name: 'Registry', operations: 3 }] };
    };
    const context = {
      projectId: 5,
      allowed: true,
      loading: false,
      items: [],
      selectedId: null,
      notifyError: () => { throw new Error('unexpected failure'); },
    };

    await GrantedCredentials.methods.load.call(context);
    context.selectedId = 11;

    expect(calls).to.deep.equal(['/api/project/5/granted-credentials?count=100&offset=0']);
    expect(context.items[0]).not.to.have.any.keys('fingerprint', 'owner_user_id', 'external_reference', 'string_value', 'encrypted_material');
    expect(context.selectedId).to.equal(11);
  });

  it('does not call the API without the list permission', async () => {
    let called = false;
    axios.get = async () => { called = true; return { data: [] }; };

    await GrantedCredentials.methods.load.call({ allowed: false });

    expect(called).to.equal(false);
  });

  it('keeps the Granted tab independent from an edition prop', () => {
    expect(SecretStorages.props).not.to.have.property('isPro');
  });
});
