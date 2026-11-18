import test from 'node:test';
import assert from 'node:assert/strict';
import {guestIdentity, createGuest} from '../guest.js';

test('guest identities meet API limits and differ between tabs', () => {
  const a = guestIdentity(), b = guestIdentity();
  assert.match(a.email, /^guest-[0-9a-f]{32}@guest\.invalid$/);
  assert.match(a.password, /^[0-9a-f]{64}$/);
  assert.match(a.name, /^Guest_[0-9a-f]{16}$/);
  assert.notEqual(a.email, b.email);assert.notEqual(a.password, b.password);assert.notEqual(a.name, b.name);
});

test('one-click entry authenticates and creates only a server-owned character', async () => {
  const calls = [], pair = {access_token:'access', refresh_token:'refresh'}, character = {id:'server-id'};
  const result = await createGuest(async (path, body, bearer) => {
    calls.push({path, body, bearer});
    return path.endsWith('login') ? pair : path.endsWith('characters') ? character : {};
  });
  assert.deepEqual(result, {pair, character});
  assert.deepEqual(calls.map(c=>c.path), ['/api/v1/auth/register','/api/v1/auth/login','/api/v1/characters']);
  assert.deepEqual(calls[0].body, calls[1].body);
  assert.deepEqual(Object.keys(calls[2].body), ['name']);assert.equal(calls[2].bearer, 'access');
});

test('registration quota failure stops setup without login or retries', async () => {
  let count = 0;
  await assert.rejects(createGuest(async () => {count++;throw new Error('Rate limited');}), /Rate limited/);
  assert.equal(count, 1);
});

test('character failure revokes issued tokens and preserves the original error', async () => {
  const paths = [];
  await assert.rejects(createGuest(async (path, body) => {
    paths.push(path);
    if (path.endsWith('login')) return {access_token:'access', refresh_token:'refresh'};
    if (path.endsWith('characters')) throw new Error('Character unavailable');
    if (path.endsWith('logout')) {assert.deepEqual(body, {refresh_token:'refresh'});throw new Error('Offline');}
  }), /Character unavailable/);
  assert.equal(paths.at(-1), '/api/v1/auth/logout');
});

test('cancellation after login revokes the family without creating a character', async () => {
  let current = true;const paths = [];
  await assert.rejects(createGuest(async path => {
    paths.push(path);
    if (path.endsWith('login')) {current = false;return {refresh_token:'refresh'};}
  }, () => current), /Session ended/);
  assert.deepEqual(paths, ['/api/v1/auth/register','/api/v1/auth/login','/api/v1/auth/logout']);
});
