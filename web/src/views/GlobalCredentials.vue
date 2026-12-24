<template>
  <div>
    <EditDialog
      v-model="createDialog"
      test-id="globalCredentialCreateDialog"
      :title="$t('gcCreateTitle')"
      :save-button-text="$t('create')"
      :max-width="620"
      @close="resetCreate"
    >
      <template v-slot:form="{ onSave, onError, needSave, needReset }">
        <DialogForm
          test-id="globalCredentialCreateForm"
          :need-save="needSave"
          :need-reset="needReset"
          :submit="createCredential"
          @save="onSave"
          @error="onError"
        >
          <v-text-field
            v-model="createForm.displayName"
            :label="$t('gcDisplayName')"
            maxlength="128"
            :rules="[(v) => !!(v || '').trim() || $t('name_required')]"
            data-testid="globalCredential-displayName"
          />
          <v-select
            v-model="createForm.materialKind"
            :items="materialKinds"
            item-title="text"
            item-value="value"
            :label="$t('gcMaterialSource')"
          />
          <v-text-field
            v-if="createForm.materialKind === 'local_encrypted'"
            v-model="createForm.stringValue"
            :label="$t('gcValue')"
            type="password"
            maxlength="4096"
            autocomplete="new-password"
            :hint="$t('gcValueWriteOnly')"
            persistent-hint
            :rules="[(v) => !!v || $t('gcValueRequired')]"
          />
          <GlobalCredentialReferenceFields
            v-else
            v-model:form="createForm"
            :providers="providers"
          />
        </DialogForm>
      </template>
    </EditDialog>

    <EditDialog
      v-model="metadataDialog"
      test-id="globalCredentialMetadataDialog"
      :title="$t('gcEditTitle')"
      :save-button-text="$t('save')"
      :max-width="520"
    >
      <template v-slot:form="{ onSave, onError, needSave, needReset }">
        <DialogForm
          :need-save="needSave"
          :need-reset="needReset"
          :submit="saveMetadata"
          @save="onSave"
          @error="onError"
        >
          <v-text-field
            v-model="metadataForm.displayName"
            :label="$t('gcDisplayName')"
            maxlength="128"
            :rules="[(v) => !!(v || '').trim() || $t('name_required')]"
          />
        </DialogForm>
      </template>
    </EditDialog>

    <EditDialog
      v-model="rotateDialog"
      test-id="globalCredentialRotateDialog"
      :title="$t('gcRotateTitle')"
      :save-button-text="$t('gcRotate')"
      :max-width="620"
      @close="closeRotate"
    >
      <template v-slot:form="{ onSave, onError, needSave, needReset }">
        <DialogForm
          :need-save="needSave"
          :need-reset="needReset"
          :submit="rotateCredential"
          @save="onSave"
          @error="onError"
        >
          <v-alert
            v-if="impact"
            density="compact"
            variant="tonal"
            type="info"
            class="mb-4"
            data-testid="credential-impact"
          >{{ impactLabel(impact) }}</v-alert>
          <v-select
            v-model="rotateForm.materialKind"
            :items="materialKinds"
            item-title="text"
            item-value="value"
            :label="$t('gcMaterialSource')"
          />
          <v-text-field
            v-if="rotateForm.materialKind === 'local_encrypted'"
            v-model="rotateForm.stringValue"
            :label="$t('gcNewValue')"
            type="password"
            maxlength="4096"
            autocomplete="new-password"
            :hint="$t('gcNewValueHint')"
            persistent-hint
            :rules="[(v) => !!v || $t('gcValueRequired')]"
          />
          <GlobalCredentialReferenceFields
            v-else
            v-model:form="rotateForm"
            :providers="providers"
          />
        </DialogForm>
      </template>
    </EditDialog>

    <EditDialog
      v-model="usageDialog"
      test-id="globalCredentialUsageDialog"
      :title="usageCredential
        ? $t('gcUsageTitleNamed', { name: usageCredential.display_name }) : $t('gcUsageTitle')"
      :cancel-button-text="$t('close')"
      :max-width="980"
    >
      <template v-slot:form>
        <v-data-table
          :headers="usageHeaders"
          :items="usage"
          :loading="usageLoading"
          hide-default-footer
          :items-per-page="100"
          :no-data-text="$t('gcUsageEmpty')"
          data-testid="credential-usage-table"
        >
          <template v-slot:item.identity="{ item }">
            {{ $t('gcUsageTask', {
              project: item.snapshot.project_id, task: item.snapshot.task_id,
            }) }}
          </template>
          <template v-slot:item.version="{ item }">
            {{ usageVersionLabel(item.snapshot) }}
            <template v-if="item.snapshot.credential_version">
              · <code>{{ shortFingerprint(item.snapshot.version_fingerprint) }}</code>
            </template>
          </template>
          <template v-slot:item.outcome="{ item }">
            <v-chip size="x-small" :color="usageOutcomeColor(item.snapshot.outcome)">
              {{ item.snapshot.outcome }}
            </v-chip>
            <span class="ml-2">{{ item.snapshot.reason }}</span>
          </template>
          <template v-slot:item.occurred="{ item }">
            {{ dateLabel(item.snapshot.occurred_at) }}
          </template>
        </v-data-table>
        <v-alert
          v-if="usageError"
          type="error"
          variant="tonal"
          density="compact"
          class="mt-4"
        >{{ usageError }}</v-alert>
      </template>
    </EditDialog>

    <YesNoDialog
      v-model="enabledDialog"
      test-id="globalCredentialEnabledDialog"
      :title="enabledTarget && enabledTarget.enabled ? $t('gcEnableTitle') : $t('gcDisableTitle')"
      :yes-button-title="enabledTarget && enabledTarget.enabled ? $t('gcEnable') : $t('gcDisable')"
      :max-width="520"
      @yes="confirmEnabledChange"
    >
      <v-alert
        v-if="impact"
        density="compact"
        variant="tonal"
        type="info"
        class="mb-3"
        data-testid="credential-impact"
      >{{ impactLabel(impact) }}</v-alert>
      {{ enabledTarget && enabledTarget.enabled ? $t('gcEnableText') : $t('gcDisableText') }}
    </YesNoDialog>

    <EditDialog
      v-model="grantsDialog"
      test-id="globalCredentialGrantsDialog"
      :title="grantCredential
        ? $t('gcGrantsTitleNamed', { name: grantCredential.display_name }) : $t('gcGrantsTitle')"
      :cancel-button-text="$t('close')"
      :max-width="900"
    >
      <template v-slot:form>
        <v-alert
          v-if="impact"
          density="compact"
          variant="tonal"
          type="info"
          class="mb-4"
          data-testid="credential-impact"
        >{{ impactLabel(impact) }}</v-alert>
        <v-row>
          <v-col cols="12" md="5">
            <v-select
              v-model="grantForm.projectId"
              :items="grantProjects"
              item-title="name"
              item-value="id"
              :label="$t('gcProject')"
              data-testid="grant-project"
            />
          </v-col>
          <v-col cols="12" md="4">
            <v-checkbox v-model="grantForm.reference" :label="$t('gcOpReference')" hide-details />
            <v-checkbox v-model="grantForm.consume" :label="$t('gcOpConsume')" hide-details />
            <v-checkbox
              v-model="grantForm.unattended"
              :label="$t('gcOpUnattended')"
              :disabled="!grantForm.consume"
              hide-details
              data-testid="grant-unattended"
            />
          </v-col>
          <v-col cols="12" md="3">
            <v-text-field
              v-model="grantForm.expiresAt"
              :label="$t('gcExpiresOptional')"
              type="datetime-local"
            />
          </v-col>
        </v-row>
        <div class="d-flex justify-end">
          <v-btn
            color="blue-darken-1"
            variant="text"
            :disabled="!grantValid || grantSaving"
            :loading="grantSaving"
            data-testid="grant-add"
            @click="createGrant"
          >{{ $t('gcAddGrant') }}</v-btn>
        </div>
        <v-alert
          v-if="grantError"
          type="error"
          variant="tonal"
          density="compact"
          class="mt-2"
          data-testid="grant-error"
        >{{ grantError }}</v-alert>

        <v-data-table
          :headers="grantHeaders"
          :items="grants"
          hide-default-footer
          :items-per-page="100"
          :no-data-text="$t('gcGrantsEmpty')"
          class="mt-4"
        >
          <template v-slot:item.project_id="{ item }">
            {{ projectName(item.project_id) }}
          </template>
          <template v-slot:item.operations="{ item }">
            {{ operationLabel(item.operations) }}
          </template>
          <template v-slot:item.unattended="{ item }">
            <v-switch
              :model-value="(item.operations & 4) === 4"
              :disabled="(item.operations & 2) !== 2 || grantSaving"
              color="primary"
              density="compact"
              hide-details
              data-testid="grant-unattended-toggle"
              @update:model-value="setGrantUnattended(item, $event)"
            />
          </template>
          <template v-slot:item.expires_at="{ item }">
            {{ dateLabel(item.expires_at) }}
          </template>
          <template v-slot:item.status="{ item }">
            {{ item.status === 'active' ? $t('gcGrantActive') : $t('gcGrantRevoked') }}
          </template>
          <template v-slot:item.actions="{ item }">
            <v-btn-group density="compact">
              <v-btn
                v-if="item.status === 'revoked'"
                :aria-label="$t('delete')"
                @click="deleteGrant(item)"
              >
                <v-icon>mdi-delete</v-icon>
              </v-btn>
              <v-btn
                :aria-label="item.status === 'active' ? $t('gcRevoke') : $t('gcRestore')"
                @click="setGrantStatus(item, item.status === 'active' ? 'revoke' : 'restore')"
              >
                <v-icon>{{ item.status === 'active' ? 'mdi-cancel' : 'mdi-restore' }}</v-icon>
              </v-btn>
            </v-btn-group>
          </template>
        </v-data-table>
      </template>
    </EditDialog>

    <EditDialog
      v-model="deleteDialog"
      test-id="globalCredentialDeleteDialog"
      :title="$t('gcDeleteTitle')"
      icon="mdi-delete"
      icon-color="error"
      :save-button-text="$t('delete')"
      :save-disabled="!deleteConfirmed"
      :max-width="620"
      @close="deleteTarget = null"
    >
      <template v-slot:form="{ onSave, onError, needSave, needReset }">
        <DialogForm
          test-id="globalCredentialDeleteForm"
          :need-save="needSave"
          :need-reset="needReset"
          :submit="deleteCredential"
          @save="onSave"
          @error="onError"
        >
          <template v-if="deleteTarget">
            <v-alert v-if="deleteError" type="error" variant="tonal" class="mb-4"
                     data-testid="globalCredentialDelete-error">{{ deleteError }}</v-alert>
            <v-progress-linear
              v-if="dependents == null && !deleteError" indeterminate class="mb-4"
            />
            <template v-if="dependents != null">
              <p class="mb-3">{{ $t('gcDeleteText', { name: deleteTarget.display_name }) }}</p>

              <v-alert
                v-if="dependents.restricted"
                type="warning"
                variant="tonal"
                density="compact"
                class="mb-3"
                data-testid="globalCredentialDelete-restricted"
              >
                {{ impact ? impactLabel(impact) : '' }} {{ $t('gcDeleteRestricted') }}
              </v-alert>

              <template v-if="!dependents.restricted">
              <div class="text-label-large mb-1">{{ $t('gcDeleteGrants') }}</div>
              <p v-if="dependents.grants.length === 0" class="text-medium-emphasis mb-3">
                {{ $t('gcDeleteNoGrants') }}
              </p>
              <ul v-else class="mb-3 ml-5" data-testid="globalCredentialDelete-grants">
                <li v-for="grant in dependents.grants" :key="grant.project_id">
                  {{ grant.project_name }}
                  <span class="text-medium-emphasis">
                    ({{ grant.status === 'active' ? $t('gcGrantActive') : $t('gcGrantRevoked') }})
                  </span>
                </li>
              </ul>

              <div class="text-label-large mb-1">{{ $t('gcDeleteReferences') }}</div>
              <p v-if="dependents.references.length === 0" class="text-medium-emphasis mb-3">
                {{ $t('gcDeleteNoReferences') }}
              </p>
              <template v-else>
                <v-alert type="warning" variant="tonal" density="compact" class="mb-2">
                  {{ $t('gcDeleteReferencesWarning') }}
                </v-alert>
                <ul class="mb-3 ml-5" data-testid="globalCredentialDelete-references">
                  <li
                    v-for="reference in dependents.references"
                    :key="`${reference.environment_id}-${reference.name}`"
                  >
                    {{ reference.project_name }} · {{ reference.environment_name }} ·
                    <code>{{ reference.name }}</code>
                  </li>
                </ul>
              </template>
              </template>

              <v-text-field
                v-model="deleteConfirmation"
                :label="$t('gcDeleteConfirmLabel', { name: deleteTarget.display_name })"
                autocomplete="off"
                data-testid="globalCredentialDelete-confirm"
              />
            </template>
          </template>
        </DialogForm>
      </template>
    </EditDialog>

    <v-toolbar flat>
      <v-btn
        v-if="!insideAdmin"
        icon
        class="mr-4"
        :aria-label="$t('back')"
        @click="returnToProjects"
      >
        <v-icon>mdi-arrow-left</v-icon>
      </v-btn>
      <v-toolbar-title>{{ $t('gcTitle') }}</v-toolbar-title>
      <v-spacer />
      <v-btn
        v-if="canCreate"
        color="primary"
        variant="elevated"
        data-testid="global-credential-create"
        @click="openCreate"
      >{{ $t('gcNew') }}</v-btn>
    </v-toolbar>
    <v-divider />

    <v-alert v-if="!canRead" type="warning" variant="tonal" class="PageAlert">
      {{ $t('gcNoPermission') }}
    </v-alert>

    <template v-else>
      <v-alert type="info" variant="tonal" class="PageAlert" data-testid="credential-value-policy">
        {{ $t('gcValuePolicy') }}
      </v-alert>

      <v-alert
        v-if="pageError"
        type="error"
        variant="tonal"
        class="PageAlert"
        data-testid="global-credential-error"
      >{{ pageError }}</v-alert>

      <v-data-table
        :headers="headers"
        :items="items"
        :loading="loading"
        hide-default-footer
        :items-per-page="100"
        class="mt-4"
        data-testid="global-credential-table"
      >
        <template v-slot:item.display_name="{ item }">
          <strong>{{ item.display_name }}</strong>
          <v-chip size="x-small" class="ml-2" :color="item.enabled ? 'success' : 'grey'">
            {{ item.enabled ? $t('gcEnabled') : $t('gcDisabled') }}
          </v-chip>
        </template>
        <template v-slot:item.storage="{ item }">
          {{ materialKindLabel(item.material_kind) }}
        </template>
        <template v-slot:item.version="{ item }">
          v{{ item.current_version }} · <code>{{ shortFingerprint(item.fingerprint) }}</code>
        </template>
        <template v-slot:item.actions="{ item }">
          <v-btn-group density="compact" data-testid="global-credential-actions">
            <v-btn
              v-if="canMetadata"
              :aria-label="$t('delete')"
              data-testid="global-credential-delete"
              @click="openDelete(item)"
            >
              <v-icon>mdi-delete</v-icon>
            </v-btn>
            <v-btn
              v-if="canMetadata"
              :aria-label="$t('edit')"
              @click="openMetadata(item)"
            >
              <v-icon>mdi-pencil</v-icon>
            </v-btn>
            <v-btn
              v-if="canRotate"
              :aria-label="$t('gcRotate')"
              @click="openRotate(item)"
            >
              <v-icon>mdi-refresh</v-icon>
            </v-btn>
            <v-btn
              v-if="canGrant"
              :aria-label="$t('gcGrantsTitle')"
              @click="openGrants(item)"
            >
              <v-icon>mdi-share-variant</v-icon>
            </v-btn>
            <v-btn
              v-if="canAudit"
              :aria-label="$t('gcUsageTitle')"
              @click="openUsage(item)"
            >
              <v-icon>mdi-history</v-icon>
            </v-btn>
            <v-btn
              v-if="canMetadata"
              :aria-label="item.enabled ? $t('gcDisable') : $t('gcEnable')"
              @click="openEnabledChange(item, !item.enabled)"
            >
              <v-icon>{{ item.enabled ? 'mdi-pause' : 'mdi-play' }}</v-icon>
            </v-btn>
          </v-btn-group>
        </template>
      </v-data-table>
    </template>
  </div>
</template>

<script>
import axios from 'axios';
import EventBus from '@/event-bus';
import { getErrorMessage } from '@/lib/error';
import { GLOBAL_PERMISSIONS } from '@/lib/constants';
import { hasGlobalPermission } from '@/lib/role-permissions';
import EditDialog from '@/components/EditDialog.vue';
import YesNoDialog from '@/components/YesNoDialog.vue';
import DialogForm from '@/components/enhanced/DialogForm.vue';
import GlobalCredentialReferenceFields, {
  referencePayload, referenceValid,
} from '@/components/enhanced/GlobalCredentialReferenceFields.vue';

function emptyMaterialForm() {
  return {
    materialKind: 'local_encrypted',
    stringValue: '',
    provider: 'vault',
    providerId: '',
    mount: '',
    environment: '',
    path: '',
    version: 1,
    field: '',
  };
}

function emptyCreateForm() {
  return { displayName: '', ...emptyMaterialForm() };
}

function emptyGrantForm() {
  return {
    projectId: null, reference: true, consume: false, unattended: false, expiresAt: '',
  };
}

export default {
  components: {
    EditDialog, YesNoDialog, DialogForm, GlobalCredentialReferenceFields,
  },

  inject: { insideAdmin: { default: false } },

  props: {
    systemInfo: Object,
    isAdmin: Boolean,
  },

  data() {
    return {
      loading: false,
      items: [],
      pageError: null,
      createDialog: false,
      createForm: emptyCreateForm(),
      metadataDialog: false,
      metadataForm: { id: null, revision: null, displayName: '' },
      rotateDialog: false,
      rotateForm: { id: null, revision: null, ...emptyMaterialForm() },
      grantsDialog: false,
      grantSaving: false,
      grantError: null,
      grantCredential: null,
      grants: [],
      grantProjects: [],
      grantForm: emptyGrantForm(),
      deleteDialog: false,
      deleteTarget: null,
      deleteConfirmation: '',
      deleteError: null,
      dependents: null,
      enabledDialog: false,
      enabledTarget: null,
      impact: null,
      usageDialog: false,
      usageLoading: false,
      usageError: null,
      usageCredential: null,
      usage: [],
      providers: [],
    };
  },

  computed: {
    materialKinds() {
      return [
        { text: this.$t('gcMaterialLocal'), value: 'local_encrypted' },
        { text: this.$t('gcMaterialExternal'), value: 'external_reference' },
      ];
    },
    headers() {
      return [
        { title: this.$t('name'), key: 'display_name' },
        { title: this.$t('type'), key: 'type' },
        { title: this.$t('gcStorage'), key: 'storage' },
        { title: this.$t('gcCurrentVersion'), key: 'version' },
        {
          title: '', key: 'actions', sortable: false, align: 'end',
        },
      ];
    },
    grantHeaders() {
      return [
        { title: this.$t('gcProject'), key: 'project_id' },
        { title: this.$t('gcOperations'), key: 'operations' },
        { title: this.$t('gcOpUnattended'), key: 'unattended', sortable: false },
        { title: this.$t('gcExpires'), key: 'expires_at' },
        { title: this.$t('status'), key: 'status' },
        {
          title: '', key: 'actions', sortable: false, align: 'end',
        },
      ];
    },
    usageHeaders() {
      return [
        { title: this.$t('gcUsageTaskColumn'), key: 'identity' },
        { title: this.$t('gcUsageTarget'), key: 'snapshot.target' },
        { title: this.$t('gcUsageVersion'), key: 'version' },
        { title: this.$t('gcUsageResult'), key: 'outcome' },
        { title: this.$t('gcUsageTime'), key: 'occurred' },
      ];
    },
    canMetadata() {
      return hasGlobalPermission(
        this.systemInfo,
        GLOBAL_PERMISSIONS.manageCredentialMetadata,
        this.isAdmin,
      );
    },
    canRotate() {
      return hasGlobalPermission(
        this.systemInfo,
        GLOBAL_PERMISSIONS.rotateCredentials,
        this.isAdmin,
      );
    },
    canGrant() {
      return hasGlobalPermission(
        this.systemInfo,
        GLOBAL_PERMISSIONS.grantCredentials,
        this.isAdmin,
      );
    },
    canAudit() {
      return hasGlobalPermission(
        this.systemInfo,
        GLOBAL_PERMISSIONS.readAudit,
        this.isAdmin,
      );
    },
    canRead() {
      return this.canAudit || this.canMetadata || this.canRotate || this.canGrant;
    },
    canCreate() {
      return this.canMetadata && this.canRotate;
    },
    grantValid() {
      return this.grantForm.projectId > 0 && (this.grantForm.reference || this.grantForm.consume);
    },
    deleteConfirmed() {
      return this.deleteTarget != null && this.dependents != null
        && this.deleteConfirmation === this.deleteTarget.display_name;
    },
  },

  watch: {
    enabledDialog(value) {
      if (!value) this.enabledTarget = null;
    },
  },

  created() {
    if (this.canRead) this.load();
    if (this.canCreate || this.canRotate) this.loadProviders();
  },

  methods: {
    returnToProjects() {
      EventBus.$emit('i-open-last-project');
    },
    async load() {
      this.loading = true;
      this.pageError = null;
      try {
        this.items = (await axios.get('/api/global-credentials?count=100&offset=0')).data || [];
      } catch (error) {
        this.pageError = getErrorMessage(error);
      } finally {
        this.loading = false;
      }
    },
    // A form only enables the dialog's button with a complete reference; the
    // value fields carry their own rules.
    assertMaterial(form) {
      if (form.materialKind === 'local_encrypted') return;
      const provider = this.providers.find((p) => p.provider === form.provider
        && p.provider_id === form.providerId);
      if (!referenceValid(form, provider && provider.scopes)) {
        throw new Error(this.$t('gcReferenceIncomplete'));
      }
    },
    materialPayload(form) {
      if (form.materialKind === 'local_encrypted') return { string_value: form.stringValue };
      return { external_reference: referencePayload(form) };
    },
    async loadProviders() {
      try {
        this.providers = (await axios.get('/api/global-credential-providers')).data || [];
      } catch (error) {
        // Without metadata or rotate permission the list is not needed.
        this.providers = [];
      }
    },
    openCreate() {
      this.createForm = emptyCreateForm();
      this.createDialog = true;
    },
    resetCreate() {
      this.createForm = emptyCreateForm();
    },
    async createCredential() {
      this.assertMaterial(this.createForm);
      try {
        await axios.post('/api/global-credentials', {
          type: 'string',
          display_name: this.createForm.displayName.trim(),
          material: this.materialPayload(this.createForm),
        });
      } finally {
        this.createForm.stringValue = '';
      }
      await this.load();
    },
    openMetadata(item) {
      this.metadataForm = { id: item.id, revision: item.revision, displayName: item.display_name };
      this.metadataDialog = true;
    },
    async saveMetadata() {
      await axios.put(`/api/global-credentials/${this.metadataForm.id}`, {
        revision: this.metadataForm.revision,
        display_name: this.metadataForm.displayName.trim(),
      });
      await this.load();
    },
    async openRotate(item) {
      this.rotateForm = { id: item.id, revision: item.revision, ...emptyMaterialForm() };
      this.rotateDialog = true;
      await this.loadImpact(item);
    },
    async rotateCredential() {
      this.assertMaterial(this.rotateForm);
      try {
        await axios.post(`/api/global-credentials/${this.rotateForm.id}/rotate`, {
          revision: this.rotateForm.revision,
          material: this.materialPayload(this.rotateForm),
        });
      } finally {
        this.rotateForm.stringValue = '';
      }
      await this.load();
    },
    closeRotate() {
      this.rotateForm.stringValue = '';
    },
    async openEnabledChange(item, enabled) {
      this.enabledTarget = { ...item, enabled };
      this.enabledDialog = true;
      await this.loadImpact(item);
    },
    async confirmEnabledChange() {
      const item = this.enabledTarget;
      if (!item) return;
      try {
        await axios.post(`/api/global-credentials/${item.id}/enabled`, {
          revision: item.revision,
          enabled: item.enabled,
        });
        await this.load();
      } catch (error) {
        this.pageError = getErrorMessage(error);
      }
    },
    async openDelete(item) {
      this.deleteTarget = item;
      this.deleteConfirmation = '';
      this.dependents = null;
      this.deleteDialog = true;
      this.deleteError = null;
      try {
        if (!this.canGrant) {
          // Project names stay hidden; the impact counts describe the deletion.
          this.impact = (await axios.get(`/api/global-credentials/${item.id}/impact`)).data;
          this.dependents = { restricted: true, grants: [], references: [] };
          return;
        }
        this.dependents = (await axios.get(`/api/global-credentials/${item.id}/dependents`)).data;
      } catch (error) {
        this.deleteError = getErrorMessage(error);
      }
    },
    async deleteCredential() {
      const item = this.deleteTarget;
      const params = new URLSearchParams({
        expected_revision: String(item.revision),
        confirm_name: this.deleteConfirmation,
      });
      await axios.delete(`/api/global-credentials/${item.id}?${params}`);
      await this.load();
    },
    async openGrants(item) {
      this.grantCredential = item;
      this.grantForm = emptyGrantForm();
      this.grantError = null;
      this.grants = [];
      this.grantsDialog = true;
      await Promise.all([this.loadGrants(), this.loadImpact(item)]);
    },
    async loadImpact(item) {
      this.impact = null;
      try {
        this.impact = (await axios.get(`/api/global-credentials/${item.id}/impact`)).data;
      } catch (error) {
        // The preview is informative; the dialog's action reports its own errors.
        this.impact = null;
      }
    },
    async openUsage(item) {
      this.usageCredential = item;
      this.usage = [];
      this.usageError = null;
      this.usageDialog = true;
      this.usageLoading = true;
      try {
        this.usage = (await axios.get(
          `/api/global-credentials/${item.id}/usage?count=100`,
        )).data || [];
      } catch (error) {
        this.usageError = getErrorMessage(error);
      } finally {
        this.usageLoading = false;
      }
    },
    async loadGrants() {
      try {
        const [grants, projects] = await Promise.all([
          axios.get(`/api/global-credentials/${this.grantCredential.id}/grants?count=100&offset=0`),
          axios.get('/api/global-credentials/grant-projects'),
        ]);
        this.grants = grants.data || [];
        this.grantProjects = projects.data || [];
      } catch (error) {
        this.grantError = getErrorMessage(error);
      }
    },
    // Every grant change reports its error inside the grants dialog, next to
    // the table it changes.
    async changeGrants(action) {
      if (this.grantSaving) return;
      this.grantSaving = true;
      this.grantError = null;
      try {
        await action();
        await Promise.all([this.loadGrants(), this.loadImpact(this.grantCredential)]);
      } catch (error) {
        this.grantError = getErrorMessage(error);
      } finally {
        this.grantSaving = false;
      }
    },
    async createGrant() {
      let operations = 0;
      if (this.grantForm.reference) operations += 1;
      if (this.grantForm.consume) operations += 2;
      if (this.grantForm.consume && this.grantForm.unattended) operations += 4;
      await this.changeGrants(async () => {
        await axios.post(`/api/global-credentials/${this.grantCredential.id}/grants`, {
          project_id: this.grantForm.projectId,
          operations,
          expires_at: this.grantForm.expiresAt
            ? new Date(this.grantForm.expiresAt).toISOString() : null,
        });
        this.grantForm = emptyGrantForm();
      });
    },
    async setGrantUnattended(grant, enabled) {
      // eslint-disable-next-line no-bitwise
      const operations = enabled ? (grant.operations | 4) : (grant.operations & ~4);
      await this.changeGrants(() => axios.put(
        `/api/global-credentials/${this.grantCredential.id}/grants/${grant.id}`,
        {
          project_id: grant.project_id,
          operations,
          expires_at: grant.expires_at || null,
          revision: grant.revision,
        },
      ));
    },
    async setGrantStatus(grant, action) {
      await this.changeGrants(() => axios.post(
        `/api/global-credentials/${this.grantCredential.id}/grants/${grant.id}/${action}`,
        { revision: grant.revision },
      ));
    },
    async deleteGrant(grant) {
      await this.changeGrants(() => axios.delete(
        `/api/global-credentials/${this.grantCredential.id}/grants/${grant.id}`
          + `?expected_revision=${grant.revision}`,
      ));
    },
    projectName(id) {
      return (this.grantProjects.find((project) => project.id === id) || {}).name
        || this.$t('gcProjectNumber', { id });
    },
    operationLabel(operations) {
      // The unattended bit is shown in its own column.
      // eslint-disable-next-line no-bitwise
      const visible = operations & 3;
      if (visible === 3) return this.$t('gcOpReferenceAndConsume');
      if (visible === 2) return this.$t('gcOpConsume');
      return this.$t('gcOpReference');
    },
    materialKindLabel(kind) {
      return kind === 'external_reference' ? this.$t('gcMaterialExternalShort') : this.$t('gcMaterialLocalShort');
    },
    shortFingerprint(value) {
      return value ? `${value.slice(0, 12)}…` : '—';
    },
    impactLabel(impact) {
      const text = this.$t('gcImpact', {
        usage: impact.usage_count,
        projects: impact.project_count,
        grants: impact.active_grant_count,
      });
      return impact.last_used_at
        ? `${text} ${this.$t('gcImpactLastUsed', { when: this.dateLabel(impact.last_used_at) })}`
        : text;
    },
    usageOutcomeColor(outcome) {
      return { allowed: 'success', denied: 'warning', failure: 'error' }[outcome] || 'grey';
    },
    usageVersionLabel(snapshot) {
      return snapshot?.credential_version ? `v${snapshot.credential_version}` : this.$t('gcNotResolved');
    },
    dateLabel(value) {
      return value ? new Date(value).toLocaleString() : this.$t('gcNever');
    },
  },
};
</script>
