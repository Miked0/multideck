package main

// Script dos quadros de live: coleta o baú de pontos da Twitch e resgata sozinho a recompensa do PokeIdle
// escolhida quando o saldo de pontos do canal dá. Tudo pela própria página do canal, como um clique seu.

import "encoding/json"

func scriptPontos(site, recompensa string, semVideo bool) string {
	if recompensa == "" {
		recompensa = "xp"
	}
	cfgJS, _ := json.Marshal(map[string]any{"site": site, "rec": recompensa, "semVideo": semVideo})
	return `(() => {
  if (window.top !== window) return;
  const C = ` + string(cfgJS) + `;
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
})();`
}

// Modo leve dos quadros de live: menos RAM e CPU sem perder os pontos (o vídeo continua rodando).
//   - Twitch: qualidade mínima (160p) gravada antes do player carregar (o chat é recolhido pelo ciclo de pontos);
//   - Kick: escolhe a menor qualidade no menu do player;
//   - nos dois: esconde as listas de canais recomendados (menos miniaturas carregadas).
func scriptLeve(semVideo bool) string {
	sv := "false"
	if semVideo {
		sv = "true"
	}
	return `(() => {
  if (window.top !== window) return;
  const h = location.hostname;
  const twitch = /(^|\.)twitch\.tv$/.test(h), kick = /(^|\.)kick\.com$/.test(h);
  if (!twitch && !kick) return;
  // "sem vídeo" (Twitch): só o áudio, que não decodifica nem desenha imagem. Se os pontos pararem de
  // subir assim, o script de pontos marca 'pim-sv-off' e a live volta para 160p por 24 h.
  const SEM_VIDEO = ` + sv + `;
  if (twitch) try {
    const off = Number(localStorage.getItem('pim-sv-off')) || 0;
    const audio = SEM_VIDEO && Date.now() - off > 24 * 3600000;
    localStorage.setItem('video-quality', JSON.stringify({ default: audio ? 'audio_only' : '160p30' }));
  } catch {}
  const css = document.createElement('style');
  css.textContent = twitch
    ? '[data-a-target="side-nav-bar"],[data-test-selector="side-nav"],.side-nav,.channel-root__info .tw-tower{display:none!important}'
    : '#sidebar-wrapper,[data-testid="sidebar"],aside nav{display:none!important}';
  const porCss = () => { const alvo = document.head || document.documentElement; if (alvo) alvo.appendChild(css); else setTimeout(porCss, 50); };
  porCss();
  const vezes = { qual: 0, tent: 0 };
  const passo = () => {
    // Kick: menor qualidade pelo menu do player
    if (kick && vezes.qual < 1) {
      const v = document.querySelector('video');
      if (v && v.readyState >= 2) {
        const menu = [...document.querySelectorAll('button[aria-label], button[title]')].find((b) => /qualidade|quality|configura|settings/i.test((b.getAttribute('aria-label') || '') + (b.title || '')));
        if (menu) {
          menu.click();
          setTimeout(() => {
            const opcoes = [...document.querySelectorAll('[role="menuitem"],[role="menuitemradio"],[role="option"],li,button')].filter((e) => /^\s*\d{3,4}p/.test(e.innerText || ''));
            opcoes.sort((a, z) => parseInt(a.innerText) - parseInt(z.innerText));
            if (opcoes[0]) { opcoes[0].click(); vezes.qual++; } else { menu.click(); vezes.qual = 3; }
          }, 600);
        }
      }
    }
    if (++vezes.tent < 20 && kick && vezes.qual < 1) setTimeout(passo, 3000);
  };
  setTimeout(passo, 4000);
})();`
}
