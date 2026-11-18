<template>
  <div>
    <v-btn color="primary" :loading="loading" @click="chooseContext">
      <v-icon start>mdi-refresh</v-icon>{{ $t('hostsRefresh') }}
    </v-btn>
    <EditDialog
      v-model="selecting"
      test-id="inventoryRefreshDialog"
      :title="$t('hostsRefresh')"
      icon="mdi-refresh"
      :save-button-text="$t('hostsContinue')"
      :save-disabled="!templateId"
      :max-width="560"
    >
      <template v-slot:form="{ onSave, onError, needSave, needReset }">
        <DialogForm
          :need-save="needSave"
          :need-reset="needReset"
          :submit="confirmTemplate"
          @save="onSave"
          @error="onError"
        >
          <p class="mb-3">{{ $t('hostsRefreshContext') }}</p>
          <v-alert v-if="error" type="error" variant="tonal">{{ error }}</v-alert>
          <v-alert v-else-if="!templates.length" type="info" variant="tonal">{{
            $t('hostsNoContext')
          }}</v-alert>
          <v-select
            v-else
            v-model="templateId"
            :items="templates"
            item-value="id"
            item-title="name"
            :label="$t('taskTemplates')"
            variant="outlined"
            density="compact"
          />
        </DialogForm>
      </template>
    </EditDialog>
    <NewTaskDialog
      v-if="template"
      v-model="starting"
      :template="template"
      :project-id="projectId"
      :user-permissions="userPermissions"
      :is-admin="isAdmin"
      :source-task="sourceTask"
      :can-read="canReadProject"
      @save="$emit('started', $event.item)"
    />
  </div>
</template>
<script>
import ProjectAccess from '@/components/enhanced/ProjectAccess';
import axios from 'axios';
import NewTaskDialog from '@/components/NewTaskDialog.vue';
import { getErrorMessage } from '@/lib/error';
import { USER_PERMISSIONS } from '@/lib/constants';
import EditDialog from '@/components/EditDialog.vue';
import DialogForm from '@/components/enhanced/DialogForm.vue';

export default {
  mixins: [ProjectAccess],
  emits: ['started'],
  components: { NewTaskDialog, EditDialog, DialogForm },
  props: {
    projectId: Number,
    inventoryId: Number,
    userPermissions: Number,
    isAdmin: Boolean,
  },
  data: () => ({
    templates: [],
    templateId: null,
    template: null,
    selecting: false,
    starting: false,
    loading: false,
    error: null,
  }),
  computed: {
    canReadProject() {
      return this.projectCan(USER_PERMISSIONS.readProject);
    },
    sourceTask() {
      return {
        inventory_id: this.inventoryId,
        params: { inventory_refresh: true },
        message: this.$t('hostsRefresh'),
      };
    },
  },
  methods: {
    async chooseContext() {
      this.loading = true;
      this.error = null;
      this.templateId = null;
      try {
        const { data } = await axios.get(`/api/project/${this.projectId}/templates`);
        this.templates = data.filter(
          (template) => template.app === 'ansible'
            && (template.inventory_id === this.inventoryId
              || template.task_params?.allow_override_inventory),
        );
        if (this.templates.length === 1) this.templateId = this.templates[0].id;
      } catch (error) {
        this.error = getErrorMessage(error);
        this.templates = [];
      } finally {
        this.loading = false;
        this.selecting = true;
      }
    },
    // Runs as the dialog's action: a failure keeps the dialog open with its
    // message instead of closing it.
    async confirmTemplate() {
      this.error = null;
      await this.openTask();
      if (this.error) {
        throw new Error(this.error);
      }
    },

    async openTask() {
      try {
        this.template = (
          await axios.get(`/api/project/${this.projectId}/templates/${this.templateId}`)
        ).data;
        this.selecting = false;
        await this.$nextTick();
        this.starting = true;
      } catch (error) {
        this.error = getErrorMessage(error);
      }
    },
  },
};
</script>
