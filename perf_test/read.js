import http from 'k6/http';
import { check } from 'k6';
import { readPageValid } from './model.mjs';
import { config, integer, parseBody, summary } from './common.js';

const { baseURL } = config();
const vus = integer('READ_VUS', 20, 1, 200);
const limit = integer('READ_LIMIT', 20, 1, 100);
const offset = integer('READ_OFFSET', 0, 0, 100000000);
const expectedTotal = integer('EXPECTED_TOTAL', 100000, 1, 100000000);
if (offset + limit > expectedTotal) throw new Error('Use a full page within the confirmed data set');
const url = baseURL + '/films?limit=' + limit + '&offset=' + offset;

export const options = {
  scenarios: {
    read_films: {
      executor: 'constant-vus', vus,
      duration: __ENV.READ_DURATION || '60s',
      gracefulStop: '30s',
    },
  },
  thresholds: {
    'http_reqs{operation:read}': ['count>0'],
    'http_req_failed{operation:read}': ['rate==0'],
    'http_req_duration{operation:read}': ['p(95)>=0'],
    'checks{operation:read}': ['rate==1'],
  },
  summaryTrendStats: ['avg', 'min', 'med', 'max', 'p(90)', 'p(95)', 'p(99)'],
};

export function setup() {
  const response = http.get(url, { tags: { operation: 'setup', name: 'GET /films' }, redirects: 0 });
  if (response.status !== 200 || !readPageValid(parseBody(response), limit, offset, expectedTotal)) {
    throw new Error('Wrong API data or invalid pagination; refusing to start benchmark');
  }
}

export default function () {
  const response = http.get(url, {
    tags: { operation: 'read', name: 'GET /films' },
    redirects: 0, timeout: '30s',
  });
  check(response, {
    '200 and correct page': (r) => r.status === 200 &&
      readPageValid(parseBody(r), limit, offset, expectedTotal),
  }, { operation: 'read' });
}

export function handleSummary(data) { return summary(data, 'read'); }
