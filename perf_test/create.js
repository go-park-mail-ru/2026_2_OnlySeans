import http from 'k6/http';
import { check } from 'k6';
import exec from 'k6/execution';
import { Counter } from 'k6/metrics';
import { filmInput } from './model.mjs';
import { config, integer, login, parseBody, summary } from './common.js';

const { baseURL, runID } = config();
const count = integer('FILM_COUNT', 100000, 1, 100000);
const vus = integer('CREATE_VUS', 20, 1, 200);
const startTotal = integer('START_TOTAL', 0, 0, 100000000);
const created = new Counter('created_films');

export const options = {
  scenarios: {
    create_films: {
      executor: 'shared-iterations', vus, iterations: count,
      maxDuration: __ENV.CREATE_MAX_DURATION || '2h',
    },
  },
  thresholds: {
    created_films: ['count==' + count],
    'http_reqs{operation:create}': ['count==' + count],
    'http_req_failed{operation:create}': ['rate==0'],
    'http_req_duration{operation:create}': ['p(95)>=0'],
    'checks{operation:create}': ['rate==1'],
  },
  summaryTrendStats: ['avg', 'min', 'med', 'max', 'p(90)', 'p(95)', 'p(99)'],
};

export function setup() {
  const session = login(baseURL);
  const preflight = http.get(baseURL + '/films?limit=1&offset=0', {
    tags: { operation: 'setup', name: 'GET /films' }, redirects: 0,
  });
  const body = parseBody(preflight);
  if (preflight.status !== 200 || !body || body.total !== startTotal) {
    throw new Error('API total differs from the isolated database; refusing to create films');
  }
  return { session };
}

export default function (data) {
  const input = filmInput(runID, exec.scenario.iterationInTest);
  const response = http.post(baseURL + '/films', JSON.stringify(input), {
    headers: { 'Content-Type': 'application/json' },
    cookies: { session_id: { value: data.session, replace: true } },
    tags: { operation: 'create', name: 'POST /films' },
    redirects: 0,
    timeout: '30s',
  });
  const body = parseBody(response);
  const valid = check(response, {
    '201 and valid created id': (r) => r.status === 201 && body !== null &&
      Number.isSafeInteger(body.id) && body.id > 0,
  }, { operation: 'create' });
  created.add(valid ? 1 : 0);
  if (!valid && exec.scenario.iterationInTest < 5) console.error('Create failed: HTTP ' + response.status);
  if (response.status === 401 || response.status === 403) exec.test.abort('Authorization failed');
}

export function handleSummary(data) { return summary(data, 'create'); }
