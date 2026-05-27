(function () {
  'use strict';

  const gallery = document.getElementById('gallery');
  const lightbox = document.getElementById('lightbox');
  const lbImg = document.getElementById('lb-img');
  const lbCaption = document.getElementById('lb-caption');
  const lbClose = document.getElementById('lb-close');
  const lbPrev = document.getElementById('lb-prev');
  const lbNext = document.getElementById('lb-next');

  let current = 0;

  function render() {
    gallery.innerHTML = '';
    items.forEach(function (item, i) {
      const div = document.createElement('div');
      div.className = 'thumb';
      const img = document.createElement('img');
      img.src = '/photos/' + item.filename;
      img.alt = item.caption || item.filename;
      img.loading = 'lazy';
      div.appendChild(img);
      if (item.caption) {
        const cap = document.createElement('div');
        cap.className = 'caption-overlay';
        cap.textContent = item.caption;
        div.appendChild(cap);
      }
      div.addEventListener('click', function () { open(i); });
      gallery.appendChild(div);
    });
  }

  function open(i) {
    current = i;
    const item = items[i];
    lbImg.src = '/photos/' + item.filename;
    lbImg.alt = item.caption || '';
    lbCaption.textContent = item.caption || '';
    lightbox.classList.remove('hidden');
    document.body.style.overflow = 'hidden';
  }

  function close() {
    lightbox.classList.add('hidden');
    document.body.style.overflow = '';
  }

  function prev() { open((current - 1 + items.length) % items.length); }
  function next() { open((current + 1) % items.length); }

  lbClose.addEventListener('click', close);
  lbPrev.addEventListener('click', prev);
  lbNext.addEventListener('click', next);

  lightbox.addEventListener('click', function (e) {
    if (e.target === lightbox) close();
  });

  document.addEventListener('keydown', function (e) {
    if (lightbox.classList.contains('hidden')) return;
    if (e.key === 'Escape') close();
    if (e.key === 'ArrowLeft') prev();
    if (e.key === 'ArrowRight') next();
  });

  render();
})();
