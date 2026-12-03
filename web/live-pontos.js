(() => {
  if (window.top !== window) return;
  const C = /*CFG*/{};
  if (!/(^|\.)(twitch\.tv|kick\.com)$/.test(location.hostname)) return;
  const CUSTO = { twitch: { xp: 300, captura: 500, shiny: 1000 }, kick: { xp: 200, captura: 500, shiny: 1000 } }[C.site]?.[C.rec] || 0;
  const ALVO = { xp: /15\s*%\s*(de\s*)?xp\b/i, captura: /15\s*%.*captur/i, shiny: /15\s*%.*(secret\s*lure|shiny)/i }[C.rec];
  const PACOTE = /\b(3|5|10)\s*h\b|pacote|pack/i;
  const espera = (ms) => new Promise((r) => setTimeout(r, ms));
  const visivel = (e) => !!(e && e.getClientRects().length);
  const etq = (t) => { const e = document.getElementById('pim-etq'); if (!e) return; e.dataset.base ??= e.textContent; e.textContent = e.dataset.base + (t ? ' · ' + t : ''); };
  // "1.234", "1,2 mil", "1.2K", "350" -> número
  const numero = (t) => {
    const m = String(t || '').replace(/\s+/g, ' ').match(/(\d+(?:[.,]\d+)*)\s*(mil|k|m)?\b/i);
    if (!m) return NaN;
    let n = m[1];
    if (m[2]) n = Number(n.replace(',', '.')) * (/m$/i.test(m[2]) && !/mil/i.test(m[2]) ? 1e6 : 1e3);
    else n = Number(n.replace(/[.,](?=\d{3}\b)/g, '').replace(',', '.'));
    return n;
  };
  const clicavel = (e) => e && (e.closest('button,[role="button"],a') || e);

  // ── baú de pontos (Twitch) ──
  let baus = 0;
  function bau() {
    if (C.site !== 'twitch') return false;
    const icone = document.querySelector('.claimable-bonus__icon');
    const bt = icone ? icone.closest('button') : [...document.querySelectorAll('button[aria-label]')].find((b) => /resgatar b[ôo]nus|claim bonus/i.test(b.getAttribute('aria-label')));
    if (bt && visivel(bt)) { bt.click(); baus++; etq('baú +50 (' + baus + ')'); return true; }
    return false;
  }
  setInterval(bau, 3000); // com o chat aberto, pega o baú na hora

  // Twitch: o chat fica recolhido (menos RAM); o saldo e o baú ficam nele, então o ciclo abre, faz e recolhe.
  // Se você mesmo abrir o chat, ele fica aberto.
  const alternarChat = () => document.querySelector('[data-a-target="right-column__toggle-collapse-btn"]');
  const chatAberto = () => !!document.querySelector('[data-test-selector="community-points-summary"]');
  let abertoPorMim = false;
  async function ciclo() {
    if (C.site !== 'twitch' || ocupado) return;
    if (!chatAberto()) { const t = alternarChat(); if (!t) return; t.click(); abertoPorMim = true; await espera(5000); }
    bau(); await espera(1500);
    proxima = 0; await resgatar();
    if (abertoPorMim && chatAberto()) { const t = alternarChat(); if (t) t.click(); }
    abertoPorMim = false;
  }
  setTimeout(() => { if (C.site === 'twitch' && chatAberto()) { const t = alternarChat(); if (t) t.click(); } }, 25000);
  setTimeout(ciclo, 60000);
  setInterval(ciclo, 4 * 60000);

  // ── saldo e botão dos pontos do canal ──
  function botaoPontos() {
    if (C.site === 'twitch') return document.querySelector('[data-test-selector="community-points-summary"] button');
    return [...document.querySelectorAll('button')].find((b) => /pontos|points/i.test((b.getAttribute('aria-label') || '') + ' ' + (b.title || '') + ' ' + (b.dataset.testid || '')) && /\d/.test(b.innerText || ''));
  }
  function saldo() {
    const b = botaoPontos();
    if (!b) return NaN;
    const base = C.site === 'twitch' ? document.querySelector('[data-test-selector="community-points-summary"]') : b;
    return numero((base.innerText || '').split('\n').find((l) => /\d/.test(l)));
  }

  // ── resgate da recompensa do PokeIdle ──
  let ocupado = false, proxima = Date.now() + 20000, resgates = 0;
  async function resgatar() {
    if (!ALVO || !CUSTO || ocupado || Date.now() < proxima) return;
    const s = saldo();
    if (!(s >= CUSTO)) return;
    ocupado = true;
    try {
      const b = botaoPontos(); if (!b) return;
      b.click(); await espera(1800);
      // o item da recompensa de 1 hora (não os pacotes de 3h/5h/10h)
      const itens = [...document.querySelectorAll('button,[role="button"],li,div')].filter((e) => visivel(e) && ALVO.test(e.innerText || '') && (e.innerText || '').length < 160 && !PACOTE.test(e.innerText || ''));
      itens.sort((a, z) => (a.innerText.length - z.innerText.length));
      const item = itens.find((e) => (e.innerText || '').includes(String(CUSTO))) || itens[0];
      if (!item) { etq('recompensa do PokeIdle não achada'); proxima = Date.now() + 10 * 60000; document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); return; }
      clicavel(item).click(); await espera(1500);
      const conf = [...document.querySelectorAll('button')].filter((x) => visivel(x) && /^\s*(resgatar|redeem|confirmar|confirm)\b/i.test(x.innerText || '')).pop();
      if (conf) { conf.click(); await espera(2500); }
      resgates++;
      etq('resgatou ' + { xp: '+15% XP', captura: '+15% Captura', shiny: '+15% Secret Lure' }[C.rec] + ' (' + resgates + ')');
      proxima = Date.now() + 15000;
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      if (visivel(botaoPontos())) { const aberto = document.querySelector('[data-test-selector="community-points-summary"] [aria-expanded="true"]'); if (aberto) aberto.click(); }
    } catch (e) {
      proxima = Date.now() + 5 * 60000;
    } finally { ocupado = false; }
  }
  if (C.rec !== 'nao' && C.site !== 'twitch') setInterval(resgatar, 15000);
  if (C.rec !== 'nao' && C.site === 'twitch') setInterval(() => { if (chatAberto() && !abertoPorMim) resgatar(); }, 15000);

  // Twitch só com áudio: se o saldo não subir em 40 min de live, volta para 160p (24 h) e recarrega
  if (C.site === 'twitch' && C.semVideo) {
    let maior = NaN, subiuEm = Date.now();
    setInterval(() => {
      const s = saldo();
      if (!Number.isFinite(s)) return;
      if (!(s <= maior)) { if (Number.isFinite(maior)) subiuEm = Date.now(); maior = s; }
      let q = ''; try { q = JSON.parse(localStorage.getItem('video-quality') || '{}').default; } catch {}
      if (q === 'audio_only' && Date.now() - subiuEm > 40 * 60000) {
        try { localStorage.setItem('pim-sv-off', String(Date.now())); localStorage.setItem('video-quality', JSON.stringify({ default: '160p30' })); } catch {}
        location.reload();
      }
    }, 60000);
  }

  // mostra o saldo na etiqueta do quadro
  setInterval(() => { const s = saldo(); if (Number.isFinite(s) && !ocupado) { const e = document.getElementById('pim-etq'); if (e) { e.dataset.base ??= e.textContent; e.title = 'pontos do canal: ' + s; } } }, 10000);

  // o vídeo tem que estar rodando para a Twitch dar pontos: se parar sozinho, volta a tocar
  setInterval(() => { for (const v of document.querySelectorAll('video')) if (v.paused && v.readyState >= 2) { const p = v.play(); if (p && p.catch) p.catch(() => {}); } }, 5000);
})();