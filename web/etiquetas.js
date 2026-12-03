// SID Multideck — etiquetas do Mercado (edição gratuita).
// Põe em cada anúncio de pokémon do Mercado da Comunidade o veredito do preço (EXCEPCIONAL, ÓTIMO, BOM,
// JUSTO ou CARO), comparando com as vendas parecidas da Tabela de preços do próprio jogo. O valor estimado,
// a faixa, os preços ao anunciar, os avisos e a compra automática são da edição Pro (web/radar.js).
(() => {
  if (window.top !== window || window.__pimEtiquetas || window.__pimMercadoPro || !/(^|\.)pokeidle\.io$/.test(location.hostname)) return;
  const bus = window.__pimBus;
  const N = window.__pimRadarNucleo;
  if (!bus || !N) return;
  const agora = () => Date.now();
  const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  const ler = (k, padrao) => { try { const v = JSON.parse(localStorage.getItem(k)); return v ?? padrao; } catch { return padrao; } };
  const gravar = (k, v) => { try { localStorage.setItem(k, JSON.stringify(v)); } catch { } };
  const PRO = 'Valor estimado, faixa de preço, preços ao anunciar, avisos e compra automática: SID Multideck Pro (botão 🛒 Mercado).';

  // catálogo e nota (módulos públicos do próprio jogo)
  const especies = new Map();
  let notaDe = null;
  let desvio = 0;
  (async () => {
    for (const arq of ['/assets/creatures.json', '/assets/creatures-novos.json', '/assets/creatures-outland-novos.json', '/assets/creatures-formas.json']) {
      try { const j = await fetch(arq).then((r) => (r.ok ? r.json() : null)); for (const c of j?.creatures ?? []) if (c?.pokeId) especies.set(c.pokeId, c); } catch { }
    }
    try {
      const np = await import('/shared/nota-pokemon.mjs');
      notaDe = (f) => np.notaDePokemon(f, especies.get(Number(f.speciesId)) ?? null);
    } catch { notaDe = null; }
    rotular();
  })();
  const nomeEspecie = (id) => especies.get(Number(id))?.name ?? `#${id}`;

  // pedidos ao servidor: um de cada vez, com folga entre eles
  const fila = [];
  let pend = null, ultimo = 0;
  let seq = 800_000 + Math.floor(Math.random() * 90_000);
  setInterval(() => {
    if (pend && agora() - pend.em > 8000) { const p = pend; pend = null; try { p.cb(null); } catch { } }
    if (pend || !fila.length || agora() - ultimo < 1500 || !bus.conectado()) return;
    pend = fila.shift();
    pend.em = ultimo = agora();
    if (!bus.send(pend.msg)) { const p = pend; pend = null; try { p.cb(null); } catch { } }
  }, 250);

  // vendas parecidas da Tabela de preços (uma página, guardada 20 min)
  const VALIDADE = 20 * 60_000;
  const cache = new Map();
  function vendasDe(sp, sh, moeda, cb) {
    const k = `${sp}:${sh ? 1 : 0}:${moeda}`;
    let c = cache.get(k);
    if (!c) {
      const salvo = ler(`pim-et-v:${k}`, null);
      if (salvo && agora() - salvo.em < VALIDADE) cache.set(k, c = { em: salvo.em, vendas: salvo.vendas, esperando: [] });
    }
    if (c?.vendas && agora() - c.em < VALIDADE) return cb(c.vendas);
    if (c?.carregando) return c.esperando.push(cb);
    cache.set(k, c = { em: 0, vendas: null, carregando: true, esperando: [cb] });
    if (cache.size > 200) for (const [kk, cc] of cache) { if (cache.size <= 160) break; if (!cc.carregando) cache.delete(kk); }
    const s = ++seq;
    const msg = { t: 'market.historicoGlobal', pagina: 0, seq: s, tipo: 'pokemon', moeda, busca: nomeEspecie(sp) };
    if (sh) msg.soShiny = 1;
    fila.push({ msg, casa: (m) => m.aba === 'historicoGlobal' && m.seq === s, cb: (m) => {
      const vendas = [];
      for (const l of m?.linhas ?? []) if (Number(l?.ficha?.speciesId) === sp) { const v = N.reduzirVenda(l, notaDe); if (v) vendas.push(v); }
      c.carregando = false;
      if (m) { c.vendas = vendas; c.em = agora(); gravar(`pim-et-v:${k}`, { em: c.em, vendas }); } else c.em = agora() - VALIDADE + 60_000;
      for (const f of c.esperando.splice(0)) { try { f(c.vendas ?? []); } catch { } }
    } });
  }

  const aval = new Map();
  function avaliar(a) {
    if (!a || a.tipo !== 'pokemon' || !a.ficha || a.ficha.leilao === true) return;
    const p = N.perfil(a.ficha, notaDe);
    if (!p || aval.get(a.id)?.preco === a.preco) return;
    vendasDe(p.sp, p.sh, a.moeda, (vendas) => {
      const r = N.avaliar(p, Number(a.preco), a.moeda, vendas, agora() - desvio);
      aval.delete(a.id);
      aval.set(a.id, { preco: a.preco, veredito: r.veredito, n: r.n });
      if (aval.size > 600) for (const kk of aval.keys()) { if (aval.size <= 480) break; aval.delete(kk); }
      rotular();
    });
  }

  let grade = [];
  bus.on((m) => {
    if (m.t === '__novoSocket') { pend = null; return; }
    if ((m.t === 'welcome' || m.t === 'estado') && m.estado?.servidorAgora) desvio = agora() - Number(m.estado.servidorAgora);
    if (m.t !== 'market') return;
    if (pend && pend.casa(m)) { const p = pend; pend = null; try { p.cb(m); } catch { } }
    if (Array.isArray(m.linhas) && ['vitrine', 'favoritos'].includes(m.aba)) {
      grade = m.linhas.filter((a) => a?.tipo !== 'diamante');
      for (const a of grade) if (a?.tipo === 'pokemon') avaliar(a);
      rotular();
    }
  });

  const CSS = `.pim-et{display:inline-flex;align-items:center;gap:4px;margin:3px 0 2px;padding:1px 7px;border-radius:999px;font:800 10px/1.6 system-ui,sans-serif;letter-spacing:.3px;white-space:nowrap;cursor:help}
  .pim-et.v-excepcional{background:#ffd34d;color:#3b2400}.pim-et.v-otimo{background:#2fbf6b;color:#062814}.pim-et.v-bom{background:#1f7a45;color:#d7ffe6}
  .pim-et.v-justo{background:#3a3550;color:#d9d4ef}.pim-et.v-caro{background:#7a2a36;color:#ffd9de}.pim-et.v-poucas,.pim-et.v-carregando{background:#2a2438;color:#9f97b8}`;
  function selo(it) {
    if (!it) return `<span class="pim-et v-carregando" title="${esc(PRO)}">…</span>`;
    const nome = it.veredito === 'poucas' ? 'POUCAS VENDAS' : N.nomeDoVeredito(it.veredito);
    return `<span class="pim-et v-${it.veredito}" title="${esc(`Comparado com ${it.n} venda(s) parecida(s) dos últimos 30 dias. ${PRO}`)}">${esc(nome)}</span>`;
  }

  let agendado = false;
  function rotular() {
    if (agendado) return;
    agendado = true;
    setTimeout(() => { agendado = false; try { rotularAgora(); } catch { } }, 250);
  }
  function rotularAgora() {
    const lista = document.getElementById('cm-lista');
    if (!lista) return;
    if (!document.getElementById('pim-et-css') && document.head) {
      const s = document.createElement('style'); s.id = 'pim-et-css'; s.textContent = CSS; document.head.appendChild(s);
    }
    const cards = [...lista.querySelectorAll('.cm-card.poke')];
    const pokes = grade.filter((a) => a?.tipo === 'pokemon' && a.ficha);
    if (!cards.length || cards.length !== pokes.length) return;
    cards.forEach((card, k) => {
      const a = pokes[k];
      const nv = card.querySelector('.cm-sub')?.textContent?.replace(/\D/g, '');
      if (nv && Number(nv) !== Number(a.ficha.level)) return;
      const it = aval.get(a.id);
      const marca = `${a.id}:${it?.veredito ?? '-'}`;
      if (card.dataset.pimEt === marca) return;
      card.dataset.pimEt = marca;
      card.querySelector('.pim-et')?.remove();
      (card.querySelector('.cm-info') ?? card).insertAdjacentHTML('afterbegin', selo(it));
    });
  }
  const observar = () => {
    if (!document.body) { setTimeout(observar, 100); return; }
    new MutationObserver(() => rotular()).observe(document.body, { childList: true, subtree: true });
  };
  observar();

  Object.defineProperty(window, '__pimEtiquetas', { value: Object.freeze({ _avaliacao: (id) => aval.get(id) ?? null }) });
})();
