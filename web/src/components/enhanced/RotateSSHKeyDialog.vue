<template>
  <EditDialog
    v-model="valueModel"
    test-id="rotateSSHKeyDialog"
    :title="$t('sshRotateTitle')"
    icon="mdi-refresh"
    :save-button-text="$t('sshRotate')"
    :save-disabled="rotationLoading"
    :max-width="640"
  >
    <template v-slot:form="{ onError, needSave, needReset }">
      <!-- The page rotates and closes the dialog; until then it stays open. -->
      <DialogForm
        v-if="rotationItem"
        class="generated-ssh-key-rotation"
        :need-save="needSave"
        :need-reset="needReset"
        :submit="requestRotation"
        @save="onError"
        @error="onError"
      >
        <v-alert density="compact" variant="tonal" type="warning" class="mb-3">
          {{ $t('sshRotateWarning') }}
        </v-alert>
        <ObjectRefsView
          object-title="access key"
          :object-refs="rotationRefs"
          :project-id="projectId"
          hide-warning
        />
        <v-select
          v-model="rotationAlgorithmModel"
          :items="algorithms"
          item-value="id"
          item-title="name"
          :label="$t('sshKeyAlgorithm')"
          variant="outlined"
          density="compact"
          :disabled="rotationLoading"
        />
        <v-progress-linear v-if="rotationLoading" indeterminate class="mb-2" />
        <v-alert
          v-if="rotationError"
          density="compact"
          variant="tonal"
          type="error"
        >{{ rotationError }}</v-alert>
      </DialogForm>
    </template>
  </EditDialog>
</template>

<script>
import ObjectRefsView from '@/components/ObjectRefsView.vue';
import EditDialog from '@/components/EditDialog.vue';
import DialogForm from '@/components/enhanced/DialogForm.vue';

export default {
  emits: ['rotate', 'update:modelValue', 'update:rotationAlgorithm'],
  components: { ObjectRefsView, EditDialog, DialogForm },
  props: {
    modelValue: Boolean,
    rotationItem: Object,
    rotationRefs: Object,
    projectId: Number,
    rotationAlgorithm: String,
    algorithms: Array,
    rotationLoading: Boolean,
    rotationError: String,
  },
  methods: {
    requestRotation() {
      this.$emit('rotate');
    },
  },
  computed: {
    valueModel: {
      get() { return this.modelValue; },
      set(value) { this.$emit('update:modelValue', value); },
    },
    rotationAlgorithmModel: {
      get() { return this.rotationAlgorithm; },
      set(value) { this.$emit('update:rotationAlgorithm', value); },
    },
  },
};
</script>

<style lang="scss" scoped>
@import './ssh-key-presentation';
</style>
