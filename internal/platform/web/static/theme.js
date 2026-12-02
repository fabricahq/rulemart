/** @fileoverview Applies the visitor's color theme before the page paints, and runs the footer's theme menu, the
 * Fabrica website's: a button showing the current choice, and a menu of light, dark, and system. The choice stays
 * in this browser only. System leaves the page to the prefers-color-scheme rules in the stylesheet. menus.js closes
 * the menu when focus or a click leaves it.
 *
 * It also remembers whether the visitor left a rule's or skill's metadata box open or closed, in localStorage's
 * skillmart-metadata, and applies that to the next one they read before the page paints, as the page's
 * data-metadata, which the stylesheet follows until the box itself opens or closes to match. */
(() => {
  const key = 'skillmart-theme';
  /** Return light, dark, or system; treat an absent or unrecognized value as system. */
  const normalize = (value) => (['light', 'dark', 'system'].includes(value) ? value : 'system');
  let preference = 'system';
  try {
    preference = normalize(localStorage.getItem(key));
  } catch {
    /* Storage may be blocked: follow the system. */
  }
  /** Apply the preference to the page, and to the menu once it exists, without saving it. */
  function apply() {
    if (preference === 'system') document.documentElement.removeAttribute('data-theme');
    else document.documentElement.dataset.theme = preference;
    const control = document.querySelector('#theme-control');
    if (!control) return;
    const label = `Color theme: ${preference[0].toUpperCase()}${preference.slice(1)}`;
    const trigger = control.querySelector('summary');
    trigger.setAttribute('aria-label', label);
    trigger.title = label;
    control.querySelectorAll('[data-theme-icon]').forEach((icon) => {
      icon.hidden = icon.dataset.themeIcon !== preference;
    });
    control.querySelectorAll('[data-theme-choice]').forEach((button) => {
      button.setAttribute('aria-pressed', String(button.dataset.themeChoice === preference));
    });
  }
  apply();
  window.addEventListener('storage', (event) => {
    if (event.key === key || event.key === null) {
      preference = normalize(event.newValue);
      apply();
    }
  });
  const metaKey = 'skillmart-metadata';
  try {
    if (localStorage.getItem(metaKey) === 'closed') document.documentElement.dataset.metadata = 'closed';
  } catch {
    /* Storage may be blocked: the box opens. */
  }
  document.addEventListener('DOMContentLoaded', () => {
    document.querySelectorAll('[data-metadata]').forEach((box) => {
      box.open = document.documentElement.dataset.metadata !== 'closed';
      box.addEventListener('toggle', () => {
        const state = box.open ? 'open' : 'closed';
        document.documentElement.dataset.metadata = state;
        try {
          localStorage.setItem(metaKey, state);
        } catch {
          /* Storage may be blocked: keep the choice for this page. */
        }
      });
    });
  });
  document.addEventListener('DOMContentLoaded', () => {
    const control = document.querySelector('#theme-control');
    if (!control) return;
    apply();
    const trigger = control.querySelector('summary');
    control.hidden = false;
    control.querySelectorAll('[data-theme-choice]').forEach((button) => {
      button.addEventListener('click', () => {
        preference = normalize(button.dataset.themeChoice);
        try {
          localStorage.setItem(key, preference);
        } catch {
          /* Storage may be blocked: keep the choice for this page. */
        }
        apply();
        control.open = false;
        trigger.focus();
      });
    });
  });
})();
