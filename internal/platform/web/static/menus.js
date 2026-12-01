/** @fileoverview Closes the page's menus, each a <details data-menu>, as a menu should: when a click or focus leaves
 * it, and on Escape, which returns focus to its button. Without JavaScript, each still opens and closes with its
 * button. Also focuses the header's search field when / is pressed while nothing else has focus, and gives the
 * control a page focused after a click, marked data-autofocused, the keyboard's focus ring once the visitor presses a
 * key or focus leaves it. On a phone, where a page's tab bar, marked data-tabs, scrolls sideways, it scrolls the
 * current tab into view as the page loads, and opens the disclosure, such as an FAQ question, that the address names. */
(() => {
  const openNamed = () => {
    const id = decodeURIComponent(location.hash.slice(1));
    const target = id && document.getElementById(id);
    if (target && target.tagName === 'DETAILS') target.open = true;
  };
  document.addEventListener('DOMContentLoaded', openNamed);
  // A rule's table of contents marks the last section whose heading has scrolled past the top of the view.
  document.addEventListener('DOMContentLoaded', () => {
    const links = [...document.querySelectorAll('[data-outline] a[href^="#"]')];
    const headings = links.map((a) => document.getElementById(decodeURIComponent(a.hash.slice(1)))).filter(Boolean);
    if (!headings.length) return;
    const mark = () => {
      let current = 0;
      headings.forEach((h, i) => { if (h.getBoundingClientRect().top < 120) current = i; });
      links.forEach((a, i) => a.toggleAttribute('data-current', i === current));
    };
    mark();
    document.addEventListener('scroll', mark, { passive: true });
  });
  window.addEventListener('hashchange', openNamed);
  // Once the page's scripts have run, since one of them, filters.js, may focus a control too.
  document.addEventListener('DOMContentLoaded', () => {
    const autofocused = document.querySelector('[data-autofocused]');
    if (!autofocused) return;
    const settle = (event) => {
      if (event.type === 'keydown' && (event.ctrlKey || event.metaKey || event.altKey)) return;
      autofocused.removeAttribute('data-autofocused');
      document.removeEventListener('keydown', settle, true);
      autofocused.removeEventListener('blur', settle);
    };
    document.addEventListener('keydown', settle, true);
    autofocused.addEventListener('blur', settle);
  });
  document.addEventListener('keydown', (event) => {
    if (event.key !== '/' || event.ctrlKey || event.metaKey || event.altKey) return;
    if (document.activeElement && document.activeElement !== document.body) return;
    const search = document.querySelector('#header-search');
    if (!search || !search.offsetParent) return;
    event.preventDefault();
    search.focus();
  });
  // Only sideways, by the bar's own scroll position, so a page the browser restores partway down stays there.
  document.addEventListener('DOMContentLoaded', () => {
    document.querySelectorAll('[data-tabs] [aria-current="page"]').forEach((current) => {
      const bar = current.closest('[data-tabs]');
      if (bar.scrollWidth <= bar.clientWidth) return;
      const style = getComputedStyle(bar);
      const edges = bar.getBoundingClientRect();
      const left = edges.left + parseFloat(style.paddingLeft);
      const right = edges.right - parseFloat(style.paddingRight);
      const tab = current.getBoundingClientRect();
      if (tab.right > right) bar.scrollLeft += tab.right - right;
      else if (tab.left < left) bar.scrollLeft -= left - tab.left;
    });
  });
  document.addEventListener('DOMContentLoaded', () => {
    document.querySelectorAll('details[data-menu]').forEach((menu) => {
      const trigger = menu.querySelector('summary');
      document.addEventListener('click', (event) => {
        if (!menu.contains(event.target)) menu.open = false;
      });
      document.addEventListener('keydown', (event) => {
        if (event.key === 'Escape' && menu.open) {
          event.preventDefault();
          menu.open = false;
          trigger.focus();
        }
      });
      menu.addEventListener('focusout', (event) => {
        if (event.relatedTarget && !menu.contains(event.relatedTarget)) menu.open = false;
      });
    });
  });
})();
