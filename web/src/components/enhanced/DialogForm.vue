<!--
The form body of an EditDialog for fork dialogs whose content is not an ItemFormBase form.
It answers the dialog's needSave like an ItemFormBase form does: it validates, runs `submit`,
emits `save` on success so the dialog closes, and otherwise shows the error above the fields
and emits `error` so the dialog stays open. One look and one error position for every dialog.
-->
<template>
  <v-form
    ref="form"
    v-model="formValid"
    :data-testid="testId"
    :data-state="saving ? 'loading' : (formError ? 'error' : 'ready')"
    @submit.prevent
  >
    <v-alert
      :model-value="!!formError"
      color="error"
      class="mb-6"
      :data-testid="testId ? `${testId}-error` : undefined"
    >{{ formError }}</v-alert>

    <slot :saving="saving"></slot>
  </v-form>
</template>

<script>
import { getErrorMessage } from '@/lib/error';

export default {
  props: {
    needSave: Boolean,
    needReset: Boolean,
    // Runs the dialog's action; its resolved value is passed to the dialog's save event.
    submit: { type: Function, required: true },
    testId: String,
  },

  emits: ['save', 'error'],

  data() {
    return {
      formValid: false,
      formError: null,
      saving: false,
    };
  },

  watch: {
    async needSave(value) {
      if (value) await this.save();
    },

    needReset(value) {
      if (value) {
        this.formError = null;
        if (this.$refs.form) this.$refs.form.resetValidation();
      }
    },
  },

  methods: {
    async save() {
      this.formError = null;
      const { valid } = await this.$refs.form.validate();
      if (!valid) {
        this.$emit('error', {});
        return;
      }
      this.saving = true;
      try {
        const result = await this.submit();
        this.$emit('save', result === undefined ? {} : result);
      } catch (error) {
        this.formError = getErrorMessage(error);
        this.$emit('error', { message: this.formError });
      } finally {
        this.saving = false;
      }
    },
  },
};
</script>
