(() => {
  if (window.top !== window) return;
  const post = window.chrome && window.chrome.webview
    ? t => window.chrome.webview.postMessage(t)
    : t => window.webkit.messageHandlers.ig.postMessage(t);
  const send = t => {
    try { if (t && /image_versions2|display_url/.test(t)) post(t); } catch (e) {}
  };
  const open = XMLHttpRequest.prototype.open;
  XMLHttpRequest.prototype.open = function () {
    this.addEventListener('load', () => { try { send(this.responseText); } catch (e) {} });
    return open.apply(this, arguments);
  };
  const origFetch = window.fetch;
  window.fetch = async function (...args) {
    const r = await origFetch.apply(this, args);
    r.clone().text().then(send).catch(() => {});
    return r;
  };
  document.addEventListener('DOMContentLoaded', () =>
    document.querySelectorAll('script').forEach(s => send(s.textContent)));
  if (location.pathname.includes('/embed/')) {
    setInterval(() => {
      const img = document.querySelector('img.EmbeddedMediaImage');
      if (img && img.src.startsWith('https://')) post(JSON.stringify({ embedImage: img.src }));
    }, 500);
  }
})();
