import { expect } from 'chai';
import { h } from 'vue';
import { mount } from '@vue/test-utils';
import DialogForm from '@/components/enhanced/DialogForm.vue';

const flush = async () => new Promise((resolve) => { setTimeout(resolve, 0); });

function mountForm(submit, valid = true) {
  return mount(DialogForm, {
    props: { submit, testId: 'probe' },
    global: {
      stubs: {
        'v-form': {
          render() { return h('form', this.$slots.default && this.$slots.default()); },
          methods: { validate: async () => ({ valid }), resetValidation: () => {} },
        },
        'v-alert': {
          props: ['modelValue'],
          render() { return this.modelValue ? h('div', { class: 'alert' }, this.$slots.default()) : null; },
        },
      },
    },
  });
}

describe('DialogForm', () => {
  it('runs the action on needSave and emits save with its result', async () => {
    const wrapper = mountForm(async () => ({ id: 3 }));
    await wrapper.setProps({ needSave: true });
    await flush();

    expect(wrapper.emitted('save')).to.deep.equal([[{ id: 3 }]]);
    expect(wrapper.emitted('error')).to.equal(undefined);
    wrapper.unmount();
  });

  it('keeps the dialog open and shows the error above the fields', async () => {
    const wrapper = mountForm(async () => { throw new Error('Name already exists'); });
    await wrapper.setProps({ needSave: true });
    await flush();

    expect(wrapper.emitted('save')).to.equal(undefined);
    expect(wrapper.emitted('error')).to.deep.equal([[{ message: 'Name already exists' }]]);
    expect(wrapper.find('.alert').text()).to.equal('Name already exists');

    await wrapper.setProps({ needSave: false, needReset: true });
    expect(wrapper.find('.alert').exists()).to.equal(false);
    wrapper.unmount();
  });

  it('does not run the action when a field rule fails', async () => {
    let called = false;
    const wrapper = mountForm(async () => { called = true; }, false);
    await wrapper.setProps({ needSave: true });
    await flush();

    expect(called).to.equal(false);
    expect(wrapper.emitted('error')).to.have.length(1);
    wrapper.unmount();
  });
});
