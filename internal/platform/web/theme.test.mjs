// Tests of static/theme.js's part for a rule's or skill's metadata box: it opens or closes the box as the visitor last left it,
// before the page paints, and remembers each change. make check runs them with node --test when Node is installed.

import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import vm from 'node:vm';

const script = readFileSync(new URL('./static/theme.js', import.meta.url), 'utf8');

/**
 * Load theme.js on a page with a rule's or skill's metadata box, open as the server renders it, with storage holding stored, and
 * return the page's root, the box, and the storage once the page has loaded.
 */
function load(stored = {}) {
  const storage = new Map(Object.entries(stored));
  const localStorage = { getItem: (k) => storage.get(k) ?? null, setItem: (k, v) => storage.set(k, v) };
  const box = {
    open: true,
    listeners: {},
    addEventListener(type, fn) {
      this.listeners[type] = fn;
    },
  };
  const root = { dataset: {}, removeAttribute: () => {} };
  const loaded = [];
  const document = {
    documentElement: root,
    addEventListener: (type, fn) => {
      if (type === 'DOMContentLoaded') loaded.push(fn);
    },
    querySelector: () => null,
    querySelectorAll: (selector) => (selector === '[data-metadata]' ? [box] : []),
  };
  vm.runInNewContext(script, { document, window: { addEventListener: () => {} }, localStorage });
  const beforePaint = { ...root.dataset };
  loaded.forEach((fn) => fn());
  return { root, box, storage, beforePaint };
}

test('should leave the box open for a visitor who never closed one', () => {
  const { box, beforePaint } = load();
  assert.equal(box.open, true);
  assert.equal(beforePaint.metadata, undefined);
});

test('should close the box, before the page paints, for a visitor who left one closed', () => {
  const { box, beforePaint } = load({ 'skillmart-metadata': 'closed' });
  assert.equal(beforePaint.metadata, 'closed');
  assert.equal(box.open, false);
});

test('should remember the box being opened or closed for the next rule', () => {
  const { root, box, storage } = load({ 'skillmart-metadata': 'closed' });
  box.open = true;
  box.listeners.toggle();
  assert.equal(storage.get('skillmart-metadata'), 'open');
  assert.equal(root.dataset.metadata, 'open');
  box.open = false;
  box.listeners.toggle();
  assert.equal(storage.get('skillmart-metadata'), 'closed');
});
