<template>
  <v-form
    ref="form"
    v-model="formValid"
    v-if="isLoaded()"
    @submit.prevent="save()"
    class="task-form-layout"
    data-testid="newTask-form"
    :data-state="formSaving ? 'loading' : (formError
      ? 'error'
      : ((template.type === 'deploy' && buildTasks == null)
        || (needInventory && inventory == null) ? 'loading' : 'ready'))"
  >
    <div class="task-form-inputs">
      <v-alert v-if="inventoryRefresh" type="info" variant="tonal" density="compact">
        {{ $t('hostsRefreshContext') }}
      </v-alert>
      <v-alert
      :model-value="!!formError"
      color="error"
      class="pb-2"
      data-testid="newTask-error"
    >{{ formError }}
    </v-alert>

      <v-alert
        color="blue"
        theme="dark"
        closable
        density="compact"
        @update:model-value="item.commit_hash=null"
        v-model="hasCommit"
        class="overflow-hidden mt-2"
        data-testid="newTask-commit"
      >
        <div
          style="font-weight: bold;"
        >
          <v-icon size="small">mdi-source-fork</v-icon>
          {{ (item.commit_hash || '').substr(0, 10) }}
        </div>
        <div v-if="sourceTask && sourceTask.commit_message">
          {{ sourceTask.commit_message.substring(0, 50) }}
        </div>
      </v-alert>

      <v-autocomplete
        v-if="buildTasks != null && template.type === 'deploy'"
        v-model="item.build_task_id"
        :label="$t('buildVersion')"
        :items="buildTasks"
        item-value="id"
        :item-title="(itm) => getTaskMessage(itm)"
        :rules="[v => !!v || $t('build_version_required')]"
        required
        :disabled="formSaving"
        variant="outlined"
        density="compact"
        class="TaskForm__text"
        data-testid="newTask-buildVersion"
      />

      <v-skeleton-loader
        v-else-if="template.type === 'deploy'"
        type="card"
        height="54"
        style="margin-bottom: 16px; margin-top: 4px;"
      ></v-skeleton-loader>

      <v-text-field
        v-model="item.message"
        :label="$t('messageOptional')"
        :disabled="formSaving"
        variant="outlined"
        density="compact"
        data-testid="newTask-message"
      />

      <TaskSSHKeys
        v-if="canOverrideSSHKeys"
        :project-id="template.project_id || projectId"
        :template="template"
        :model-value="item.ssh_keys"
        :disabled="formSaving"
        @update:model-value="item.ssh_keys = $event"
      />
      <p v-else class="text-body-medium">
        {{ $t(sameSSHKeyProject ? 'taskSSHKeysManaged' : 'taskSSHKeysCrossProject') }}
      </p>

      <div v-for="(v) in template.survey_vars || []" :key="v.name">

        <v-text-field
          v-if="v.type === 'secret'"
          :label="v.title"
          :hint="v.description"
          v-model="editedSecretEnvironment[v.name]"
          :required="v.required"
          class="masked-secret-input"
          :rules="[
              val => !v.required || !!val || v.title + $t('isRequired'),
            ]"
          variant="outlined"
          density="compact"
        />

        <v-select
          clearable
          v-else-if="v.type === 'enum' || v.type === 'select'"
          :label="v.title + (v.required ? ' *' : '')"
          :hint="v.description"
          v-model="editedEnvironment[v.name]"
          :required="v.required"
          :rules="[
            val => !v.required || (Array.isArray(val) ? val.length > 0 : val != null)
            || v.title + ' ' + $t('isRequired')
          ]"
          :items="v.values"
          item-title="name"
          item-value="value"
          variant="outlined"
          density="compact"
          :multiple="v.type === 'select'"
          :chips="v.type === 'select'"
        >
        <template v-if="v.type === 'select'" v-slot:selection="{ item, index }">
          <v-chip
            size="small"
            close
            @click:close="deleteItem(v.name, index)"
          >
            {{ item && item.name ? item.name : String(item) }}
          </v-chip>
        </template>
      </v-select>

        <v-textarea
          v-else-if="v.type === 'text'"
          :label="v.title + (v.required ? ' *' : '')"
          :hint="v.description"
          v-model="editedEnvironment[v.name]"
          :required="v.required"
          :rules="[
            val => !v.required || !!val || v.title + ' ' + $t('isRequired'),
          ]"
          rows="3"
          auto-grow
          variant="outlined"
          density="compact"
        />

        <v-text-field
          v-else
          :label="v.title + (v.required ? ' *' : '')"
          :hint="v.description"
          v-model="editedEnvironment[v.name]"
          :required="v.required"
          :rules="[
            val => !v.required || !!val || v.title + ' ' + $t('isRequired'),
            val => !val || v.type !== 'int' || /^\d+$/.test(val) ||
            v.title + ' ' + $t('mustBeInteger'),
          ]"
          variant="outlined"
          density="compact"
        />
      </div>

      <v-text-field
        v-model="git_branch"
        :label="fieldLabel('branch')"
        variant="outlined"
        density="compact"
        required
        :disabled="formSaving"
        v-if="canOverrideBranch"
      />

      <v-autocomplete
        v-model="inventory_id"
        :label="fieldLabel('inventory')"
        :items="inventory"
        item-value="id"
        item-title="name"
        variant="outlined"
        density="compact"
        required
        :disabled="formSaving"
        v-if="inventory != null && needInventory && !inventoryRefresh"
      ></v-autocomplete>

      <v-skeleton-loader
        v-else-if="needInventory && !inventoryRefresh"
        type="card"
        height="46"
        style="margin-bottom: 16px; margin-top: 4px;"
      ></v-skeleton-loader>

      <TaskParamsAnsibleForm
        v-if="template.app === 'ansible' && !inventoryRefresh"
        v-model="item.params"
        :app="template.app"
        :template-params="template.task_params || {}"
      />

      <TaskParamsTerraformForm
        v-else-if="['terraform', 'tofu', 'terragrunt'].includes(template.app)"
        v-model="item.params"
        :app="template.app"
        :template-params="template.task_params || {}"
      />

      <ArgsPicker
        v-if="template.allow_override_args_in_task"
        :vars="args"
        title="CLI args"
        @change="setArgs"
      />

      <DeploymentWindowOverride
        :block="deploymentWindowBlock"
        :message="deploymentWindowBlockMessage"
        :categories="deploymentWindowOverrideCategories"
        v-model:category="deploymentWindowOverrideCategory"
        v-model:reference="deploymentWindowOverrideReference"
        v-model:confirmed="deploymentWindowOverrideConfirmed"
        :disabled="formSaving"
        :format-date="formatDeploymentWindowDate"
      />
    </div>

    <div class="task-form-review">
      <div v-if="executionPreflightLoading" class="mt-4" role="status">
        <div class="text-body-large mb-2">{{ $t('executionPreflightLoading') }}</div>
        <v-progress-linear indeterminate />
      </div>
      <v-alert v-if="executionPreflightError" type="error" variant="tonal" class="mt-4">
        {{ executionPreflightError }}
        <v-btn variant="text" @click="refreshExecutionPreflight">{{ $t('retry') }}</v-btn>
      </v-alert>
      <ExecutionPreflightReview :plan="executionPreflight" />
    </div>

  </v-form>
</template>
<style scoped>
.task-form-layout {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  align-items: start;
  gap: 24px;
}

.task-form-inputs,
.task-form-review {
  min-width: 0;
}

@media (max-width: 959px) {
  .task-form-layout {
    grid-template-columns: minmax(0, 1fr);
    gap: 16px;
  }
}
</style>
<script>
import DeploymentWindowOverride from '@/components/enhanced/DeploymentWindowOverride.vue';
import createEnhancedState from '@/lib/enhanced/task-form-state';

import { enhancedComputed, enhancedMethods, enhancedWatch } from '@/lib/enhanced/task-form';

/* eslint-disable import/no-extraneous-dependencies,import/extensions */

import ItemFormBase from '@/components/ItemFormBase';
import axios from 'axios';
import ArgsPicker from '@/components/ArgsPicker.vue';
import AppFieldsMixin from '@/components/AppFieldsMixin';
import TaskParamsAnsibleForm from '@/components/TaskParamsAnsibleForm.vue';
import TaskParamsTerraformForm from '@/components/TaskParamsTerraformForm.vue';
import ExecutionPreflightReview from '@/components/ExecutionPreflightReview.vue';
import TaskSSHKeys from '@/components/enhanced/TaskSSHKeys.vue';
import PermissionsCheck from '@/components/PermissionsCheck';

export default {
  mixins: [ItemFormBase, AppFieldsMixin, PermissionsCheck],

  props: {
    template: Object,
    sourceTask: Object,
    inventoryRefresh: Boolean,
    // Without read_project nothing is listed to pick from, the template's own values are used.
    canRead: Boolean,
  },

  components: {
    DeploymentWindowOverride,
    TaskParamsAnsibleForm,
    TaskParamsTerraformForm,
    ArgsPicker,
    ExecutionPreflightReview,
    TaskSSHKeys,
  },

  data() {
    return {
      buildTasks: null,
      hasCommit: null,
      editedEnvironment: null,
      editedSecretEnvironment: null,
      cmOptions: {
        tabSize: 2,
        mode: 'application/json',
        lineNumbers: true,
        line: true,
        lint: true,
        indentWithTabs: false,
      },
      inventory: null,
      ...createEnhancedState(),
    };
  },

  computed: {
    ...enhancedComputed,
    sameSSHKeyProject() {
      return !this.template?.project_id
        || Number(this.template.project_id) === Number(this.projectId);
    },
    canOverrideSSHKeys() {
      return this.sameSSHKeyProject && this.can('project.access_keys.use');
    },
    needInventory() {
      return this.canRead && this.needField('inventory') && this.template.task_params?.allow_override_inventory;
    },

    // A monorepo is shared by every template on the repository's own branch, so
    // the task may not pick one even if the template still says it may.
    canOverrideBranch() {
      return this.needField('allow_override_branch')
        && this.template.allow_override_branch_in_task
        && !this.template.repository_monorepo;
    },

    args() {
      let res = this.item.arguments;

      if (res == null) {
        res = this.template.arguments;
      }

      if (res == null) {
        res = '[]';
      }

      return JSON.parse(res);
    },

    app() {
      return this.template.app;
    },

    inventory_id: {
      get() {
        return (this.item || {}).inventory_id || this.template.inventory_id;
      },
      set(newValue) {
        this.item.inventory_id = newValue;
      },
    },

    git_branch: {
      get() {
        // A cleared field keeps '' (sent as is): fall back to the template's branch only while
        // the task has none — in Vue 3 the getter re-runs after every edit.
        return (this.item || {}).git_branch ?? this.template.git_branch;
      },
      set(newValue) {
        this.item.git_branch = newValue;
      },
    },
  },

  watch: {
    ...enhancedWatch,
    needReset(val) {
      if (val) {
        if (this.item) {
          this.item.template_id = this.template.id;
        }
        this.buildTasks = null;
        this.inventory = null;
        // this.template = null;
      }
    },

    template(val) {
      if (this.item) {
        this.item.template_id = val?.id;
      }
    },

    sourceTask(val) {
      this.assignItem(val);
    },

    hasCommit(val) {
      if (val == null) {
        this.commit_hash = null;
      }
    },
  },

  created() {
    this.refreshItem();
  },

  beforeUnmount() {
    this.disposeExecutionPreflight();
  },

  methods: {
    ...enhancedMethods,

    setArgs(args) {
      this.item.arguments = JSON.stringify(args || []);
    },

    deleteItem(name, index) {
      if (Array.isArray(this.editedEnvironment?.[name])) {
        this.editedEnvironment[name].splice(index, 1);
      }
    },

    getTaskMessage(task) {
      let buildTask = task;

      while (buildTask.version == null && buildTask.build_task != null) {
        buildTask = buildTask.build_task;
      }

      if (!buildTask) {
        return '';
      }

      return buildTask.version + (buildTask.message ? ` — ${buildTask.message}` : '');
    },

    assignItem(val) {
      // A rerun starts from the earlier task's inputs only. What the server set
      // over that task's life (its end, runner assignment, status, origin)
      // would make the new task look finished, and no runner would claim it.
      const {
        id, status, created, start, end, user_id: userId, integration_id: integrationId,
        schedule_id: scheduleId, assignment_generation: assignmentGeneration,
        runner_assigned_at: runnerAssignedAt, recovery_reason: recoveryReason,
        placement_decision: placementDecision, requested_executor_image: requestedImage,
        resolved_executor_image: resolvedImage, artifacts, version, commit_message: commitMessage,
        workflow_run_id: workflowRunId, workflow_node_id: workflowNodeId,
        workflow_template_id: workflowTemplateId, workflow_version: workflowVersion,
        ...v
      } = val || {};

      // Vue 2 must observe editable fields before the review signature is cached.
      this.item = {
        template_id: this.template.id,
        message: '',
        arguments: null,
        git_branch: null,
        inventory_id: null,
        build_task_id: null,
        commit_hash: null,
        ...v,
        // API parameters are JSON data; nested lists must also belong to this form.
        params: JSON.parse(JSON.stringify(v.params || {})),
      };
      this.item.ssh_keys = this.canOverrideSSHKeys ? (v.ssh_keys ?? null) : null;

      this.editedEnvironment = JSON.parse(v.environment || '{}');
      this.editedSecretEnvironment = JSON.parse(v.secret || '{}');
      this.hasCommit = v.commit_hash != null;
      this.executionPreflight = null;
      this.executionPreflightPayloadSignature = null;
      this.clearDeploymentWindowBlock();

      this.normalizeSelectValues();
    },

    isLoaded() {
      return this.item != null && this.template != null;
    },

    beforeLoadData() {
      this.executionPreflightInitialized = false;
    },

    refreshItem() {
      this.assignItem(this.sourceTask);

      this.item.template_id = this.template.id;

      if (!this.item.params) {
        this.item.params = {};
      }

      ['tags', 'limit', 'skip_tags'].forEach((param) => {
        if (!this.item.params[param]) {
          this.item.params[param] = (this.template.task_params || {})[param];
        }
      });
    },

    async loadBuildTasks() {
      try {
        const builds = [];
        let before = 0;
        // Refreshes are task history, but cannot supply a deployable build.
        while (builds.length < 20) {
          // Each page depends on the cursor returned by the previous request.
          // eslint-disable-next-line no-await-in-loop
          const { data, headers } = await axios({
            method: 'get',
            url: `/api/project/${this.projectId}/templates/${this.template.build_template_id}/tasks/last?count=20${before ? `&before=${before}` : ''}`,
            responseType: 'json',
          });
          builds.push(...data.filter((task) => task.status === 'success'
            && !task.params?.inventory_refresh));
          if (data.length === 0 || headers['x-has-next'] === 'false') break;
          const next = data[data.length - 1].id;
          if (before && next >= before) break;
          before = next;
        }
        return builds.slice(0, 20);
      } catch (error) {
        if (error.response?.status === 404) return [];
        throw error;
      }
    },

    async afterLoadData() {
      this.refreshItem();

      [
        this.buildTasks,
        this.inventory,
      ] = await Promise.all([

        this.template.type === 'deploy' ? this.loadBuildTasks() : [],

        this.needInventory ? (await axios({
          keys: 'get',
          url: this.getInventoryUrl(),
          responseType: 'json',
        })).data : [],
      ]);

      if (this.item.build_task_id == null
        && this.buildTasks.length > 0
        && this.buildTasks.length > 0) {
        this.item.build_task_id = this.buildTasks[0].id;
      }

      ['tags', 'limit', 'skip_tags'].forEach((param) => {
        if (!this.item.params[param]) {
          this.item.params[param] = (this.template.task_params || {})[param];
        }
      });

      const defaultVars = (this.template.survey_vars || [])
        .filter((s) => s.default_value)
        .reduce((res, curr) => ({
          ...res,
          [curr.name]: curr.default_value,
        }), {});

      this.editedEnvironment = {
        ...defaultVars,
        ...this.editedEnvironment,
      };

      this.normalizeSelectValues();
      this.executionPreflightInitialized = true;
    },

    getInventoryUrl() {
      let res = `/api/project/${this.projectId}/inventory?app=${this.app}`;
      switch (this.app) {
        case 'terraform':
        case 'tofu':
          res += `&template_id=${this.template.id}`;
          break;
        default:
          break;
      }
      return res;
    },

    getItemsUrl() {
      return `/api/project/${this.projectId}/tasks`;
    },

    normalizeSelectValues() {
      if (!this.template || !this.template.survey_vars) return;
      this.template.survey_vars.forEach((sv) => {
        if (sv.type !== 'select') return;
        const cur = this.editedEnvironment[sv.name];
        if (cur == null || cur === '') {
          this.editedEnvironment[sv.name] = [];
        } else if (!Array.isArray(cur)) {
          this.editedEnvironment[sv.name] = [cur];
        }
      });
    },
  },
};
</script>
<style lang="scss">
// The close button of the commit alert, as `.v-alert__dismissible` of Vuetify 2: centred on the
// alert's height and pulled 8 px into its padding (margin -16px -8px -16px 8px). Vuetify 4 puts it
// in the first row of the alert grid, 16 px from the text.
.TaskForm__commit > .v-alert__close {
  grid-row: 1 / -1;
  align-self: center;
  margin-inline: 8px -8px;
}

.TaskForm__commit > .v-alert__close > .v-btn {
  margin-block: 0;
}

// The text survey variable: the dense outlined auto-grow textarea of Vuetify 2 (`.v-textarea
// textarea`) — lines of 28 px, 6 px above the text, none below, at least rows × 24 px high (its
// `rowHeight`): a 78 px box for three rows, not 88 px.
.TaskForm__text.v-textarea--field-sizing textarea.v-field__input {
  line-height: 28px;
  padding-top: 6px;
  padding-bottom: 0;
  min-height: calc(3 * 24px + 6px);
}

// Its resting label stays 8 px down, where it was.
.TaskForm__text .v-field-label:not(.v-field-label--floating) {
  top: 8px;
}

// The chips of a multiple survey select 4 px apart from the field edge and from each other
// (`.v-select__selections .v-chip`: margin 0 4px), not 0 and 2 px with a 2 px column gap of the
// field input as in Vuetify 4.
.TaskForm__select.v-select--chips {
  .v-field__input {
    column-gap: 0;
  }

  .v-select__selection {
    margin-inline: 4px;
  }
}
</style>
