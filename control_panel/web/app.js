const POLL_MS = 750;
const MAX_TITLE_LENGTH = 20; // truncate long titles in the "Now" display

let songs = [];
let lastScrolledSelectedId = null; // only auto-scroll when the selection actually changes, not on every poll
let state = {
  hasSelection: false, channel: { name: '' }
};
let configuration = {};

let defaultSongId = 0;
let logoId = 0;

const el = {
  list: document.getElementById('song-list'),
  upNext: document.getElementById('up-next'),
  stopBtn: document.getElementById('stop-btn'),
  candidBtn: document.getElementById('candid-btn'),
  candidInput: document.getElementById('candid-input'),
  menuBtn: document.getElementById('menu-btn'),
  menuModal: document.getElementById('menu-modal'),
  menuCloseBtn: document.getElementById('menu-close-btn'),
  error: document.getElementById('error'),
};

async function api(method, path, body) {
  const res = await fetch(path, {
    method,
    headers: body ? { 'Content-Type': 'application/json' } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `${method} ${path} failed (${res.status})`);
  return data;
}

function showError(message) {
  el.error.textContent = message || '';
}

function renderList() {
  el.list.innerHTML = '';
  let i = 0;
  for (const song of songs) {
    const li = document.createElement('li');
    li.tabIndex = i; // make the whole row focusable for keyboard navigation
    i++;

    const title = document.createElement('div');
    title.className = 'song-title';
  
    title.textContent = song.title;

    li.appendChild(title);

    li.dataset.id = song.name;

    const controls = document.createElement('div');
    controls.className = 'controls';

    const selButton = document.createElement('button');
    const queueButton = document.createElement('button');
    selButton.className = 'select-btn';
    queueButton.className = 'queue-btn';
    selButton.textContent = 'Select';
    queueButton.textContent = 'Queue';

    selButton.addEventListener('click', (e) => {
      e.stopPropagation();
      selectSong(song.name);
    });
    queueButton.addEventListener('click', (e) => {
      e.stopPropagation();
      queueSong(song.name);
    });
    controls.appendChild(selButton);
    controls.appendChild(queueButton);
    li.appendChild(controls);
    el.list.appendChild(li);
  }
}

function renderState() {
  showError(state.error);
  for (const li of el.list.children) {
    const name = li.dataset.id;
    li.classList.toggle('selected', name === state?.channel?.name);
    li.classList.toggle('queued', name === state?.queued?.name);

    const selectBtn = li.getElementsByClassName('select-btn')[0];
    selectBtn.className = (li.dataset.id === state?.channel?.name) ? 'select-btn selected-btn' : 'select-btn';

    // disable if self or no stop in current selection
    const canQueue = state?.channel?.name && hasStop(state?.channel?.name) && li.dataset.id !== state?.channel?.name;
    const queueBtn = li.getElementsByClassName('queue-btn')[0];
    queueBtn.disabled = !canQueue;
    queueBtn.className = (li.dataset.id === state?.queued?.name) ? 'queue-btn queued-btn' : 'queue-btn';
    queueBtn.classList.toggle('disabled', !canQueue);
  }
}

function hasStop(songName) {
  const song = songs.find(s => s.name === songName);
  return song?.data?.includes('stop') || false;
}

async function selectSong(name) {
  try {
    state = await api('POST', '/api/select', { name });
    renderState();
  } catch (err) {
    showError(err.message);
  }
}

async function queueSong(name) {
  try {
    state = await api('POST', '/api/queue', { name });
    renderState();
  } catch (err) {
    showError(err.message);
  }
}

async function refreshState() {
  try {
    state = await api('GET', '/api/state');
    renderState();
  } catch (err) {
    showError(err.message);
  }
}

function getCategoryIds() {
  if (!songs) return;
  songs.forEach((datum) => {
    switch (datum.category) {
      case 'logo':
        logoId = datum.id;
        break;
      case 'default':
        defaultId = datum.id;
        break;
    }
  })
}


// CANDID_MAX_DIMENSION/CANDID_JPEG_QUALITY: the venue display (a Chromium
// kiosk browser) can't render HEIC in an <img> tag at all, so every
// upload gets re-encoded to JPEG client-side first — Safari, running on
// whatever phone is actually doing the upload, can decode HEIC into a
// canvas even though Chromium can't display it directly. The same step
// also caps resolution: there's no reason to ship a full-resolution
// phone photo when nothing downstream can show more than a fraction of
// that detail on a TV-sized screen.
const CANDID_MAX_DIMENSION = 1920;
const CANDID_JPEG_QUALITY = 0.85;

function resizeToJPEG(file) {
  return new Promise((resolve, reject) => {
    const img = new Image();
    const url = URL.createObjectURL(file);
    img.onload = () => {
      URL.revokeObjectURL(url);
      let { width, height } = img;
      const longEdge = Math.max(width, height);
      if (longEdge > CANDID_MAX_DIMENSION) {
        const scale = CANDID_MAX_DIMENSION / longEdge;
        width = Math.round(width * scale);
        height = Math.round(height * scale);
      }
      const canvas = document.createElement('canvas');
      canvas.width = width;
      canvas.height = height;
      canvas.getContext('2d').drawImage(img, 0, 0, width, height);
      canvas.toBlob((blob) => {
        if (blob) resolve(blob);
        else reject(new Error(`could not process ${file.name}`));
      }, 'image/jpeg', CANDID_JPEG_QUALITY);
    };
    img.onerror = () => {
      URL.revokeObjectURL(url);
      reject(new Error(`could not load ${file.name}`));
    };
    img.src = url;
  });
}

el.menuBtn.addEventListener('click', () => el.menuModal.showModal());
el.menuCloseBtn.addEventListener('click', () => el.menuModal.close());

el.candidBtn.addEventListener('click', () => el.candidInput.click());

el.stopBtn.addEventListener('click', async() => {
  try {
    await api("DELETE", "/api/shutdown", null)
  } catch (err) {
    showError(err.message)
  }
})

el.candidInput.addEventListener('change', async () => {
  const files = Array.from(el.candidInput.files || []);
  el.candidInput.value = ''; // allow re-selecting the same file(s) next time
  if (files.length === 0) return;

  try {
    const jpegs = await Promise.all(files.map(resizeToJPEG));
    const formData = new FormData();
    jpegs.forEach((blob, i) => formData.append('photos', blob, `candid-${Date.now()}-${i}.jpg`));

    // Not using the shared api() helper — it always JSON-encodes the
    // body, but a file upload needs a multipart FormData body instead
    // (the browser sets the boundary itself; no Content-Type override).
    const res = await fetch('/api/candid/upload', { method: 'POST', body: formData });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || `upload failed (${res.status})`);
    showError(data.saved ? '' : 'No photos were saved');
    if (data.saved) el.menuModal.close();
  } catch (err) {
    showError(err.message);
  }
});


(async function init() {
  try {
    [songs, state] = await Promise.all([
      api('GET', '/api/data'),
      api('GET', '/api/state')
    ]);
    renderList();
    renderState();
    getCategoryIds();
    // Some iOS/WebKit builds don't reliably deliver hardware-keyboard
    // keydown events to the page at all unless *something* is focused —
    // desktop browsers fire the document-level listener below regardless.
    // Focusing the first row on load, rather than waiting for a keypress to
    // focus something reactively, is a minimal test of that theory without
    // changing how navigation itself works.
    el.list.firstElementChild?.focus();
  } catch (err) {
    showError(err.message);
  }
  setInterval(refreshState, POLL_MS);
})();
