/** @fileoverview Closes the page's menus, each a <details data-menu>, as a menu should: when a click or focus leaves
 * it, and on Escape, which returns focus to its button. Without JavaScript, each still opens and closes with its
 * button. Also focuses the header's search field when / is pressed while nothing else has focus, and gives the
 * control a page focused after a click, marked data-autofocused, the keyboard's focus ring once the visitor presses a
 * key or focus leaves it. On a phone, where a page's tab bar, marked data-tabs, scrolls sideways, it scrolls the
 * current tab into view as the page loads, and opens the disclosure, such as an FAQ question, that the address names.
 * An overview page's gallery, marked data-gallery, gets previous and next buttons that step through its slides. */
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
  // Without JavaScript, a gallery's row still scrolls and snaps to each slide; its buttons stay hidden.
  document.addEventListener('DOMContentLoaded', () => {
    document.querySelectorAll('[data-gallery]').forEach((gallery) => {
      const track = gallery.querySelector('[data-gallery-track]');
      const controls = gallery.querySelector('[data-gallery-controls]');
      if (!track || !controls) return;
      const slides = [...track.children];
      const position = gallery.querySelector('[data-gallery-position]');
      // The slide whose offset is nearest the scroll position, counting the gaps between slides as show does.
      const current = () => {
        const left = track.scrollLeft + track.offsetLeft;
        let nearest = 0;
        slides.forEach((slide, i) => {
          if (Math.abs(slide.offsetLeft - left) < Math.abs(slides[nearest].offsetLeft - left)) nearest = i;
        });
        return nearest;
      };
      const show = (i) => track.scrollTo({ left: slides[Math.max(0, Math.min(slides.length - 1, i))].offsetLeft - track.offsetLeft });
      const update = () => { position.textContent = `${current() + 1} / ${slides.length}`; };
      gallery.querySelector('[data-gallery-previous]').addEventListener('click', () => show(current() - 1));
      gallery.querySelector('[data-gallery-next]').addEventListener('click', () => show(current() + 1));
      track.addEventListener('scroll', update, { passive: true });
      controls.classList.remove('hidden');
      controls.classList.add('flex');
    });
  });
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
