import { expect } from 'chai';
import KeyForm from '@/components/KeyForm.vue';

const sources = [{
  provider: 'infisical',
  provider_id: 'storage-2',
  name: 'Shared Infisical',
  source: 'database',
  scopes: [{ project_id: 'infra', environment: 'prod', path: 'apps/web' }],
  unattended: true,
}, {
  provider: 'openbao',
  provider_id: 'storage-3',
  name: 'Attended only',
  source: 'database',
  scopes: [{ project_id: 'secret', environment: '', path: 'apps' }],
  unattended: false,
}];

function context(item = {}) {
  const ctx = {
    item: { source_storage_type: 'vault', ...item },
    globalSources: sources,
    globalForm: null,
    secretStorages: [{ id: 5, type: 'vault', name: 'Project Vault' }],
    runtimeSecretStorages: [{ id: 5, type: 'vault', name: 'Project Vault' }],
    $t: (key, args) => (args ? `${key}:${args.name}` : key),
  };
  ctx.selectGlobalSource = KeyForm.methods.selectGlobalSource.bind(ctx);
  Object.defineProperty(ctx, 'sourceStorageType', { get: () => ctx.item.source_storage_type });
  return ctx;
}

describe('Key Store keys from a global storage', () => {
  it('offers only global storages whose grant allows reads without a starting user', () => {
    const ctx = context();
    expect(KeyForm.computed.storageChoices.call(ctx)).to.deep.equal([
      { id: 5, type: 'vault', name: 'Project Vault' },
      { id: 'global:storage-2', name: 'keyGlobalStorage:Shared Infisical' },
    ]);
  });

  it('switches the key to the global source and back', () => {
    const ctx = context({ source_storage_id: 5 });
    KeyForm.computed.storageChoice.set.call(ctx, 'global:storage-2');
    expect(ctx.item.source_storage_type).to.equal('global');
    expect(ctx.item.source_storage_id).to.equal(null);
    expect(ctx.globalForm.provider).to.equal('infisical');
    expect(KeyForm.computed.storageChoice.get.call(ctx)).to.equal('global:storage-2');

    Object.assign(ctx.globalForm, {
      mount: 'infra', environment: 'prod', path: 'apps/web', field: 'TOKEN',
    });
    expect(KeyForm.computed.globalReferenceComplete.call(ctx)).to.equal(true);
    ctx.globalForm.path = 'apps/billing';
    expect(KeyForm.computed.globalReferenceComplete.call(ctx), 'outside the project scope').to.equal(false);

    KeyForm.computed.storageChoice.set.call(ctx, 5);
    expect(ctx.item.source_storage_type).to.equal('vault');
    expect(ctx.item.source_storage_id).to.equal(5);
    expect(ctx.globalForm).to.equal(null);
  });

  it('stores the picked reference in the key and restores it on edit', () => {
    const ctx = context();
    KeyForm.computed.storageChoice.set.call(ctx, 'global:storage-2');
    Object.assign(ctx.globalForm, {
      mount: 'infra', environment: 'prod', path: 'apps/web', field: 'TOKEN',
    });
    KeyForm.watch.globalForm.handler.call(ctx, ctx.globalForm);
    expect(JSON.parse(ctx.item.source_storage_key)).to.deep.equal({
      provider: 'infisical', provider_id: 'storage-2', mount: 'infra', environment: 'prod', path: 'apps/web', version: 0, field: 'TOKEN',
    });

    const edited = context({ source_storage_type: 'global', source_storage_key: ctx.item.source_storage_key });
    KeyForm.methods.afterLoadData.call(edited);
    expect(edited.globalForm.field).to.equal('TOKEN');
    expect(KeyForm.computed.storageChoice.get.call(edited)).to.equal('global:storage-2');
  });
});
