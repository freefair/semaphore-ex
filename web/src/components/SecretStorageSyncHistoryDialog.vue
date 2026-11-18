<template>
  <EditDialog
    v-model="dialog"
    test-id="secretStorageSyncHistoryDialog"
    :title="storage ? $t('syncHistoryTitleNamed', { name: storage.name }) : $t('syncHistoryTitle')"
    icon="mdi-history"
    :cancel-button-text="$t('close')"
    :max-width="900"
  >
    <template v-slot:form>
        <p class="text-medium-emphasis mb-3">{{ $t('syncHistoryValueFree') }}</p>
        <v-progress-linear v-if="loading" indeterminate color="primary" />
        <v-alert v-else-if="error" type="error" variant="tonal">
          {{ error }}
          <v-btn
            variant="text"
            color="blue-darken-1"
            @click="open(storage)"
          >{{ $t('retry') }}</v-btn>
        </v-alert>
        <v-alert v-else-if="history.length === 0" type="info" variant="tonal">
          {{ $t('syncHistoryEmpty') }}
        </v-alert>
        <v-expansion-panels v-else variant="accordion">
          <v-expansion-panel v-for="operation in history" :key="operation.id">
            <v-expansion-panel-title>
              <div class="sync-operation-summary">
                <v-chip size="small" :color="statusColor(operation.status)" dark>
                  {{ operation.status }}
                </v-chip>
                <span>{{ formatTimestamp(operation.finished_at || operation.created_at) }}</span>
                <span>
                  {{ operation.changed_count }} changed · {{ operation.skipped_count }} skipped ·
                  {{ operation.conflict_count }} conflicts
                </span>
              </div>
            </v-expansion-panel-title>
            <v-expansion-panel-text>
              <v-alert
                v-if="operation.error_category"
                density="compact"
                variant="tonal"
                type="warning"
              >
                {{ formatValue(operation.error_category) }}
              </v-alert>
              <v-table density="compact">
                <thead>
                  <tr>
                    <th>{{ $t('status') }}</th>
                    <th>{{ $t('syncHistoryKey') }}</th>
                    <th>{{ $t('syncHistoryRemote') }}</th>
                    <th>{{ $t('syncHistoryVersion') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="outcome in operation.outcomes"
                    :key="`${operation.id}-${outcome.mapping_id}`"
                  >
                    <td>{{ outcome.status }}</td>
                    <td>{{ keyName(outcome.access_key_id) }}</td>
                    <td><code>{{ outcome.mount }}/{{ outcome.path }}#{{ outcome.field }}</code></td>
                    <td>{{ outcome.remote_version || '—' }}</td>
                  </tr>
                </tbody>
              </v-table>
              <v-btn
                v-if="operation.status === 'conflict'"
                class="mt-4"
                color="warning"
                :disabled="!canResolve || resolving"
                @click="$emit('resolve', { storageId: storage.id, operationId: operation.id })"
              >
                {{ $t('syncHistoryConfirmOverwrite') }}
              </v-btn>
            </v-expansion-panel-text>
          </v-expansion-panel>
        </v-expansion-panels>
    </template>
  </EditDialog>
</template>

<script>
import axios from 'axios';
import { getErrorMessage } from '@/lib/error';
import EditDialog from '@/components/EditDialog.vue';

export default {
  emits: ['resolve'],
  components: { EditDialog },
  props: {
    projectId: Number,
    keys: { type: Array, default: () => [] },
    canResolve: Boolean,
    resolving: Boolean,
  },
  data() {
    return {
      dialog: false,
      loading: false,
      error: '',
      history: [],
      storage: null,
    };
  },
  methods: {
    async open(storage) {
      if (!storage) return;
      this.storage = storage;
      this.dialog = true;
      this.loading = true;
      this.error = '';
      try {
        this.history = (
          await axios.get(
            `/api/project/${this.projectId}/secret_storages/${storage.id}/sync/history?limit=25`,
          )
        ).data;
      } catch (error) {
        this.error = getErrorMessage(error);
      } finally {
        this.loading = false;
      }
    },
    keyName(accessKeyId) {
      return this.keys.find((key) => key.id === accessKeyId)?.name || `#${accessKeyId}`;
    },
    formatValue(value) {
      return (value || 'unknown').replace(/_/g, ' ');
    },
    formatTimestamp(value) {
      return value ? new Date(value).toLocaleString() : this.$t('gcNever');
    },
    statusColor(status) {
      return {
        succeeded: 'success',
        conflict: 'warning',
        failed: 'error',
        running: 'info',
        pending: 'info',
      }[status] || 'grey';
    },
  },
};
</script>

<style scoped>
.sync-operation-summary {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}
</style>
