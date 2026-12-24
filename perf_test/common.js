import http from 'k6/http';
import { filmPrefix } from './model.mjs';

export function integer(name, fallback, min, max) {
  const raw = __ENV[name] || String(fallback);
  if (!/^\d+$/.test(raw)) throw new Error(name + ' must be a positive/non-negative integer');
  const n = Number(raw);
  if (!Number.isSafeInteger(n) || n < min || n > max) throw new Error(name + ' outside allowed range');
  return n;
}

export function config() {
  if (__ENV.PERF_CONFIRM !== 'isolated-onlyseans') throw new Error('Use run.py on a dedicated test instance');
  const baseURL = (__ENV.API_BASE_URL || 'http://127.0.0.1:8080').replace(/\/$/, '');
  if (!/^http:\/\/(127\.0\.0\.1|localhost)(:\d{1,5})?$/.test(baseURL)) {
    throw new Error('Only loopback HTTP URLs are allowed; never target the production domain');
  }
  const runID = __ENV.RUN_ID || '';
  filmPrefix(runID);
  return { baseURL, runID };
}

export function parseBody(response) {
  try { return response.json(); } catch (_) { return null; }
}

export function login(baseURL) {
  const email = __ENV.PERF_ADMIN_EMAIL || '';
  const password = __ENV.PERF_ADMIN_PASSWORD || '';
  if (!/^[a-z0-9._-]+@example\.test$/.test(email) || !password) {
    throw new Error('Set isolated test account credentials (PERF_ADMIN_EMAIL / PERF_ADMIN_PASSWORD)');
  }
  const response = http.post(baseURL + '/login', JSON.stringify({ email, password }), {
    headers: { 'Content-Type': 'application/json' },
    tags: { operation: 'setup', name: 'POST /login' },
    redirects: 0,
    timeout: '30s',
  });
  const cookies = response.cookies.session_id || [];
  if (response.status !== 200 || cookies.length === 0 || !cookies[0].value) {
    throw new Error('Test admin login failed; HTTP ' + response.status);
  }
  return cookies[0].value;
}

export function summary(data, operation) {
  const metrics = data.metrics || {};
  const request = metrics['http_reqs{operation:' + operation + '}'];
  const timing = metrics['http_req_duration{operation:' + operation + '}'];
  const errors = metrics['http_req_failed{operation:' + operation + '}'];
  const report = {
    operation,
    http_requests: request && request.values,
    http_duration_ms: timing && timing.values,
    http_failures: errors && errors.values,
    created_films: metrics.created_films && metrics.created_films.values,
    iterations: metrics.iterations && metrics.iterations.values,
    test_run_duration_ms: data.state && data.state.testRunDurationMs,
  };
  const out = { stdout: JSON.stringify(report, null, 2) + '\n' };
  if (__ENV.SUMMARY_PATH) {
    out[__ENV.SUMMARY_PATH] = JSON.stringify(data, null, 2) + '\n';
  }
  return out;
}
