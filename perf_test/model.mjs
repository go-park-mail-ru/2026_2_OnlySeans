export function validRunID(value) {
  return typeof value === 'string' && /^[a-z0-9][a-z0-9-]{0,39}$/.test(value);
}

export function filmPrefix(runID) {
  if (!validRunID(runID)) throw new Error('RUN_ID: 1–40 lowercase ASCII letters, digits or hyphens');
  return 'perf-' + runID + '-';
}

const words = ['Aurora', 'Horizon', 'Echo', 'Orbit', 'Forest', 'River', 'Night', 'Signal'];
const ages = [0, 6, 12, 16, 18];

export function filmInput(runID, index) {
  if (!Number.isSafeInteger(index) || index < 0) throw new Error('Invalid film index');
  const word = words[index % words.length];
  return {
    title: filmPrefix(runID) + String(index).padStart(6, '0') + ' ' + word,
    original_title: word + ' ' + (index + 1),
    film_type: 'movie',
    release_year: 1950 + (index % 76),
    duration_min: 80 + (index % 91),
    age_limit: ages[index % ages.length],
    description: 'Synthetic film for OnlySeans performance testing. ' +
      ('A fictional story about characters and their journey. '.repeat(5 + (index % 8))).trim(),
  };
}

export function readPageValid(body, limit, offset, expectedTotal) {
  return body !== null && typeof body === 'object' &&
    body.total === expectedTotal && body.offset === offset && body.limit === limit &&
    Array.isArray(body.films) && body.films.length === Math.max(0, Math.min(limit, expectedTotal - offset)) &&
    body.films.every((film, i, array) => Number.isSafeInteger(film.id) && film.id > 0 &&
      (i === 0 || array[i - 1].id < film.id));
}
