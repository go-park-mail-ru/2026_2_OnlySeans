import assert from 'node:assert/strict';
import { validRunID, filmPrefix, filmInput, readPageValid } from './model.mjs';

const ids = new Set();
for (let i = 0; i < 100000; i++) {
  const f = filmInput('validation', i);
  assert.ok(f.title.startsWith(filmPrefix('validation')));
  assert.ok(f.title.length >= 1 && f.title.length <= 255);
  assert.ok(f.original_title.length > 0 && f.original_title.length <= 255);
  assert.equal(f.film_type, 'movie');
  assert.ok(f.release_year >= 1888 && f.release_year <= 2200);
  assert.ok(f.duration_min >= 1 && f.duration_min <= 6000);
  assert.ok([0, 6, 12, 16, 18].includes(f.age_limit));
  assert.ok(f.description.length <= 10000);
  ids.add(f.title);
}
assert.equal(ids.size, 100000);
assert.ok(validRunID('baseline-1'));
assert.ok(!validRunID('../prod'));
assert.ok(!validRunID("x' OR 1=1"));
assert.throws(() => filmInput('x', -1));
assert.ok(readPageValid({total: 3, limit: 2, offset: 0, films: [{id: 1}, {id: 2}]}, 2, 0, 3));
assert.ok(readPageValid({total: 3, limit: 2, offset: 2, films: [{id: 3}]}, 2, 2, 3));
assert.ok(!readPageValid({total: 3, limit: 2, offset: 0, films: [{id: 2}, {id: 1}]}, 2, 0, 3));
assert.ok(!readPageValid({total: 2, limit: 2, offset: 0, films: [{id: 1}, {id: 2}]}, 2, 0, 3));
console.log('PASS: 100000 unique valid payloads; run ID and page validation.');
