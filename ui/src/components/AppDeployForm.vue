<script setup>
import { ref, computed, onMounted } from "vue";
import { useRouter } from "vue-router";
import { useI18n } from "vue-i18n";
import { useNotification } from "../composables/useNotification";
import { useApiUrl } from "../composables/useApiUrl";
import { useJobs } from "../composables/useJobs";
import { getApiErrorMessage, readJsonResponse } from "../composables/useApiResponse";
import { usePortConflict } from "../composables/usePortConflict";
import { dashboard } from "../utils/routes.js";
import { AlertTriangle, Check, Play, Plus, X } from "@lucide/vue";

const props = defineProps({
  app: {
    type: Object,
    required: true
  },
  containers: {
    type: Array,
    required: true
  }
});

const router = useRouter();
const toast = useNotification();
const { apiUrl } = useApiUrl();
const { t } = useI18n();
const { fetchActiveJob, fetchActiveJobs, pollJobUntilDone } = useJobs();

onMounted(async () => {
  try {
    // Which instance was deploying is unknown at mount, and deploy jobs are
    // keyed by project name (`${appId}-${instanceId}` for instances > 1),
    // so the exact app-id lookup misses instance >= 2 recovery. Scan the
    // running jobs for this app's project names instead, and keep the
    // exact instance-1 lookup alongside it: the list endpoint only scans
    // the recent jobs, the exact endpoint scans them all, so instance 1
    // keeps its previous behaviour bit-for-bit.
    const [runningJobs, instanceOneJob] = await Promise.all([
      fetchActiveJobs(),
      fetchActiveJob(props.app.id),
    ]);
    const active =
      runningJobs.find((job) => job && job.status === "running" && isProjectNameForApp(job.target)) ||
      instanceOneJob;
    if (active && active.status === "running") {
      deploying.value = true;
      toast.info(t('appDetail.deploymentStillRunning', { name: props.app.name }) || `Deployment for ${props.app.name} is in progress...`);
      const pollRes = await pollJobUntilDone(active.id);
      deploying.value = false;
      if (pollRes.success) {
        toast.success(t('appDetail.installedSuccessfully', { name: props.app.name }));
        setTimeout(() => router.push(dashboard()), 1500);
      }
    }
  } catch (err) {
    console.warn("Failed checking active job:", err);
  }
});

// State
const deploying = ref(false);
const envValues = ref({});
const temporaryInstall = ref(false);
const expirationHours = ref(24);
const customizePorts = ref(false);
const customPortMappings = ref({});
const extraEnvRows = ref([]);

// Computed
const canDeploy = computed(() => !deploying.value && !loadingEnv.value);

// Distinct running instances (project IDs) of this app. The container list
// carries one entry per container, so counting containers overcounts
// multi-service apps — and the next number must be max+1, not count+1, or a
// deleted middle instance causes the new deploy to overwrite a live one.
const appInstances = computed(() => {
  const seen = [];
  for (const c of props.containers) {
    if (c?.app?.id !== props.app.id) continue;
    const pid = c?.app?.projectId;
    if (!pid || seen.includes(pid)) continue;
    seen.push(pid);
  }
  return seen.sort();
});

function instanceNumber(projectId) {
  if (projectId === props.app.id) return 1;
  const rest = projectId.slice(props.app.id.length + 1);
  const n = parseInt(rest, 10);
  return Number.isInteger(n) && n > 1 ? n : 0;
}

// Deploy jobs are keyed by project name: the app id for instance 1,
// `${appId}-${instanceId}` above that (see handlers_apps.go). Recovery has
// to query that name, not the app id, or an instance >= 2 deploy can never
// be found again.
function projectNameForInstance(instanceNum) {
  return instanceNum > 1 ? `${props.app.id}-${instanceNum}` : props.app.id;
}

function isProjectNameForApp(target) {
  if (!target) return false;
  if (target === props.app.id) return true;
  if (!target.startsWith(`${props.app.id}-`)) return false;
  // The suffix is a bare integer instance number. Requiring the exact
  // spelling keeps a sibling app whose id merely starts with this app's
  // id (e.g. `<appId>-extra`) from matching as an "instance".
  const rest = target.slice(props.app.id.length + 1);
  const n = parseInt(rest, 10);
  return Number.isInteger(n) && n > 1 && String(n) === rest;
}

const instanceCount = computed(() => appInstances.value.length);

const nextInstanceNumber = computed(() => {
  let max = 0;
  for (const pid of appInstances.value) {
    max = Math.max(max, instanceNumber(pid));
  }
  return max + 1;
});

// "" = deploy a new instance; otherwise the project ID being edited in place.
const editProjectId = ref("");
const loadingEnv = ref(false);

const EXPIRY_TIERS = [1, 6, 12, 24, 72, 168, 336, 720];

function resetNewForm() {
  envValues.value = {};
  extraEnvRows.value = [];
  customPortMappings.value = {};
  customizePorts.value = false;
  temporaryInstall.value = false;
  expirationHours.value = 24;
}

async function onInstanceChange() {
  const pid = editProjectId.value;
  if (!pid) {
    // Back to a fresh deploy: drop the previous instance's secrets so they
    // can never leak into the new instance's env file.
    resetNewForm();
    return;
  }
  await loadInstanceEnv(pid);
}

async function loadInstanceEnv(pid) {
  loadingEnv.value = true;
  try {
    const res = await fetch(`${apiUrl.value}/api/stacks/${encodeURIComponent(pid)}/env`);
    const data = await res.json();
    if (!res.ok || !data.success) {
      throw new Error(data.error || `HTTP ${res.status}`);
    }
    // Prefill everything stored, not just catalog-declared vars: undeclared
    // keys have no visible input, but carrying them through preserves them
    // instead of silently deleting them on save.
    envValues.value = { ...(data.env || {}) };

    // Preserve current host ports so an env-only edit does not remap them.
    const instanceContainers = props.containers.filter(
      (c) => c?.app?.id === props.app.id && c?.app?.projectId === pid
    );
    const published = [];
    for (const c of instanceContainers) {
      for (const p of c?.ports ?? []) {
        if (p?.PublicPort) published.push(p);
      }
    }
    const mappings = {};
    for (const port of allPorts.value) {
      // Catalog ports serialize as strings, podman reports numbers.
      const match = published.find(
        (p) => Number(p.PrivatePort) === Number(port.containerPort) &&
          String(p.Type || "").toLowerCase() === String(port.protocol || "").toLowerCase()
      );
      if (match) mappings[`${port.hostPort}/${port.protocol}`] = match.PublicPort;
    }
    customPortMappings.value = mappings;
    customizePorts.value = Object.keys(mappings).length > 0;

    // Preserve temporary-install expiry. Expiry is stamped from deploy time,
    // so round the remaining life UP to the next tier rather than silently
    // un-expiring the install.
    let remainingHours = 0;
    for (const c of instanceContainers) {
      const at = parseInt(c?.labels?.["yantr.expireAt"], 10);
      if (Number.isFinite(at) && at > 0) {
        remainingHours = Math.max(remainingHours, Math.ceil((at - Date.now() / 1000) / 3600));
      }
    }
    if (remainingHours > 0) {
      temporaryInstall.value = true;
      expirationHours.value = EXPIRY_TIERS.find((h) => h >= remainingHours) ?? remainingHours;
    } else {
      temporaryInstall.value = false;
    }

    toast.success(t('appDetail.envLoaded', { project: pid }));
  } catch (e) {
    // Fall back to a blank new-instance form rather than saving half-loaded state.
    editProjectId.value = "";
    resetNewForm();
    toast.error(t('appDetail.loadEnvFailed', { message: e?.message || e }));
  } finally {
    loadingEnv.value = false;
  }
}


const allPorts = computed(() => {
  return Array.isArray(props.app?.composePorts) ? props.app.composePorts : [];
});

// Port conflict detection
// Port conflict detection.
//
// Also detects duplicates *within this form*, not just against other running
// containers — previously assigning one host port to two fields was reported as
// "Available" twice and then failed at `podman compose up`.
const { getPortStatus: getPortStatusFn } = usePortConflict(computed(() => props.containers));

function getPortStatus(port) {
  return getPortStatusFn(port, customPortMappings.value);
}

// Helpers
function randomInt(max) {
  if (!Number.isInteger(max) || max <= 0) return 0;
  if (window.crypto?.getRandomValues) {
    const arr = new Uint32Array(1);
    window.crypto.getRandomValues(arr);
    return arr[0] % max;
  }
  return Math.floor(Math.random() * max);
}

function randomStringFromCharacters(characters, length) {
  if (!characters || length <= 0) return "";
  let result = "";
  for (let i = 0; i < length; i += 1) {
    result += characters[randomInt(characters.length)];
  }
  return result;
}

function addExtraEnvRow() {
  extraEnvRows.value.push({ key: '', value: '' });
}

function removeExtraEnvRow(index) {
  extraEnvRows.value.splice(index, 1);
}

function getGeneratorRule(envVar) {
  const rules = props.app?.envGenerators;
  if (!rules || typeof rules !== "object") return null;
  const rule = rules[envVar];
  if (!rule || typeof rule !== "object" || Array.isArray(rule)) return null;
  return rule;
}

function resolveGeneratorCharacters(rule) {
  if (typeof rule.characters === "string" && rule.characters.length > 0) {
    return rule.characters;
  }
  const charsets = {
    alnum: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789",
    hex: "0123456789abcdef",
    numeric: "0123456789",
    alpha: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz",
    base64url: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_",
    alnum_symbols: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789!@#$%^&*()-_=+[]{}:,.?",
  };
  const selected = typeof rule.charset === "string" ? rule.charset : "alnum";
  return charsets[selected] || charsets.alnum;
}

function resolveGeneratorLength(rule) {
  const parsed = Number.parseInt(rule.length, 10);
  if (!Number.isInteger(parsed)) return 32;
  return Math.max(8, Math.min(parsed, 256));
}

function buildGeneratorRegex(rule) {
  const pattern = typeof rule.regex === "string"
    ? rule.regex
    : typeof rule.pattern === "string"
      ? rule.pattern
      : null;
  if (!pattern) return null;
  try {
    return new RegExp(pattern);
  } catch {
    return false;
  }
}

function generateValueForRule(rule) {
  const length = resolveGeneratorLength(rule);
  const characters = resolveGeneratorCharacters(rule);
  const regex = buildGeneratorRegex(rule);
  if (regex === false) {
    throw new Error(t('appDetail.invalidGeneratorRule'));
  }
  const maxAttempts = 32;
  for (let i = 0; i < maxAttempts; i += 1) {
    const candidate = randomStringFromCharacters(characters, length);
    if (!regex || regex.test(candidate)) {
      return candidate;
    }
  }
  throw new Error(t('appDetail.generationFailed'));
}

function generateEnvValue(envVar) {
  const rule = getGeneratorRule(envVar);
  if (!rule) {
    toast.info(t('appDetail.noGeneratorForVariable'));
    return;
  }
  try {
    const generated = generateValueForRule(rule);
    envValues.value[envVar] = generated;
    toast.success(t('appDetail.generatedValue', { envVar }));
  } catch (error) {
    toast.error(error.message || t('appDetail.generationFailed'));
  }
}

async function deployApp() {
  if (deploying.value) return;

  // Check for port conflicts if customizing ports
  if (customizePorts.value) {
    const conflicts = [];
    allPorts.value.forEach((port) => {
      const status = getPortStatus(port);
      if (status.status === "conflict") {
        conflicts.push(`${port.hostPort}/${port.protocol}: ${status.message}`);
      }
    });

    if (conflicts.length > 0) {
      toast.error(t('appDetail.portConflictsDetected', { conflicts: conflicts.join("\n") }));
      return;
    }
  }

  deploying.value = true;
  const editing = editProjectId.value !== "";
  const instanceNum = editing
    ? instanceNumber(editProjectId.value) || nextInstanceNumber.value
    : nextInstanceNumber.value;
  const instanceSuffix = instanceNum > 1 ? ` #${instanceNum}` : "";
  toast.info(t('appDetail.deployingApp', { name: props.app.name, suffix: instanceSuffix }));

  try {
    const extraEnv = {};
    for (const row of extraEnvRows.value) {
      const k = row.key.trim();
      if (k) extraEnv[k] = row.value;
    }

    const requestBody = {
      appId: props.app.id,
      environment: envValues.value,
      extraEnv,
      instanceId: instanceNum,
    };

    if (temporaryInstall.value) {
      requestBody.expiresIn = expirationHours.value;
    }

    if (customizePorts.value && Object.keys(customPortMappings.value).length > 0) {
      // Typed overrides: [{containerPort, protocol, hostPort}].
      const overrides = [];
      for (const [key, hostPort] of Object.entries(customPortMappings.value)) {
        const hp = parseInt(hostPort, 10);
        if (!hp || hp < 1 || hp > 65535) continue;
        const sep = key.lastIndexOf('/');
        const containerPort = parseInt(sep >= 0 ? key.slice(0, sep) : key, 10);
        const protocol = (sep >= 0 ? key.slice(sep + 1) : 'tcp').toLowerCase();
        if (!containerPort || containerPort < 1 || containerPort > 65535) continue;
        if (protocol !== 'tcp' && protocol !== 'udp') continue;
        overrides.push({ containerPort, protocol, hostPort: hp });
      }
      if (overrides.length > 0) {
        requestBody.customPortMappings = overrides;
      }
    }

    const response = await fetch(`${apiUrl.value}/api/deploy`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(requestBody),
      // The backend route is allowed ~30min (compose pull) plus readiness;
      // bound the spinner by roughly that deadline (via the fetch
      // interceptor's `timeout` option) instead of forever.
      timeout: 35 * 60 * 1000,
    });

    const result = await readJsonResponse(response);

    if (response.ok && result.success) {
      if (result.temporary) {
        toast.success(t('appDetail.deployedAsTemporary', { name: props.app.name, hours: expirationHours.value }));
      } else if (editing) {
        toast.success(t('appDetail.updatedSuccessfully', { name: props.app.name }));
      } else {
        toast.success(t('appDetail.installedSuccessfully', { name: props.app.name }));
      }

      setTimeout(() => {
        router.push(dashboard());
      }, 1500);
    } else {
      throw new Error(getApiErrorMessage(result, t('appDetail.deploymentFailed')));
    }
  } catch (error) {
    try {
      // Recover by the project name of the instance just deployed, not the
      // app id: instance >= 2 jobs are keyed `${appId}-${instanceId}`.
      const targetProject = editing ? editProjectId.value : projectNameForInstance(instanceNum);
      const activeJob = await fetchActiveJob(targetProject);
      if (activeJob && activeJob.status === "running") {
        toast.info(t('appDetail.deploymentStillRunning', { name: props.app.name }) || `Deployment for ${props.app.name} is in progress...`);
        const pollResult = await pollJobUntilDone(activeJob.id);
        if (pollResult.success) {
          if (temporaryInstall.value) {
            toast.success(t('appDetail.deployedAsTemporary', { name: props.app.name, hours: expirationHours.value }));
          } else if (editing) {
            toast.success(t('appDetail.updatedSuccessfully', { name: props.app.name }));
          } else {
            toast.success(t('appDetail.installedSuccessfully', { name: props.app.name }));
          }
          setTimeout(() => router.push(dashboard()), 1500);
          return;
        } else if (pollResult.error) {
          toast.error(t('appDetail.deploymentFailedMessage', { message: pollResult.error }));
          return;
        }
      }
    } catch (checkErr) {
      console.warn("Failed checking active job:", checkErr);
    }

    if (error.name === "AbortError" || (error.message && error.message.includes("timeout"))) {
      toast.error(t('appDetail.deploymentTimeout', { name: props.app.name }));
    } else {
      toast.error(t('appDetail.deploymentFailedMessage', { message: error.message }));
    }
  } finally {
    deploying.value = false;
  }
}
</script>

<template>
  <div class="space-y-6">
    <!-- Target instance: fresh deploy or edit an existing install in place -->
    <div v-if="appInstances.length > 0" class="rounded-2xl border border-zinc-200 bg-white p-6 dark:border-zinc-800 dark:bg-(--page-bg)">
      <label for="target-instance" class="mb-1 block text-[10px] font-bold uppercase tracking-widest text-zinc-700 dark:text-zinc-300">
        {{ t('appDetail.targetInstance') }}
      </label>
      <select
        id="target-instance"
        v-model="editProjectId"
        @change="onInstanceChange"
        :disabled="deploying || loadingEnv"
        class="w-full cursor-pointer rounded-xl border border-zinc-200 bg-white p-2.5 text-[11px] font-bold uppercase tracking-wider text-zinc-900 transition-colors focus:border-zinc-900 focus:outline-none dark:border-zinc-800 dark:bg-(--page-bg) dark:text-white dark:focus:border-white"
      >
        <option value="">{{ t('appDetail.newInstance') }} (#{{ nextInstanceNumber }})</option>
        <option v-for="pid in appInstances" :key="pid" :value="pid">{{ t('appDetail.editInstance') }} #{{ instanceNumber(pid) }} — {{ pid }}</option>
      </select>
      <p v-if="editProjectId" class="mt-2 leading-tight text-[10px] text-zinc-500">{{ t('appDetail.extraVarsEditHint') }}</p>
    </div>

    <!-- Configuration -->
    <div class="rounded-2xl border border-zinc-200 bg-white p-6 dark:border-zinc-800 dark:bg-(--page-bg)">
      <div class="mb-5 flex items-center justify-between">
        <h2 class="text-[10px] font-bold uppercase tracking-widest text-zinc-500">
          {{ t('appDetail.configuration') }}
        </h2>
      </div>

      <div class="space-y-6">
        <!-- Environment Vars -->
        <div v-if="app.environment?.length > 0" class="space-y-4">
          <div v-for="env in app.environment" :key="env.envVar" class="space-y-1.5">
            <!-- for/id associate the label with the input below. The input is a
                 sibling, not a descendant, so without `for` the variable had no
                 accessible name at all. -->
            <label :for="`env-${env.envVar}`" class="flex w-full items-center justify-between text-[10px] font-bold uppercase tracking-widest text-zinc-700 dark:text-zinc-300">
              {{ env.name }}
              <div class="flex items-center gap-2">
                <button
                  v-if="getGeneratorRule(env.envVar)"
                  @click="generateEnvValue(env.envVar)"
                  type="button"
                  class="text-[9px] font-bold uppercase tracking-wider text-emerald-600 transition-colors hover:text-emerald-700 dark:text-emerald-400 dark:hover:text-emerald-300"
                >
                  {{ t('appDetail.generate') }}
                </button>
                <span v-if="env.default" class="rounded border border-zinc-200 px-1.5 py-0.5 font-mono text-[9px] text-zinc-500 dark:border-zinc-800">{{ env.default }}</span>
              </div>
            </label>
            <input
              :id="`env-${env.envVar}`"
              v-model="envValues[env.envVar]"
              type="text"
              :placeholder="env.default || t('appDetail.value')"
              class="w-full rounded-xl border border-zinc-200 bg-transparent px-3 py-2.5 font-mono text-xs text-zinc-900 transition-all placeholder:text-zinc-400 focus:border-zinc-900 focus:outline-none focus:ring-1 focus:ring-zinc-900 dark:border-zinc-800 dark:text-white dark:focus:border-white dark:focus:ring-white"
            />
            <p v-if="env.description" class="leading-tight text-[10px] text-zinc-500">{{ env.description }}</p>
          </div>
        </div>

        <!-- Custom / Extra Environment Variables -->
        <div class="space-y-3 border-t border-zinc-100 pt-5 dark:border-zinc-800">
          <div class="flex items-center justify-between">
            <span class="text-[10px] font-bold uppercase tracking-widest text-zinc-500">{{ t('appDetail.customVars') }}</span>
            <button
              @click="addExtraEnvRow"
              class="flex items-center gap-1 text-[10px] font-bold uppercase tracking-wider text-zinc-900 transition-colors hover:text-black dark:text-white dark:hover:text-zinc-300"
            >
              <Plus :size="11" />
              {{ t('appDetail.addCustomVar') }}
            </button>
          </div>
          <div v-if="extraEnvRows.length > 0" class="space-y-2">
            <div v-for="(row, i) in extraEnvRows" :key="i" class="flex items-center gap-2">
              <input
                v-model="row.key"
                type="text"
                :aria-label="t('appDetail.varName')"
                :placeholder="t('appDetail.varName')"
                class="w-2/5 rounded-xl border border-zinc-200 bg-transparent px-2.5 py-2 font-mono text-xs uppercase text-zinc-900 transition-all placeholder:text-zinc-400 focus:border-zinc-900 focus:outline-none focus:ring-1 focus:ring-zinc-900 dark:border-zinc-800 dark:text-white dark:focus:border-white dark:focus:ring-white"
              />
              <span class="shrink-0 text-xs text-zinc-400 dark:text-zinc-600">=</span>
              <input
                v-model="row.value"
                type="text"
                :aria-label="t('appDetail.varValue')"
                :placeholder="t('appDetail.varValue')"
                class="flex-1 rounded-xl border border-zinc-200 bg-transparent px-2.5 py-2 font-mono text-xs text-zinc-900 transition-all placeholder:text-zinc-400 focus:border-zinc-900 focus:outline-none focus:ring-1 focus:ring-zinc-900 dark:border-zinc-800 dark:text-white dark:focus:border-white dark:focus:ring-white"
              />
              <button
                @click="removeExtraEnvRow(i)"
                :aria-label="t('appDetail.removeVar')"
                class="shrink-0 rounded-md p-1.5 text-zinc-400 transition-all hover:bg-red-50 hover:text-red-500 dark:hover:bg-red-500/10"
              >
                <X :size="13" />
              </button>
            </div>
          </div>
          <p v-else class="text-[10px] text-zinc-400 dark:text-zinc-600">{{ t('appDetail.customVarsHint') }}</p>
        </div>

        <!-- Options Toggles -->
        <div class="space-y-3 border-t border-zinc-100 pt-5 dark:border-zinc-800">

          <!-- Temporary Install -->
          <div class="rounded-xl border border-zinc-200 bg-zinc-50 p-4 transition-colors dark:border-zinc-800 dark:bg-zinc-900/50">
              <div class="flex items-start gap-3">
                  <input type="checkbox" id="temp-install" v-model="temporaryInstall" class="mt-0.5 h-4 w-4 shrink-0 cursor-pointer rounded border-zinc-300 bg-transparent text-black focus:ring-black focus:ring-offset-0 dark:border-zinc-700 dark:text-white dark:focus:ring-white" />
                  <div class="flex-1">
                      <label for="temp-install" class="block cursor-pointer text-[11px] font-bold uppercase tracking-wider text-zinc-900 dark:text-zinc-100">{{ t('appDetail.temporaryInstall') }}</label>
                      <p class="mt-0.5 text-[10px] text-zinc-500">{{ t('appDetail.temporaryInstallDesc') }}</p>
                  </div>
              </div>
              
              <div v-if="temporaryInstall" class="mt-4 pl-7">
                  <label :for="'expiry-hours'" class="mb-1 block text-[10px] font-bold uppercase tracking-wider text-zinc-500">{{ t('appDetail.expiresAfter') }}</label>
                  <select id="expiry-hours" v-model.number="expirationHours" class="w-full cursor-pointer rounded-xl border border-zinc-200 bg-white p-2.5 text-[11px] font-bold uppercase tracking-wider text-zinc-900 transition-colors focus:border-zinc-900 focus:outline-none dark:border-zinc-800 dark:bg-(--page-bg) dark:text-white dark:focus:border-white">
                      <option :value="1">{{ t('appDetail.1hour') }}</option>
                      <option :value="6">{{ t('appDetail.6hours') }}</option>
                      <option :value="12">{{ t('appDetail.12hours') }}</option>
                      <option :value="24">{{ t('appDetail.1day') }}</option>
                      <option :value="72">{{ t('appDetail.3days') }}</option>
                      <option :value="168">{{ t('appDetail.1week') }}</option>
                      <option :value="336">{{ t('appDetail.2weeks') }}</option>
                      <option :value="720">{{ t('appDetail.1month') }}</option>
                  </select>
              </div>
          </div>

          <!-- Custom Ports -->
          <div v-if="allPorts.length > 0" class="rounded-xl border border-zinc-200 bg-zinc-50 p-4 transition-colors dark:border-zinc-800 dark:bg-zinc-900/50">
             <div class="flex items-start gap-3">
                  <input type="checkbox" id="custom-ports" v-model="customizePorts" class="mt-0.5 h-4 w-4 shrink-0 cursor-pointer rounded border-zinc-300 bg-transparent text-black focus:ring-black focus:ring-offset-0 dark:border-zinc-700 dark:text-white dark:focus:ring-white" />
                  <div class="flex-1">
                      <label for="custom-ports" class="block cursor-pointer text-[11px] font-bold uppercase tracking-wider text-zinc-900 dark:text-zinc-100">{{ t('appDetail.portMapping') }}</label>
                      <p class="mt-0.5 text-[10px] text-zinc-500">{{ t('appDetail.advancedConfig') }}</p>
                  </div>
             </div>

              <div v-if="customizePorts" class="mt-5 space-y-4 pl-1">
                  <div v-for="port in allPorts" :key="port.hostPort + '/' + port.protocol" class="space-y-1.5">
                      <div class="flex items-center justify-between font-mono text-[10px] font-bold uppercase tracking-wider text-zinc-500">
                          <span>{{ t('appDetail.internal') }}: {{ port.containerPort }} ({{ port.protocol }})</span>
                      </div>
                      <div class="flex items-center gap-2">
                          <span class="text-sm text-zinc-400">→</span>
                          <label :for="`port-${port.hostPort}-${port.protocol}`" class="a11y-visually-hidden">{{ t('appDetail.hostPortFor', { port: port.containerPort, protocol: port.protocol }) }}</label>
                          <input
                          :id="`port-${port.hostPort}-${port.protocol}`"
                          v-model="customPortMappings[port.hostPort + '/' + port.protocol]"
                          type="number"
                          :placeholder="port.hostPort"
                          class="flex-1 rounded-xl border border-zinc-200 bg-white px-2.5 py-2 font-mono text-xs transition-colors focus:border-zinc-900 focus:outline-none focus:ring-1 focus:ring-zinc-900 dark:border-zinc-800 dark:bg-(--page-bg) dark:focus:border-white dark:focus:ring-white"
                          />
                      </div>
                      <!-- Port Status -->
                      <div v-if="customPortMappings[port.hostPort + '/' + port.protocol]" class="flex items-center justify-end">
                          <div class="flex items-center gap-1.5 text-[9px] font-bold uppercase tracking-wider">
                              <span :class="{
                                  'text-red-500': getPortStatus(port).status === 'conflict',
                                  'text-yellow-500': getPortStatus(port).status === 'warning',
                                  'text-green-500': getPortStatus(port).status === 'available'
                              }">
                                <span v-if="getPortStatus(port).status === 'conflict'" class="flex items-center gap-1"><AlertTriangle :size="10" /> {{ t('appDetail.portConflict') }}</span>
                                <span v-else-if="getPortStatus(port).status === 'available'" class="flex items-center gap-1"><Check :size="10" /> {{ t('appDetail.portAvailable') }}</span>
                                <span v-else>{{ getPortStatus(port).message }}</span>
                              </span>
                          </div>
                      </div>
                  </div>
              </div>
          </div>
        </div>

        <!-- Deploy Button -->
        <div class="pt-4">
           <button
             @click="deployApp"
             :disabled="!canDeploy"
             class="flex w-full items-center justify-center gap-2 rounded-xl bg-zinc-900 px-4 py-3 text-xs font-bold uppercase tracking-wider text-white transition-all hover:bg-black disabled:cursor-not-allowed disabled:opacity-50 dark:border-white dark:bg-white dark:text-zinc-900 dark:hover:bg-zinc-100"
           >
              <span v-if="deploying" class="flex items-center justify-center gap-2">
                 <span class="h-3 w-3 animate-spin rounded-full border-2 border-current border-t-transparent"></span>
                 {{ t('appDetail.initializing') }}
              </span>
              <span v-else class="flex items-center justify-center gap-2">
                 <Play :size="14" fill="currentColor" />
                 {{ editProjectId ? t('appDetail.updateInstance') : (instanceCount > 0 ? t('appDetail.deployAnother') : t('appDetail.installApp')) }}
              </span>
           </button>
           <div v-if="instanceCount > 0" class="mt-3 text-center text-[10px] font-bold uppercase tracking-widest text-zinc-500">
              {{ instanceCount }} {{ instanceCount !== 1 ? t('appDetail.activeInstancesPlural') : t('appDetail.activeInstances') }} {{ t('appDetail.running') }}
           </div>
        </div>
      </div>
    </div>
  </div>
</template>
