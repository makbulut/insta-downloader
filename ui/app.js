'use strict';
const TEXTS = {
  en: {
    preview: 'Preview', save: 'Download', all: 'Select all', play: 'Play', pick: 'Select',
    hello: 'Paste a post or reel URL and click Preview.',
    opening: 'Opening post…', saving: w => `Downloading ${w}…`,
    images: n => `${n} image${n === 1 ? '' : 's'}`, videos: n => `${n} video${n === 1 ? '' : 's'}`, and: ' and ',
    ready: w => `${w} ready to download.`, saved: (w, dir) => `Saved ${w} to ${dir}`,
    missing: n => ` ${n} video(s) not available.`,
    incomplete: ' Only the first picture or video cover was available.',
    badurl: "That isn't an Instagram post URL.",
    notfound: "Couldn't find anything. The post may be private or deleted, or Instagram is limiting requests; try again later.",
    novideo: "Instagram didn't provide this video.",
    failed: "Couldn't load the post: ", savefailed: 'Download failed: ',
  },
  tr: {
    preview: 'Önizle', save: 'İndir', all: 'Tümünü seç', play: 'Oynat', pick: 'Seç',
    hello: 'Gönderi veya reel linkini yapıştırıp Önizle’ye bas.',
    opening: 'Gönderi açılıyor…', saving: w => `${w} indiriliyor…`,
    images: n => `${n} resim`, videos: n => `${n} video`, and: ' ve ',
    ready: w => `${w} indirilmeye hazır.`, saved: (w, dir) => `${w} kaydedildi: ${dir}`,
    missing: n => ` ${n} video alınamadı.`,
    incomplete: ' Yalnızca ilk resim veya video kapağı alınabildi.',
    badurl: 'Bu bir Instagram gönderi linki değil.',
    notfound: 'Bir şey bulunamadı. Gönderi gizli veya silinmiş olabilir ya da Instagram istekleri sınırlıyor; sonra tekrar dene.',
    novideo: 'Instagram bu videoyu vermedi.',
    failed: 'Gönderi yüklenemedi: ', savefailed: 'İndirilemedi: ',
  },
};
const lang = navigator.language.toLowerCase().startsWith('tr') ? 'tr' : 'en';
const T = TEXTS[lang];
const $ = id => document.getElementById(id);
let post = 0, items = [], playing = null, busy = false;

function setStatus(text) { $('status').textContent = text; }

function setBusy(on, text) {
  busy = on;
  $('spinner').hidden = !on;
  $('gallery').inert = on;
  for (const id of ['url', 'preview', 'all']) $(id).disabled = on;
  setStatus(text);
  refresh();
}

const picked = () => items.filter(i => !i.box || i.box.checked);

function describe(list) {
  const videos = list.filter(i => i.video).length, images = list.length - videos;
  return [images && T.images(images), videos && T.videos(videos)].filter(Boolean).join(T.and);
}

function refresh() {
  const n = picked().length, many = items.length > 1;
  $('save').disabled = busy || !n;
  $('save').textContent = many ? `${T.save} (${n})` : T.save;
  $('allLabel').hidden = !many;
  $('all').checked = many && n === items.length;
  for (const i of items) i.tile.classList.toggle('off', !!i.box && !i.box.checked);
}

function clear() {
  stopVideo();
  items = [];
  $('gallery').replaceChildren();
  refresh();
}

function stopVideo() {
  if (!playing) return;
  playing.player.removeAttribute('src');
  playing.player.load();
  playing.player.replaceWith(playing.img, playing.button);
  playing = null;
}

function playVideo(item) {
  stopVideo();
  const player = document.createElement('video');
  player.controls = player.playsInline = true;
  // Keep the cover's size, so that the gallery doesn't jump.
  player.style.width = item.img.clientWidth + 'px';
  player.style.height = item.img.clientHeight + 'px';
  player.src = item.video;
  player.addEventListener('click', e => e.stopPropagation());
  item.player = player;
  item.button.remove();
  item.img.replaceWith(player);
  playing = item;
  player.play().catch(() => {});
}

function addItem(info, many) {
  const tile = document.createElement('div');
  tile.className = 'tile';
  const img = document.createElement('img');
  img.src = info.picture;
  img.alt = '';
  tile.append(img);
  const item = { ...info, tile, img, index: items.length };
  if (info.video) {
    const button = document.createElement('button');
    button.className = 'play';
    button.ariaLabel = button.title = T.play;
    button.addEventListener('click', e => { e.stopPropagation(); playVideo(item); });
    item.button = button;
    tile.append(button);
  }
  if (many) {
    const label = document.createElement('label');
    label.className = 'check';
    const box = document.createElement('input');
    box.type = 'checkbox';
    box.checked = true;
    box.ariaLabel = `${T.pick} ${items.length + 1}`;
    box.addEventListener('change', refresh);
    label.append(box);
    label.addEventListener('click', e => e.stopPropagation());
    item.box = box;
    tile.classList.add('pick');
    tile.addEventListener('click', () => { box.checked = !box.checked; refresh(); });
    tile.append(label);
  }
  items.push(item);
  $('gallery').append(tile);
}

async function api(name, body) {
  const r = await fetch('api/' + name, { method: 'POST', body: JSON.stringify(body) });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

$('form').addEventListener('submit', async e => {
  e.preventDefault();
  if (busy) return;
  clear();
  setBusy(true, T.opening);
  try {
    const r = await api('preview', { url: $('url').value });
    if (r.error) return setBusy(false, T[r.error] + (r.detail || ''));
    post = r.post;
    $('gallery').className = r.items.length > 1 ? '' : 'single';
    for (const info of r.items) addItem(info, r.items.length > 1);
    setBusy(false, T.ready(describe(items)) + (r.missing ? T.missing(r.missing) : '') + (r.complete ? '' : T.incomplete));
    $('save').focus();
  } catch (err) {
    setBusy(false, T.failed + err.message);
  }
});

$('url').addEventListener('input', clear);
$('all').addEventListener('change', e => {
  for (const i of items) i.box.checked = e.target.checked;
  refresh();
});
$('save').addEventListener('click', async () => {
  const list = picked();
  setBusy(true, T.saving(describe(list)));
  try {
    const r = await api('save', { post, items: list.map(i => i.index) });
    setBusy(false, r.error ? T.savefailed + r.error : T.saved(describe(list), r.folder));
  } catch (err) {
    setBusy(false, T.savefailed + err.message);
  }
});

document.documentElement.lang = lang;
$('preview').textContent = T.preview;
$('allText').textContent = T.all;
setStatus(T.hello);
refresh();
