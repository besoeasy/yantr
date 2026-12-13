import { ref } from 'vue';
import { useApiUrl } from './useApiUrl';

export function useJobs() {
  const { apiUrl } = useApiUrl();
  const loading = ref(false);
  const error = ref(null);

  // Internal detail fetch that keeps a 404 (job gone: evicted, or core
  // restarted and lost its in-memory store) distinct from a transient
  // failure. fetchJob below keeps its long-standing job-or-null contract
  // for its other callers; only the poller needs the distinction.
  async function fetchJobDetail(jobId) {
    if (!jobId) return { job: null, missing: false };
    try {
      const res = await fetch(`${apiUrl.value}/api/jobs/${jobId}`);
      if (res.status === 404) return { job: null, missing: true };
      if (!res.ok) return { job: null, missing: false };
      const data = await res.json();
      return { job: data.success ? data.job : null, missing: false };
    } catch (err) {
      console.warn('[jobs] failed to fetch job:', err);
      return { job: null, missing: false };
    }
  }

  async function fetchJob(jobId) {
    const { job } = await fetchJobDetail(jobId);
    return job;
  }

  async function fetchActiveJob(target) {
    if (!target) return null;
    try {
      const res = await fetch(`${apiUrl.value}/api/jobs/active?target=${encodeURIComponent(target)}`);
      if (!res.ok) return null;
      const data = await res.json();
      return data.active && data.job ? data.job : null;
    } catch (err) {
      console.warn('[jobs] failed to check active job:', err);
      return null;
    }
  }

  // Every currently running job. The unfiltered active endpoint returns
  // `{ jobs: [...] }` (running only); needed where the exact target is not
  // known up front, e.g. recovering a deploy of app instance >= 2, whose
  // job target is the project name (`<appId>-<instanceId>`), not the app id.
  async function fetchActiveJobs() {
    try {
      const res = await fetch(`${apiUrl.value}/api/jobs/active`);
      if (!res.ok) return [];
      const data = await res.json();
      if (Array.isArray(data.jobs)) return data.jobs;
      return data.job ? [data.job] : [];
    } catch (err) {
      console.warn('[jobs] failed to list active jobs:', err);
      return [];
    }
  }

  async function pollJobUntilDone(jobId, onProgress = null, maxAttempts = 900) {
    let attempts = 0;
    // Consecutive 404s, as opposed to transient failures (network error,
    // 5xx, timeout abort). A job that is gone — evicted, or lost when core
    // restarted — will 404 forever, so burning the whole ~30min attempt
    // budget on it only strands the caller on a spinner. Five misses
    // (~10s) is long enough to ride out a restart blip, short enough to
    // give up promptly. Transient failures keep the long budget and
    // neither increment nor reset the streak: only a fetched job proves
    // the job still exists and resets it.
    let consecutiveMisses = 0;
    while (attempts < maxAttempts) {
      attempts++;
      const { job, missing } = await fetchJobDetail(jobId);
      if (missing) {
        consecutiveMisses++;
        if (consecutiveMisses >= 5) {
          return { success: false, error: 'Job not found' };
        }
        await new Promise((resolve) => setTimeout(resolve, 2000));
        continue;
      }
      if (!job) {
        await new Promise((resolve) => setTimeout(resolve, 2000));
        continue;
      }
      consecutiveMisses = 0;

      if (onProgress && typeof onProgress === 'function') {
        onProgress(job);
      }

      if (job.status === 'completed') {
        return { success: true, job };
      }
      if (job.status === 'failed') {
        return { success: false, job, error: job.error || 'Operation failed' };
      }

      // Wait 2s before next poll
      await new Promise((resolve) => setTimeout(resolve, 2000));
    }

    return { success: false, error: 'Job polling timed out' };
  }

  return {
    fetchJob,
    fetchActiveJob,
    fetchActiveJobs,
    pollJobUntilDone,
    loading,
    error,
  };
}
