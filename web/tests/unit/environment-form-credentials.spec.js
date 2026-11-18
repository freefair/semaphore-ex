import { expect } from 'chai';
import { h } from 'vue';
import { mount } from '@vue/test-utils';
import EnvironmentForm from '@/components/EnvironmentForm.vue';
import mockAxios, { httpError } from './helpers/axiosMock';

const FormStub = {
  render: () => h('form'),
  methods: { validate: async () => ({ valid: true }), resetValidation: () => {} },
};
const Host = {
  extends: EnvironmentForm,
  components: { FormStub },
  render() { return h(FormStub, { ref: 'form' }); },
  methods: { $t: (key) => key },
};
const flush = async () => new Promise((resolve) => { setTimeout(resolve, 0); });

describe('variable group global credential references', () => {
  let http;
  let wrapper;
  let granted;
  let sources;
  const group = {
    id: 1,
    name: 'Deploy',
    json: '{}',
    env: '{}',
    credentials: [{ name: 'TF_VAR_license', target: 'env', credential_id: 4 }],
  };

  beforeEach(() => {
    granted = () => [
      { credential_id: 4, display_name: 'License server', operations: 3 },
      { credential_id: 5, display_name: 'Consume only', operations: 2 },
      { credential_id: 6, display_name: 'Reference only', operations: 1 },
    ];
    sources = () => [{
      provider: 'infisical',
      provider_id: 'storage-2',
      name: 'Shared Infisical',
      source: 'database',
      scopes: [{ project_id: 'infra', environment: 'prod', path: 'apps/web' }],
    }];
    http = mockAxios();
    http.respond((req) => {
      if (['put', 'post'].includes(req.method)) return req.data;
      if (req.url.includes('/granted-credentials')) return granted();
      if (req.url.endsWith('/global-secret-sources')) return sources();
      if (req.url.endsWith('/secret_storages')) return [];
      return JSON.parse(JSON.stringify(group));
    });
  });
  afterEach(() => { wrapper?.unmount(); http.restore(); });

  it('marks a reference to a deleted credential as broken and keeps it', async () => {
    group.credentials = [{ name: 'TF_VAR_license', target: 'env', credential_id: 99 }];
    wrapper = mount(Host, { props: { projectId: 7, itemId: 1 } });
    await flush();

    const [row] = wrapper.vm.credentials;
    expect(wrapper.vm.credentialBroken(row)).to.equal(true);
    expect(wrapper.vm.credentialChoices(row)).to.deep.include({ title: 'varGroupGlobalCredentialUnavailable', value: 99 });

    row.credential_id = 4;
    expect(wrapper.vm.credentialBroken(row)).to.equal(false);
    group.credentials = [{ name: 'TF_VAR_license', target: 'env', credential_id: 4 }];
  });

  it('offers only credentials the project may reference and saves the references', async () => {
    wrapper = mount(Host, { props: { projectId: 7, itemId: 1 } });
    await flush();

    expect(wrapper.vm.credentials).to.deep.equal(group.credentials);
    expect(wrapper.vm.credentialChoices(wrapper.vm.credentials[0])).to.deep.equal([
      { title: 'License server', value: 4 },
      { title: 'varGroupSecretFromSource', value: 'source:storage-2' },
    ]);

    wrapper.vm.addCredential();
    Object.assign(wrapper.vm.credentials[1], { name: 'license_key', target: 'var', credential_id: 4 });
    await wrapper.vm.save();

    const saved = http.requests.find((req) => req.method === 'put');
    expect(saved.data.credentials).to.deep.equal([
      { name: 'TF_VAR_license', target: 'env', credential_id: 4 },
      { name: 'license_key', target: 'var', credential_id: 4 },
    ]);
  });

  it('reads every page of granted credentials', async () => {
    const page = (offset, size) => Array.from({ length: size }, (_, index) => ({
      credential_id: offset + index + 10, display_name: `Credential ${offset + index}`, operations: 3,
    }));
    granted = () => [];
    http.respond((req) => {
      if (['put', 'post'].includes(req.method)) return req.data;
      if (req.url.includes('/granted-credentials')) {
        const offset = Number(new URL(req.url, 'http://x').searchParams.get('offset'));
        return offset === 0 ? page(0, 100) : page(100, 5);
      }
      if (req.url.endsWith('/secret_storages')) return [];
      return JSON.parse(JSON.stringify(group));
    });
    wrapper = mount(Host, { props: { projectId: 7, itemId: 1 } });
    await flush();
    await flush();

    expect(wrapper.vm.grantedCredentials).to.have.length(105);
  });

  it('keeps a reference whose grant ended visible', async () => {
    granted = () => [];
    wrapper = mount(Host, { props: { projectId: 7, itemId: 1 } });
    await flush();

    const [choice] = wrapper.vm.credentialChoices(wrapper.vm.credentials[0]);
    expect(choice.value).to.equal(4);
  });

  it('shows the references read-only when the role may not list credentials', async () => {
    granted = () => { throw httpError(403, {}); };
    wrapper = mount(Host, { props: { projectId: 7, itemId: 1 } });
    await flush();

    expect(wrapper.vm.formError).to.equal(null);
    expect(wrapper.vm.grantedCredentials).to.equal(null);
    expect(wrapper.vm.credentials).to.have.length(1);
  });

  it('reads a secret straight from a global storage the project may use', async () => {
    wrapper = mount(Host, { props: { projectId: 7, itemId: 1 } });
    await flush();

    wrapper.vm.addCredential();
    const row = wrapper.vm.credentials[1];
    row.name = 'DB_PASSWORD';
    expect(wrapper.vm.credentialChoices(row)).to.deep.include({
      title: 'varGroupSecretFromSource', value: 'source:storage-2',
    });

    wrapper.vm.chooseCredential(row, 'source:storage-2');
    expect(wrapper.vm.secretPickerDialog).to.equal(true);
    expect(wrapper.vm.secretPickerForm.provider).to.equal('infisical');

    Object.assign(wrapper.vm.secretPickerForm, {
      mount: 'infra', environment: 'prod', path: 'apps/billing', field: 'DB_PASSWORD',
    });
    let refused;
    try { await wrapper.vm.useSecret(); } catch (error) { refused = error; }
    expect(refused, 'a secret outside the project scope is refused in the form').to.not.equal(undefined);

    wrapper.vm.secretPickerForm.path = 'apps/web';
    await wrapper.vm.useSecret();
    expect(wrapper.vm.credentialChoiceValue(row)).to.equal('secret');
    expect(wrapper.vm.credentialBroken(row)).to.equal(false);

    await wrapper.vm.save();
    const saved = http.requests.find((req) => req.method === 'put');
    expect(saved.data.credentials[1]).to.deep.equal({
      name: 'DB_PASSWORD',
      target: 'env',
      credential_id: 0,
      secret: {
        provider: 'infisical',
        provider_id: 'storage-2',
        mount: 'infra',
        environment: 'prod',
        path: 'apps/web',
        version: 0,
        field: 'DB_PASSWORD',
      },
    });

    wrapper.vm.chooseCredential(row, 4);
    expect(row.secret).to.equal(undefined, 'choosing a credential replaces the secret');
  });

  it('marks a secret the project may no longer read as broken', async () => {
    group.credentials = [{
      name: 'DB_PASSWORD',
      target: 'env',
      credential_id: 0,
      secret: {
        provider: 'infisical', provider_id: 'storage-9', mount: 'infra', environment: 'prod', path: 'apps/web', version: 0, field: 'DB_PASSWORD',
      },
    }];
    try {
      wrapper = mount(Host, { props: { projectId: 7, itemId: 1 } });
      await flush();
      expect(wrapper.vm.credentialBroken(wrapper.vm.credentials[0])).to.equal(true);
    } finally {
      group.credentials = [{ name: 'TF_VAR_license', target: 'env', credential_id: 4 }];
    }
  });

  it('validates names per target', async () => {
    wrapper = mount(Host, { props: { projectId: 7, itemId: 1 } });
    await flush();
    const rule = (target) => wrapper.vm.credentialNameRule({ target });

    expect(rule('env')('TF_VAR_token')).to.equal(true);
    expect(rule('env')('1TOKEN')).to.not.equal(true);
    expect(rule('var')('license_key')).to.equal(true);
    expect(rule('var')('LicenseKey')).to.not.equal(true);
    expect(rule('env')('TF_VAR_license')).to.equal(true);
    wrapper.vm.addCredential();
    wrapper.vm.credentials[1].name = 'TF_VAR_license';
    expect(rule('env')('TF_VAR_license')).to.not.equal(true);
  });
});
