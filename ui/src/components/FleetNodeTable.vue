<script setup>
import { useI18n } from 'vue-i18n'
import { AlertTriangle, RadioTower } from '@lucide/vue'
import { formatPercent, formatUptime } from '../lib/machineMetrics.js'
import MachineSpark from './MachineSpark.vue'
import FleetNodeMenu from './FleetNodeMenu.vue'

defineProps({
  entries: { type: Array, required: true },
})

const emit = defineEmits(['open', 'remove'])
const { t } = useI18n()

function meterByKey(entry, key) {
  return entry.meters?.find((m) => m.key === key) || null
}

function host(entry) {
  return entry.snapshot?.host || entry.summary?.host || null
}

function hasPodmanIssue(entry) {
  return entry.online && host(entry)?.podman_ok === false
}
</script>

<template>
  <div class="fleet-table-wrap">
    <table class="fleet-table">
      <thead>
        <tr>
          <th>{{ t('nodes.colNode') }}</th>
          <th>{{ t('nodes.colEnv') }}</th>
          <th>{{ t('machine.vitals.cpu') }}</th>
          <th>{{ t('machine.vitals.memory') }}</th>
          <th>{{ t('machine.vitals.disk') }}</th>
          <th>{{ t('nodes.colWorkloads') }}</th>
          <th>{{ t('nodes.colStatus') }}</th>
          <th>{{ t('nodes.lastSeen') }}</th>
          <th />
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="entry in entries"
          :key="entry.machine.id"
          :class="['fleet-row', { offline: !entry.online }]"
          tabindex="0"
          @click="emit('open', entry.machine)"
          @keydown.enter="emit('open', entry.machine)"
        >
          <td>
            <div class="fleet-row-node">
              <span :class="['fcard-dot', entry.health.status]" aria-hidden="true" />
              <div class="fleet-row-id">
                <span class="fleet-row-name">{{ entry.machine.name }}</span>
                <span v-if="entry.hostLabel || entry.ip" class="fleet-row-host">
                  {{ [entry.hostLabel, entry.ip].filter(Boolean).join(' · ') }}
                </span>
              </div>
            </div>
          </td>

          <td>
            <div class="fleet-row-env">
              <span>{{ entry.osLabel || '—' }}</span>
              <small v-if="host(entry)">
                {{
                  [
                    host(entry).arch,
                    host(entry).podman_ok && host(entry).podman_version
                      ? `Podman ${host(entry).podman_version}`
                      : '',
                    entry.online && Number(host(entry).uptime_sec) > 0
                      ? formatUptime(host(entry).uptime_sec)
                      : '',
                  ]
                    .filter(Boolean)
                    .join(' · ')
                }}
              </small>
            </div>
          </td>

          <td>
            <div class="fleet-row-cpu-cell">
              <div v-if="entry.sparkPoints.length" class="fleet-row-spark">
                <MachineSpark
                  :points="entry.sparkPoints"
                  :min="0"
                  :max="100"
                  :height="20"
                  :aria-label="t('machine.vitals.cpu')"
                />
              </div>
              <div v-if="meterByKey(entry, 'cpu')" class="fleet-row-metric">
                <div :class="['fleet-row-metric-head', meterByKey(entry, 'cpu').tone]">
                  <span>{{ formatPercent(meterByKey(entry, 'cpu').percent, 0) }}</span>
                </div>
                <div class="fleet-row-bar">
                  <i
                    :class="meterByKey(entry, 'cpu').tone"
                    :style="{ width: `${meterByKey(entry, 'cpu').percent}%` }"
                  />
                </div>
              </div>
              <span v-else class="muted">—</span>
            </div>
          </td>

          <td>
            <div v-if="meterByKey(entry, 'memory')" class="fleet-row-metric">
              <div :class="['fleet-row-metric-head', meterByKey(entry, 'memory').tone]">
                <span>{{ formatPercent(meterByKey(entry, 'memory').percent, 0) }}</span>
              </div>
              <div class="fleet-row-bar">
                <i
                  :class="meterByKey(entry, 'memory').tone"
                  :style="{ width: `${meterByKey(entry, 'memory').percent}%` }"
                />
              </div>
            </div>
            <span v-else class="muted">—</span>
          </td>

          <td>
            <div v-if="meterByKey(entry, 'disk')" class="fleet-row-metric">
              <div :class="['fleet-row-metric-head', meterByKey(entry, 'disk').tone]">
                <span>{{ formatPercent(meterByKey(entry, 'disk').percent, 0) }}</span>
              </div>
              <div class="fleet-row-bar">
                <i
                  :class="meterByKey(entry, 'disk').tone"
                  :style="{ width: `${meterByKey(entry, 'disk').percent}%` }"
                />
              </div>
            </div>
            <span v-else class="muted">—</span>
          </td>

          <td>
            <div class="fleet-row-workloads">
              <span>{{ entry.stat?.running ?? '—' }}/{{ entry.stat?.containers ?? '—' }}</span>
              <small>{{ t('nodes.kpiStacksCount', { n: entry.stat?.stacks ?? 0 }) }}</small>
            </div>
          </td>

          <td>
            <div class="fleet-row-badges">
              <span :class="['fcard-status-pill', entry.health.status]">
                {{ t(`nodes.health.${entry.health.status}`) }}
              </span>
              <span v-if="hasPodmanIssue(entry)" class="fchip danger">
                <AlertTriangle :size="10" />
                {{ t('nodes.issue.podmanDown') }}
              </span>
              <span
                v-else-if="entry.relay"
                :class="['fchip', entry.relay.status]"
                :title="entry.relay.title"
              >
                <RadioTower :size="10" />
                <span>{{ entry.relay.label }}</span>
              </span>
            </div>
          </td>

          <td>
            <span class="fleet-row-seen">{{ entry.lastSeenLabel }}</span>
          </td>

          <td>
            <FleetNodeMenu
              :machine="entry.machine"
              :ip="entry.ip"
              @open="emit('open', $event)"
              @remove="emit('remove', $event)"
            />
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
