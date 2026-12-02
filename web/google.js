// SID Multideck — login com o Google dentro da conta.
// Roda só nas páginas de login do Google: se ele recusar o navegador ("este navegador ou app pode não ser
// seguro"), avisa o programa, que ajusta a identificação do navegador desta conta e volta para o jogo.
(() => {
  if (window.top !== window || location.hostname !== 'accounts.google.com') return;
  const avisar = () => { try { window.chrome?.webview?.postMessage(JSON.stringify({ tipo: 'googleRecusou' })); } catch { } };
  const recusado = () => /\/signin\/rejected|\/v3\/signin\/rejected|\/signin\/v2\/deniedsigninrejected/i.test(location.pathname)
    || /n[aã]o (é|seja) seguro|may not be secure|couldn.t sign you in|n[aã]o foi poss[ií]vel fazer login/i.test(document.body?.innerText || '');
  let feito = false;
  const checar = () => { if (!feito && recusado()) { feito = true; avisar(); } };
  addEventListener('DOMContentLoaded', checar);
  setTimeout(checar, 1500); setTimeout(checar, 4000);
})();
