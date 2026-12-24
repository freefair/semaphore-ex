import { expect } from 'chai';
import InventoryForm from '@/components/InventoryForm.vue';

const context = { $t: (key, values) => ({ key, ...values }) };

describe('inventory file form validation', () => {
  it('accepts a path inside the selected repository', () => {
    expect(InventoryForm.methods.inventoryPathRule.call(context, 'inventories/prod/hosts')).to.equal(true);
  });

  it('explains how to replace an absolute path with a local repository', () => {
    expect(InventoryForm.methods.inventoryPathRule.call(context, '/etc/ansible/hosts')).to.deep.equal({
      key: 'inventory_path_absolute', dir: '/etc/ansible', file: 'hosts',
    });
  });

  it('rejects escapes using either path interpretation', () => {
    ['../hosts', 'dir\\sub/../../hosts'].forEach((value) => {
      expect(InventoryForm.methods.inventoryPathRule.call(context, value)).to.deep.equal({
        key: 'inventory_path_outside',
      });
    });
  });
});
