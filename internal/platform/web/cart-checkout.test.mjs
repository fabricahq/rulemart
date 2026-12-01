// Tests of static/cart-checkout.js, which the cart's page keeps its checkout's state with and asks for it with. make
// check runs them with node --test when Node is installed. They live outside static/, which the site embeds and serves.

import assert from 'node:assert/strict';
import { createHash, webcrypto } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import vm from 'node:vm';

/** Return window.skillmartCheckout, as static/cart-checkout.js defines it in a browser whose other globals are globals. */
function loadCheckout(globals = {}) {
  const window = {};
  vm.runInNewContext(readFileSync(new URL('./static/cart-checkout.js', import.meta.url), 'utf8'), { ...globals, window });
  return window.skillmartCheckout;
}

const { start, change, accept, fail, isCurrent, isPending, blocks: blocksIn } = loadCheckout();

/** Return the blocks the tab shows of checkout, as plain values of this test's realm, which deepEqual compares. */
const blocks = (checkout, tab) => JSON.parse(JSON.stringify(blocksIn(checkout, tab)));
const first = { prompt: 'first prompt', commands: [{ heading: '', commands: 'first commands' }] };
const second = { prompt: 'second prompt', commands: [{ heading: '', commands: 'second commands' }] };

test('should be pending, with no answer, before the first answer arrives', () => {
  const checkout = start();

  assert.equal(isPending(checkout), true);
  assert.equal(isCurrent(checkout), false);
  assert.equal(checkout.answer, null);
});

test('should be current when the answer to the current revision arrives', () => {
  const checkout = accept(start(), start().revision, first);

  assert.equal(isCurrent(checkout), true);
  assert.equal(isPending(checkout), false);
  assert.equal(checkout.answer, first);
});

test('should be stale and pending, keeping the earlier answer to show, as soon as the cart changes', () => {
  const answered = accept(start(), 0, first);

  const checkout = change(answered);

  assert.equal(isCurrent(checkout), false);
  assert.equal(isPending(checkout), true);
  assert.equal(checkout.answer, first);
});

test('should ignore an answer to an earlier revision that arrives after the cart changed', () => {
  const asked = start();
  const changed = change(asked);

  const checkout = accept(changed, asked.revision, first);

  assert.equal(checkout.answer, null);
  assert.equal(isCurrent(checkout), false);
  assert.equal(isPending(checkout), true);
});

test('should keep the newer answer when answers arrive out of order', () => {
  const asked = start();
  const changed = change(asked);
  const answered = accept(changed, changed.revision, second);

  const checkout = accept(answered, asked.revision, first);

  assert.equal(checkout.answer, second);
  assert.equal(isCurrent(checkout), true);
});

test('should fail, and not be current, when the request for the current revision fails after an earlier answer', () => {
  const changed = change(accept(start(), 0, first));

  const checkout = fail(changed, changed.revision);

  assert.equal(checkout.failed, true);
  assert.equal(isCurrent(checkout), false);
  assert.equal(isPending(checkout), false);
  assert.equal(checkout.answer, first);
});

test('should ignore the failure of a request for an earlier revision', () => {
  const asked = start();
  const changed = change(asked);

  const checkout = fail(changed, asked.revision);

  assert.equal(checkout.failed, false);
  assert.equal(isPending(checkout), true);
});

test('should ignore a failure for a revision already answered', () => {
  const answered = accept(start(), 0, first);

  const checkout = fail(answered, 0);

  assert.equal(checkout.failed, false);
  assert.equal(isCurrent(checkout), true);
});

test('should be pending again, without the failure, when asked again after a failure', () => {
  const failed = fail(change(accept(start(), 0, first)), 1);

  const checkout = change(failed);

  assert.equal(checkout.failed, false);
  assert.equal(isPending(checkout), true);
  assert.equal(checkout.answer, first);
});

test('should show each step of the commands as its own block, numbered under its heading, when the cart holds an unvetted library', () => {
  const answer = {
    prompt: 'the prompt',
    commands: [{ heading: 'Fetch and review', commands: 'the review' }, { heading: 'After you\'ve reviewed, import', commands: 'the import' }],
  };

  const shown = blocks(accept(start(), 0, answer), 'commands');

  assert.deepEqual(shown, [
    { heading: '1. Fetch and review', text: 'the review' },
    { heading: '2. After you\'ve reviewed, import', text: 'the import' },
  ]);
});

test('should show the commands as one block without a heading when they are one step', () => {
  const shown = blocks(accept(start(), 0, first), 'commands');

  assert.deepEqual(shown, [{ heading: '', text: 'first commands' }]);
});

test('should show the prompt as one block without a heading', () => {
  const shown = blocks(accept(start(), 0, first), 'prompt');

  assert.deepEqual(shown, [{ heading: '', text: 'first prompt' }]);
});

test('should show no block before the first answer, or when nothing in the cart can be checked out', () => {
  const nothing = accept(start(), 0, { prompt: '', commands: [] });

  assert.deepEqual(blocks(start(), 'commands'), []);
  assert.deepEqual(blocks(nothing, 'commands'), []);
  assert.deepEqual(blocks(nothing, 'prompt'), []);
});

/** Post cart to /cart/checkout.json with post, in a secure context's browser, with Web Crypto, unless crypto is given,
 * whose fetch answers with status and answer, and return what post returned or rejected with, and the requests fetch
 * received, each its URL and options. */
async function post(cart, { status = 200, answer = first, crypto = webcrypto } = {}) {
  const requests = [];
  const fetch = async (url, options) => {
    requests.push({ url, options });
    return { ok: status >= 200 && status < 300, status, json: async () => answer };
  };
  const checkout = loadCheckout({ fetch, crypto, TextEncoder });
  const result = await checkout.post('/cart/checkout.json', cart).then((value) => ({ value }), (error) => ({ error }));
  return { ...result, requests };
}

const cart = { cart: ['example/rules::techs/go/return-errors'], fork: {}, restOfGroups: {}, confirmed: {}, repo: '', project: '' };

test('should post the cart as JSON to the checkout, same-origin, and return its answer', async () => {
  const { value, requests } = await post(cart);

  assert.equal(value, first);
  assert.equal(requests.length, 1);
  const [{ url, options }] = requests;
  assert.equal(url, '/cart/checkout.json');
  assert.equal(options.method, 'POST');
  assert.equal(options.credentials, 'same-origin');
  assert.equal(options.headers['Content-Type'], 'application/json');
  assert.deepEqual(JSON.parse(options.body), cart);
});

test('should reject when the checkout answers with an error status', async () => {
  const { error } = await post(cart, { status: 403 });

  assert.match(error.message, /403/);
});

test('should send the SHA-256 of the exact body it posts as x-amz-content-sha256, which CloudFront needs to sign a body', async () => {
  // A repository named with a letter outside ASCII, so the hash must be of the body's UTF-8 bytes.
  const { requests } = await post({ ...cart, repo: 'octocat/règles' });

  const [{ options }] = requests;
  const expected = createHash('sha256').update(options.body, 'utf8').digest('hex');
  assert.equal(options.headers['x-amz-content-sha256'], expected);
});

test('should post the cart without x-amz-content-sha256 when the browser has no Web Crypto', async () => {
  const { value, requests } = await post(cart, { crypto: {} });

  assert.equal(value, first);
  assert.equal(requests.length, 1);
  const [{ options }] = requests;
  assert.equal('x-amz-content-sha256' in options.headers, false);
  assert.deepEqual(JSON.parse(options.body), cart);
});
