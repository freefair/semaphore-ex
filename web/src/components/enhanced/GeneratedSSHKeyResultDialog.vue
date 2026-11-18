<template>
  <EditDialog
    v-model="valueModel"
    test-id="generatedSSHKeyResultDialog"
    :title="$t('sshPublicKeyTitle')"
    icon="mdi-key"
    :cancel-button-text="$t('close')"
    :max-width="700"
  >
    <template v-slot:form>
      <div v-if="generatedKeyResult" class="generated-ssh-key-result">
        <v-alert density="compact" variant="tonal" type="info" class="mb-3">
          {{ $t('sshPrivateKeyStored') }}
        </v-alert>
        <div>{{ $t('sshKeyAlgorithm') }}: <code>{{ generatedKeyResult.algorithm }}</code></div>
        <div class="generated-ssh-key-fingerprint">
          {{ $t('sshKeyFingerprint') }}: <code>{{ generatedKeyResult.fingerprint }}</code>
        </div>
        <div style="position: relative">
          <pre
            class="pa-2 mt-3 generated-ssh-key-public"
            style="overflow: auto; background: #616161; color: white; border-radius: 6px"
          >{{ generatedKeyResult.public_key }}</pre>
          <CopyClipboardButton
            style="position: absolute; right: 0; top: 0; transform: scale(0.9);"
            :text="generatedKeyResult.public_key"
          />
        </div>
      </div>
    </template>
  </EditDialog>
</template>

<script>
import CopyClipboardButton from '@/components/CopyClipboardButton.vue';
import EditDialog from '@/components/EditDialog.vue';

export default {
  emits: ['update:modelValue'],
  components: { CopyClipboardButton, EditDialog },
  props: {
    modelValue: Boolean,
    generatedKeyResult: Object,
  },
  computed: {
    valueModel: {
      get() { return this.modelValue; },
      set(value) { this.$emit('update:modelValue', value); },
    },
  },
};
</script>

<style lang="scss" scoped>
@import './ssh-key-presentation';
</style>
