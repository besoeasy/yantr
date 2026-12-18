<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Archive,
  CalendarClock,
  Check,
  Copy,
  Download,
  LoaderCircle,
  RefreshCw,
  Trash2,
  TriangleAlert,
  Upload,
  X,
} from '@lucide/vue'
import { formatBytes } from '../lib/machineMetrics.js'
import { backupRetentionPreview, formatScheduleTime } from '../lib/volumes.js'
import { scheduleSummaryText } from '../lib/volumeErrors.js'

const { t } = useI18n()

const props = defineProps({
  backupsOpen: { type: Boolean, default: false },
  backups: { type: Array, default: () => [] },
  backupsLoading: { type: Boolean, default: false },
  backupsError: { type: String, default: '' },
  backupDeleting: { type: String, default: '' },

  scheduleOpen: { type: Boolean, default: false },
  scheduleVolume: { type: String, default: '' },
  scheduleCurrent: { type: Object, default: null },
  scheduleInterval: { type: Number, default: 24 },
  scheduleRetention: { type: Number, default: 7 },
  scheduleBackups: { type: Array, default: () => [] },
  scheduleBackupsLoading: { type: Boolean, default: false },
  scheduleError: { type: String, default: '' },
  savingSchedule: { type: Boolean, default: false },
  runBackupBusy: { type: Boolean, default: false },

  backupOpen: { type: Boolean, default: false },
  backupResult: { type: Object, default: null },
  backupCopied: { type: Boolean, default: false },

  importOpen: { type: Boolean, default: false },
  importName: { type: String, default: '' },
  importPath: { type: String, default: '' },
  importError: { type: String, default: '' },
  importing: { type: Boolean, default: false },
})

const emit = defineEmits([
  'close-backups',
  'refresh-backups',
  'restore-backup',
  'delete-backup',
  'close-schedule',
  'submit-schedule',
  'disable-schedule',
  'run-backup-now',
  'update:scheduleInterval',
  'update:scheduleRetention',
  'close-backup',
  'copy-backup-path',
  'close-import',
  'submit-import',
  'update:importName',
  'update:importPath',
])

const retentionPreview = computed(() =>
  backupRetentionPreview(props.scheduleBackups, props.scheduleRetention),
)
</script>

<template>
  <div v-if="backupsOpen" class="modal-backdrop" @click.self="emit('close-backups')">
    <div class="modal vol-modal backup-history-modal" role="dialog" aria-modal="true" aria-labelledby="backups-modal-title">
      <div class="modal-head">
        <div class="modal-title">
          <div class="tile"><Archive :size="17" /></div>
          <div>
            <h2 id="backups-modal-title">{{ t('volumes.backupsModalTitle') }}</h2>
            <p class="muted tiny">
              {{ t('volumes.archivesIn') }}
              <code class="inline-code">/data/backups/volumes</code>
            </p>
          </div>
        </div>
        <div class="backup-history-head-actions">
          <button
            type="button"
            class="ghost small"
            :disabled="backupsLoading"
            :title="t('volumes.refreshBackups')"
            @click="emit('refresh-backups')"
          >
            <RefreshCw :size="11" :class="{ spin: backupsLoading }" />
          </button>
          <button type="button" class="icon-btn" :aria-label="t('volumes.close')" @click="emit('close-backups')">
            <X :size="14" />
          </button>
        </div>
      </div>
      <p v-if="backupsError" class="banner error-banner">{{ backupsError }}</p>
      <div v-if="backupsLoading && !backups.length" class="empty-inline backup-history-empty">
        <LoaderCircle :size="12" class="spin" />
        {{ t('volumes.loadingBackups') }}
      </div>
      <div v-else-if="!backups.length" class="empty-inline backup-history-empty">
        {{ t('volumes.noBackups') }}
      </div>
      <div v-else class="backup-history-list">
        <div v-for="b in backups" :key="b.file" class="backup-history-item">
          <div class="backup-history-info">
            <strong class="mono" :title="b.file">{{ b.file }}</strong>
            <span class="muted tiny">
              {{ b.volume || t('volumes.unassigned') }} · {{ formatBytes(b.bytes) }} ·
              {{ formatScheduleTime(b.created_at) }}
            </span>
          </div>
          <div class="backup-history-actions">
            <button
              type="button"
              class="ghost small"
              :title="t('volumes.restoreBackupTitle')"
              @click="emit('restore-backup', b)"
            >
              <Upload :size="11" />
              {{ t('volumes.restore') }}
            </button>
            <button
              type="button"
              class="ghost small danger"
              :disabled="!!backupDeleting"
              :title="t('volumes.deleteBackupTitle')"
              @click="emit('delete-backup', b)"
            >
              <LoaderCircle v-if="backupDeleting === b.file" :size="11" class="spin" />
              <Trash2 v-else :size="11" />
              {{ t('volumes.delete') }}
            </button>
          </div>
        </div>
      </div>
      <div class="modal-actions">
        <button type="button" class="primary small" @click="emit('close-backups')">{{ t('volumes.done') }}</button>
      </div>
    </div>
  </div>

  <div v-if="scheduleOpen" class="modal-backdrop" @click.self="emit('close-schedule')">
    <div class="modal vol-modal" role="dialog" aria-modal="true" aria-labelledby="schedule-modal-title">
      <div class="modal-head">
        <div class="modal-title">
          <div class="tile"><CalendarClock :size="17" /></div>
          <div>
            <h2 id="schedule-modal-title">{{ t('volumes.scheduleModalTitle') }}</h2>
            <p class="muted tiny">{{ scheduleVolume }}</p>
          </div>
        </div>
        <button type="button" class="icon-btn" :aria-label="t('volumes.close')" @click="emit('close-schedule')">
          <X :size="14" />
        </button>
      </div>

      <div v-if="scheduleCurrent" class="schedule-status">
        <span>{{ scheduleSummaryText(t, scheduleCurrent) }}</span>
        <span v-if="scheduleCurrent.last_run_at">
          {{ t('volumes.scheduleLastRun', { time: formatScheduleTime(scheduleCurrent.last_run_at) }) }}
        </span>
        <span v-if="scheduleCurrent.next_run_at">
          {{ t('volumes.scheduleNextRun', { time: formatScheduleTime(scheduleCurrent.next_run_at) }) }}
        </span>
        <span v-if="scheduleCurrent.last_error" class="schedule-error">
          {{ scheduleCurrent.last_error }}
        </span>
      </div>

      <div class="vol-auth-grid schedule-grid">
        <label class="field">
          <span>{{ t('volumes.scheduleEvery') }}</span>
          <input
            :value="scheduleInterval"
            type="number"
            min="1"
            max="720"
            step="1"
            inputmode="numeric"
            @input="emit('update:scheduleInterval', Number($event.target.value))"
          />
        </label>
        <label class="field">
          <span>{{ t('volumes.scheduleKeep') }}</span>
          <input
            :value="scheduleRetention"
            type="number"
            min="1"
            max="100"
            step="1"
            inputmode="numeric"
            @input="emit('update:scheduleRetention', Number($event.target.value))"
          />
        </label>
      </div>
      <p class="muted tiny">
        <i18n-t keypath="volumes.scheduleDesc">
          <template #path><code class="inline-code">/data/backups/volumes</code></template>
        </i18n-t>
      </p>
      <p class="muted tiny schedule-retention-preview">
        <template v-if="scheduleBackupsLoading">{{ t('volumes.scheduleChecking') }}</template>
        <template v-else>
          {{
            t(
              'volumes.schedulePreview',
              { existing: retentionPreview.existing, keep: retentionPreview.keep },
              retentionPreview.existing,
            )
          }}
          <template v-if="retentionPreview.prune">
            · {{
              t(
                'volumes.schedulePreviewPrune',
                { count: retentionPreview.prune },
                retentionPreview.prune,
              )
            }}
          </template>
        </template>
      </p>
      <p v-if="scheduleError" class="banner error-banner">{{ scheduleError }}</p>
      <div class="modal-actions">
        <button
          v-if="scheduleCurrent"
          type="button"
          class="ghost small danger"
          :disabled="savingSchedule || runBackupBusy"
          @click="emit('disable-schedule')"
        >
          {{ t('volumes.scheduleDisable') }}
        </button>
        <button
          v-if="scheduleCurrent"
          type="button"
          class="ghost small"
          :disabled="savingSchedule || runBackupBusy"
          :title="t('volumes.scheduleRunTitle')"
          @click="emit('run-backup-now')"
        >
          <LoaderCircle v-if="runBackupBusy" :size="11" class="spin" />
          <Download v-else :size="11" />
          {{ runBackupBusy ? t('volumes.scheduleBackingUp') : t('volumes.scheduleRunNow') }}
        </button>
        <span class="schedule-spacer" />
        <button type="button" class="ghost small" :disabled="savingSchedule" @click="emit('close-schedule')">
          {{ t('volumes.cancel') }}
        </button>
        <button type="button" class="primary small" :disabled="savingSchedule" @click="emit('submit-schedule')">
          <LoaderCircle v-if="savingSchedule" :size="11" class="spin" />
          <CalendarClock v-else :size="11" />
          {{ savingSchedule ? t('volumes.scheduleSaving') : t('volumes.scheduleSave') }}
        </button>
      </div>
    </div>
  </div>

  <div v-if="backupOpen && backupResult" class="modal-backdrop" @click.self="emit('close-backup')">
    <div class="modal vol-modal" role="dialog" aria-modal="true" aria-labelledby="backup-modal-title">
      <div class="modal-head">
        <div class="modal-title">
          <div class="tile"><Download :size="17" /></div>
          <div>
            <h2 id="backup-modal-title">{{ t('volumes.backupExportedTitle') }}</h2>
            <p class="muted tiny">{{ backupResult.volume }} · {{ formatBytes(backupResult.bytes) }}</p>
          </div>
        </div>
        <button type="button" class="icon-btn" :aria-label="t('volumes.close')" @click="emit('close-backup')">
          <X :size="14" />
        </button>
      </div>
      <div class="backup-meta">
        <span>{{ t('volumes.backupExportedDesc') }}</span>
      </div>
      <div class="backup-path">
        <input
          readonly
          class="mono"
          :value="backupResult.path"
          :aria-label="t('volumes.backupPathLabel')"
          @focus="$event.target.select()"
        />
        <button type="button" class="ghost small" :title="t('volumes.copyBackupPath')" @click="emit('copy-backup-path')">
          <Check v-if="backupCopied" :size="11" />
          <Copy v-else :size="11" />
          {{ backupCopied ? t('volumes.copied') : t('volumes.copy') }}
        </button>
      </div>
      <div class="modal-actions">
        <button type="button" class="primary small" @click="emit('close-backup')">{{ t('volumes.done') }}</button>
      </div>
    </div>
  </div>

  <div v-if="importOpen" class="modal-backdrop" @click.self="emit('close-import')">
    <div class="modal vol-modal" role="dialog" aria-modal="true" aria-labelledby="import-modal-title">
      <div class="modal-head">
        <div class="modal-title">
          <div class="tile"><Upload :size="17" /></div>
          <div>
            <h2 id="import-modal-title">{{ t('volumes.importModalTitle') }}</h2>
            <p class="muted tiny">{{ t('volumes.importModalDesc') }}</p>
          </div>
        </div>
        <button type="button" class="icon-btn" :aria-label="t('volumes.close')" @click="emit('close-import')">
          <X :size="14" />
        </button>
      </div>
      <label class="field">
        <span>{{ t('volumes.importTargetVolume') }}</span>
        <input
          :value="importName"
          type="text"
          class="mono"
          :placeholder="t('volumes.importTargetPlaceholder')"
          autocomplete="off"
          spellcheck="false"
          @input="emit('update:importName', $event.target.value)"
        />
      </label>
      <label class="field">
        <span>{{ t('volumes.importPathLabel') }}</span>
        <input
          :value="importPath"
          type="text"
          class="mono"
          :placeholder="t('volumes.importPathPlaceholder')"
          autocomplete="off"
          spellcheck="false"
          @input="emit('update:importPath', $event.target.value)"
        />
      </label>
      <p class="muted tiny">
        <i18n-t keypath="volumes.importPathHint">
          <template #path><code class="inline-code">/data/backups/volumes</code></template>
        </i18n-t>
      </p>
      <p v-if="importError" class="banner error-banner">{{ importError }}</p>
      <p class="vol-warn">
        <TriangleAlert :size="12" />
        <span>{{ t('volumes.importWarning') }}</span>
      </p>
      <div class="modal-actions">
        <button type="button" class="ghost small" :disabled="importing" @click="emit('close-import')">
          {{ t('volumes.cancel') }}
        </button>
        <button type="button" class="primary small" :disabled="importing" @click="emit('submit-import')">
          <LoaderCircle v-if="importing" :size="11" class="spin" />
          <Upload v-else :size="11" />
          {{ importing ? t('volumes.importing') : t('volumes.importRestore') }}
        </button>
      </div>
    </div>
  </div>
</template>
