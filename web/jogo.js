// SID Multideck — o que o programa faz dentro de cada conta:
// menos animações, silenciar, ULTRA, relatório para a barra, eco de cliques e recompra.
//
// A recompra e as técnicas de "menos animações" e eco foram adaptadas do PokeIdle Deck
// (https://github.com/darlanhms/pokeidleDeck, licença MIT, Copyright (c) 2026 Darlan H.).
(() => {
  if (window.top !== window || window.__pim || !/(^|\.)pokeidle\.io$/.test(location.hostname)) return;
  const bus = window.__pimBus;
  const host = (obj) => { try { window.chrome.webview.postMessage(JSON.stringify(obj)); } catch { } };

  // ─────────────── Menos animações ───────────────
  // O jogo desliga as animações contínuas quando vê "reduzir movimento": ele lê pelo matchMedia e por
  // regras @media do CSS, então as duas coisas passam a responder conforme a chave do programa.
  const REDUZ = /prefers-reduced-motion\s*:\s*reduce/;
  const SEM_PREF = /prefers-reduced-motion\s*:\s*no-preference/;
  let reduzir = false;
  const textoOriginal = new WeakMap();
  const mmNativo = window.matchMedia.bind(window);
  window.matchMedia = function matchMedia(q) {
    const lista = mmNativo(q);
    const txt = String(q);
    const querReduz = REDUZ.test(txt);
    if (!querReduz && !SEM_PREF.test(txt)) return lista;
    return new Proxy(lista, {
      get(alvo, prop) {
        if (prop === 'matches') return querReduz ? reduzir || alvo.matches : !reduzir && alvo.matches;
        const v = Reflect.get(alvo, prop, alvo);
        return typeof v === 'function' ? v.bind(alvo) : v;
      },
    });
  };
  function reescrever(regras) {
    for (const r of regras) {
      if (typeof CSSMediaRule !== 'undefined' && r instanceof CSSMediaRule) {
        const txt = textoOriginal.has(r) ? textoOriginal.get(r) : r.media.mediaText;
        if (REDUZ.test(txt) || SEM_PREF.test(txt)) {
          textoOriginal.set(r, txt);
          const quero = reduzir ? (REDUZ.test(txt) ? 'all' : 'not all') : txt;
          if (r.media.mediaText !== quero) r.media.mediaText = quero;
        }
      }
      if (r.cssRules) reescrever(r.cssRules);
    }
  }
  function aplicarMovimento() {
    for (const f of document.styleSheets) { let r; try { r = f.cssRules; } catch { continue; } reescrever(r); }
  }
  document.addEventListener('load', (e) => {
    if (e.target instanceof HTMLLinkElement || e.target instanceof HTMLStyleElement) aplicarMovimento();
  }, true);
  document.addEventListener('DOMContentLoaded', aplicarMovimento);
  addEventListener('load', aplicarMovimento);

  // ─────────────── Zoom da página (− Zoom 100% + na barra) ───────────────
  let zoom = (() => { try { return Number(localStorage.getItem('pim-zoom')) || 100; } catch { return 100; } })();
  function aplicarZoom() {
    const el = document.documentElement;
    if (el) el.style.zoom = zoom === 100 ? '' : String(zoom / 100);
  }
  aplicarZoom();
  document.addEventListener('DOMContentLoaded', aplicarZoom);
  function setZoom(v) {
    const n = Math.round(Number(v));
    if (!(n >= 50 && n <= 200)) return zoom;
    zoom = n;
    try { localStorage.setItem('pim-zoom', String(n)); } catch { }
    aplicarZoom();
    return zoom;
  }

  // ─────────────── Silenciar ───────────────
  let mudo = false;
  const contextos = new Set();
  for (const nome of ['AudioContext', 'webkitAudioContext']) {
    const Nat = window[nome];
    if (typeof Nat !== 'function') continue;
    window[nome] = new Proxy(Nat, {
      construct(alvo, args, novo) {
        const ctx = Reflect.construct(alvo, args, novo);
        contextos.add(ctx);
        if (mudo) { try { ctx.suspend(); } catch { } }
        return ctx;
      },
    });
  }
  const playNativo = HTMLMediaElement.prototype.play;
  HTMLMediaElement.prototype.play = function play(...a) { if (mudo) this.muted = true; return playNativo.apply(this, a); };
  function aplicarMudo() {
    for (const ctx of contextos) { try { mudo ? ctx.suspend() : ctx.resume(); } catch { } }
    for (const el of document.querySelectorAll('audio, video')) el.muted = mudo;
  }

  // ─────────────── ULTRA (o "Modo ULTRA Economia" do próprio jogo) ───────────────
  const ultraLigado = () => document.documentElement.classList.contains('modo-ultra');
  function estadoUltra() {
    if (ultraLigado()) return 'ligado';
    if (localStorage.getItem('cfg-ultra') === '1') return 'escolhido';
    return document.querySelector('#app:not(.hidden)') ? 'normal' : 'fora';
  }
  function setUltra(on) {
    if (!on) { document.querySelector('#ultra-sair')?.click(); localStorage.setItem('cfg-ultra', '0'); return !ultraLigado(); }
    if (ultraLigado()) return true;
    const app = document.querySelector('#app');
    // fora do jogo (ou ainda carregando) fica só a escolha: o próprio jogo liga ao entrar
    if (!app || app.classList.contains('hidden') || localStorage.getItem('cfg-ultra') === '1') { localStorage.setItem('cfg-ultra', '1'); return true; }
    document.querySelector('#btn-config')?.click();
    document.querySelector('#cfg-ultra')?.click();
    return ultraLigado();
  }

  // ─────────────── Eco ───────────────
  // Cada clique de verdade vira uma mensagem para o programa, que repete o mesmo botão nas outras contas
  // (pelo caminho e pelo texto do botão, não pela posição). Os cliques repetidos não são "de verdade"
  // (isTrusted falso), então não voltam em eco. O que se digita nunca é repetido.
  const textoDe = (el) => String(el.getAttribute('aria-label') || el.getAttribute('title') || el.innerText || el.value || '')
    .trim().replace(/\s+/g, ' ').slice(0, 80);
  const CLICAVEL = 'button, a, input, select, textarea, label, summary, [role=button], [role=tab], [role=menuitem], [role=option], [onclick], [tabindex]';
  const caminhoDe = (el) => {
    const partes = [];
    for (; el && el !== document.body && el.parentElement; el = el.parentElement) {
      const iguais = [...el.parentElement.children].filter((c) => c.tagName === el.tagName);
      partes.unshift(el.tagName.toLowerCase() + (iguais.length > 1 ? `:nth-of-type(${iguais.indexOf(el) + 1})` : ''));
    }
    return partes.length ? 'body > ' + partes.join(' > ') : 'body';
  };
  addEventListener('click', (e) => {
    if (!e.isTrusted || !(e.target instanceof Element)) return;
    if (e.target.closest('#pim-rd-painel')) return; // o painel do Radar é nosso, não do jogo
    const el = e.target.closest(CLICAVEL) || e.target;
    const r = el.getBoundingClientRect();
    host({
      tipo: 'clique', caminho: caminhoDe(el), tag: el.tagName.toLowerCase(), texto: textoDe(el),
      fx: r.width ? (e.clientX - r.left) / r.width : 0.5, fy: r.height ? (e.clientY - r.top) / r.height : 0.5,
    });
  }, true);
  function repetirClique(m) {
    let el = null;
    try { el = document.querySelector(m.caminho); } catch { }
    if (el && textoDe(el) !== m.texto) el = null;
    if (!el && m.texto) {
      let iguais = [];
      try { iguais = [...document.querySelectorAll(m.tag)].filter((c) => textoDe(c) === m.texto); } catch { }
      if (iguais.length === 1) el = iguais[0];
    }
    if (!el) { host({ tipo: 'ecoFalhou', texto: m.texto }); return false; }
    const r = el.getBoundingClientRect();
    const base = { bubbles: true, cancelable: true, composed: true, view: window, button: 0, clientX: r.left + r.width * m.fx, clientY: r.top + r.height * m.fy };
    const ptr = { ...base, pointerId: 1, pointerType: 'mouse', isPrimary: true };
    el.dispatchEvent(new PointerEvent('pointerdown', { ...ptr, buttons: 1 }));
    el.dispatchEvent(new MouseEvent('mousedown', { ...base, buttons: 1 }));
    el.dispatchEvent(new PointerEvent('pointerup', ptr));
    el.dispatchEvent(new MouseEvent('mouseup', base));
    el.click();
    return true;
  }

  // ─────────────── Recompra ───────────────
  // Confere o estoque (a pokébola escolhida, os revives e as poções) e compra no Market do NPC o que ficou
  // abaixo do pedido, pelo mesmo pedido do botão Comprar do jogo (`shop.buy`). Uma compra a cada 4 s.
  const INTERVALO = 4000;
  const MAX_QTD = 9999;
  const ESPERA = 15000;
  const GOLDEN_POTION = 70070; // cura por % do HP: fica fora do custo-benefício
  const CHAVES = ['gold', 'balls', 'items', 'automation', 'activeId', 'nick', 'twitch', 'kick'];

  let conta = null;
  let hpMax = new Map();
  let catalogoBolas = [];
  let nossos = [];
  let espelho = null;
  let espelhoEm = 0;
  const pago = new Map();
  let cfg = null;
  const registro = [];
  const umaVez = new Set();
  let pendente = null;
  let proximaEm = 0;
  let pausaAte = 0;
  let falhas = 0;
  let filaEm = 0;
  const enchendo = { balls: false, revives: false, potions: false };

  const fmt = (n) => Math.round(n).toLocaleString('pt-BR');
  const anotar = (txt) => { registro.push(`${new Date().toLocaleTimeString('pt-BR').slice(0, 5)} ${txt}`); if (registro.length > 40) registro.shift(); };
  const anotarUmaVez = (k, txt) => { if (umaVez.has(k)) return; umaVez.add(k); anotar(txt); };

  if (bus) bus.on((m) => {
    if (m.t === '__novoSocket') { conta = null; pendente = null; }
    else if (m.t === 'welcome') {
      catalogoBolas = Array.isArray(m.catalogoBolas) ? m.catalogoBolas : [];
      nossos = Array.isArray(m.itensNossos) ? m.itensNossos : [];
      mesclar(m.estado, true);
      carregarEspelho();
    } else if (m.t === 'estado') mesclar(m.estado, false);
    else if (m.t === 'batalha') { for (const e of m.ev ?? []) if (e?.k === 'compra') comprou(e); }
    else if (m.t === 'erro') recusou(m);
  });

  function mesclar(est, cheio) {
    if (!est || typeof est !== 'object') return;
    if (cheio || est.cheio || !conta) { conta = {}; hpMax = new Map(); }
    for (const k of CHAVES) if (k in est) conta[k] = est[k];
    if (Array.isArray(est.pokemons)) hpMax = new Map(est.pokemons.map((p) => [p.id, p.maxHp]));
    for (const p of est.pkMud ?? []) hpMax.set(p.id, p.maxHp);
    for (const id of est.pkFora ?? []) hpMax.delete(id);
  }

  function carregarEspelho() {
    if (espelho || Date.now() < espelhoEm) return;
    espelhoEm = Date.now() + 30000;
    fetch('/assets/items.json', { cache: 'no-store' }).then((r) => r.json())
      .then((j) => { espelho = (j.items ?? []).filter((i) => i.category === 'heal' || i.category === 'revive'); })
      .catch(() => anotarUmaVez('itens', 'não consegui ler a lista de itens do jogo; tento de novo em 30 s'));
  }

  function loja(categoria) {
    const itens = new Map();
    for (const i of [...(espelho ?? []), ...nossos]) {
      if (i?.category !== categoria || !(i.npcPrice > 0) || i.id === GOLDEN_POTION) continue;
      itens.set(i.id, { id: i.id, name: i.name, price: pago.get(i.id) ?? i.npcPrice, heal: Number(i.healAmount) || 0, healPct: Number(i.healPct) || 0 });
    }
    return [...itens.values()].sort((a, b) => a.price - b.price);
  }
  function golden() {
    const i = [...(espelho ?? []), ...nossos].find((x) => x?.id === GOLDEN_POTION && x.npcPrice > 0);
    return i ? { id: i.id, name: i.name, price: pago.get(i.id) ?? i.npcPrice, heal: Number(i.healAmount) || 0, healPct: Number(i.healPct) || 0 } : null;
  }
  const goldenEscolhida = () => cfg?.potions?.id === GOLDEN_POTION;
  const tem = (item) => Number(conta?.items?.[item.id]) || 0;
  const total = (itens) => itens.reduce((s, i) => s + tem(i), 0);

  // custo-benefício: ouro por HP que a poção cura de verdade no pokémon ativo, considerando o limiar do "Usar Poções"
  function avaliar(pocoes) {
    const hp = hpMax.get(conta?.activeId);
    if (!(hp > 0)) return null;
    const limiar = Math.min(1, Math.max(0.1, Number(conta.automation?.hpLimiar) || 0.3));
    const espaco = Math.max(0.1, 1 - limiar) * hp;
    for (const p of pocoes) {
      p.util = Math.min(p.healPct > 0 ? p.healPct * hp : p.heal, espaco);
      p.custo = p.util > 0 ? p.price / p.util : Infinity;
    }
    return { hp, limiar };
  }
  function escolherPocao(pocoes) {
    if (goldenEscolhida()) return golden();
    if (cfg?.potions?.id > 0) return pocoes.find((p) => p.id === cfg.potions.id) ?? null;
    if (!avaliar(pocoes)) return null;
    return pocoes.filter((p) => p.custo < Infinity).sort((a, b) => a.custo - b.custo || b.util - a.util)[0] ?? null;
  }

  // abaixo de `below` começa a comprar, e compra até `keep` (em várias compras, se precisar)
  function planejar(tipo, regra, qtdAtual, item) {
    if (!regra?.on) { enchendo[tipo] = false; return null; }
    const alvo = Math.max(regra.keep, regra.below);
    if (qtdAtual >= alvo) { enchendo[tipo] = false; return null; }
    if (!enchendo[tipo] && qtdAtual >= regra.below) return null;
    enchendo[tipo] = true;
    if (!item || !(item.price > 0)) return null;
    const piso = cfg.goldFloor || 0;
    const qtd = Math.min(MAX_QTD, alvo - qtdAtual, Math.floor(((Number(conta.gold) || 0) - piso) / item.price));
    if (qtd < 1) {
      anotarUmaVez(`ouro:${tipo}`, `${item.name}: ouro no mínimo (${fmt(piso)}); compra quando passar de ${fmt(piso + item.price)}`);
      return null;
    }
    umaVez.delete(`ouro:${tipo}`);
    return { tipo, item, qtd, antes: qtdAtual };
  }

  function tique() {
    if (!cfg?.on || !conta || !bus?.conectado()) return;
    const agora = Date.now();
    if (!espelho) { carregarEspelho(); return; }
    if (pendente) {
      const qtd = pendente.tipo === 'balls' ? Number(conta.balls?.[pendente.item.id]) || 0 : tem(pendente.item);
      if (qtd - pendente.antes >= pendente.qtd / 2) feito(`comprou ${pendente.item.name} ×${fmt(pendente.qtd)}`);
      else if (agora - pendente.em < ESPERA) return;
      else falhou(`${pendente.item.name}: o jogo não respondeu à compra`);
    }
    if (agora < proximaEm || agora < pausaAte) return;
    const pocoes = loja('heal');
    const revives = loja('revive');
    const pocao = escolherPocao(pocoes);
    ajustarFila(pocao, pocoes, agora);
    const b = catalogoBolas.find((x) => x.id === cfg.balls?.id && x.compravel && x.priceGold > 0);
    const bola = b && { id: b.id, name: b.nome, price: pago.get(`bola${b.id}`) ?? b.priceGold };
    const qtdPocoes = goldenEscolhida() ? (pocao ? tem(pocao) : 0) : total(pocoes);
    // primeiro o que mantém o pokémon de pé, se o ouro não der para tudo
    const fazer = planejar('potions', cfg.potions, qtdPocoes, pocao)
      ?? planejar('revives', cfg.revives, total(revives), revives[0])
      ?? planejar('balls', cfg.balls, Number(conta.balls?.[cfg.balls?.id]) || 0, bola);
    if (!fazer) return;
    pendente = { ...fazer, em: agora };
    proximaEm = agora + INTERVALO;
    bus.send({ t: 'shop.buy', kind: fazer.tipo === 'balls' ? 'ball' : 'item', id: fazer.item.id, qty: fazer.qtd });
  }

  // a poção escolhida em 1º na fila do "Usar Poções" (a ordem da fila é a ordem de gasto)
  function ajustarFila(pocao, pocoes, agora) {
    const auto = conta.automation;
    if (!cfg.potions?.on || !cfg.potionFirst || !pocao || !auto || typeof auto !== 'object' || agora < filaEm) return;
    const fila = Array.isArray(auto.potionIds) ? auto.potionIds : [];
    if (fila[0] === pocao.id) return;
    filaEm = agora + 30000;
    const resto = fila.length ? fila.filter((id) => id !== pocao.id)
      : pocoes.filter((p) => p.id !== pocao.id).sort((a, b) => b.price - a.price).map((p) => p.id);
    bus.send({ t: 'auto.set', ...auto, potionIds: [pocao.id, ...resto] });
    anotar(`${pocao.name} em 1º na fila do "Usar Poções"`);
  }

  function comprou(e) {
    if (!pendente || Number(e.qtd) !== pendente.qtd) return; // compra feita na mão: o próprio jogo avisa
    const gasto = Number(e.gasto);
    if (gasto > 0) pago.set(pendente.tipo === 'balls' ? `bola${pendente.item.id}` : pendente.item.id, gasto / pendente.qtd);
    feito(`comprou ${pendente.item.name} ×${fmt(pendente.qtd)}${gasto > 0 ? ` (−${fmt(gasto)} ouro)` : ''}`);
  }
  function recusou(m) {
    if (!pendente || Date.now() - pendente.em > 5000) return;
    falhou(`${pendente.item.name}: o jogo recusou a compra (${m.msg || m.chave || 'sem motivo'})`);
    proximaEm = Date.now() + 30000;
  }
  function feito(txt) { anotar(txt); pendente = null; falhas = 0; }
  function falhou(txt) {
    anotar(txt); pendente = null;
    if (++falhas >= 3) { falhas = 0; pausaAte = Date.now() + 120000; anotar('3 compras seguidas sem dar certo: pausa de 2 min'); }
  }

  const regra = (r) => ({
    on: !!r?.on, id: Math.trunc(Number(r?.id) || 0),
    keep: Math.max(0, Math.trunc(Number(r?.keep) || 0)), below: Math.max(0, Math.trunc(Number(r?.below) || 0)),
  });
  function configurar(c) {
    if (!c || typeof c !== 'object') return false;
    if (!!c.on !== !!cfg?.on) anotar(c.on ? 'recompra ligada' : 'recompra desligada');
    cfg = { on: !!c.on, balls: regra(c.balls), revives: regra(c.revives), potions: regra(c.potions), potionFirst: !!c.potionFirst, goldFloor: Math.max(0, Number(c.goldFloor) || 0) };
    for (const k of Object.keys(enchendo)) if (!cfg[k].on) enchendo[k] = false;
    umaVez.clear(); pausaAte = 0; falhas = 0;
    return true;
  }
  function resumoRecompra() {
    const s = { configurada: !!cfg, on: !!cfg?.on, registro: registro.slice(-30) };
    if (!conta) return s;
    const pocoes = loja('heal');
    const revives = loja('revive');
    const av = avaliar(pocoes);
    const pocao = escolherPocao(pocoes);
    return Object.assign(s, {
      bolas: catalogoBolas.filter((b) => b.compravel && b.priceGold > 0)
        .map((b) => ({ id: b.id, nome: b.nome, preco: pago.get(`bola${b.id}`) ?? b.priceGold, tem: Number(conta.balls?.[b.id]) || 0 })),
      revives: revives.map((r) => ({ id: r.id, nome: r.name, preco: r.price, tem: tem(r) })),
      pocoes: [...pocoes, golden()].filter(Boolean).map((p) => ({
        id: p.id, nome: p.name, preco: p.price, tem: tem(p), cura: p.healPct > 0 && av ? Math.round(p.healPct * av.hp) : p.heal,
        custo: av && Number.isFinite(p.custo) ? p.custo : null, golden: p.id === GOLDEN_POTION,
      })),
      pocaoId: pocao?.id ?? null,
      pausada: pausaAte > Date.now(),
    });
  }
  setInterval(tique, 1000);

  // situação das lives no jogo: vínculo, bônus ativos e streamers oficiais no ar (o jogo manda no estado)
  function resumoLives() {
    if (!conta) return null;
    const agora = Date.now();
    const um = (x, campoCanal) => x && typeof x === 'object' ? {
      vinculado: !!(x.vinculado ?? x.login), login: x.login ?? null,
      bonus: Object.fromEntries(Object.entries(x.bonus ?? {}).filter(([, ate]) => Number(ate) > agora).map(([k, ate]) => [k, Math.round((ate - agora) / 60000)])),
      noAr: (Array.isArray(x.oficiais) ? x.oficiais : []).filter((o) => o?.aoVivo && o?.ativo)
        .map((o) => ({ canal: String(o[campoCanal] ?? o.login ?? o.slug ?? ''), nome: o.nome ?? o[campoCanal] ?? '' })).filter((o) => o.canal).slice(0, 30),
      // oficiais fora do ar: o programa só troca sozinho um canal que sabe que é oficial e caiu
      fora: (Array.isArray(x.oficiais) ? x.oficiais : []).filter((o) => o && !(o.aoVivo && o.ativo))
        .map((o) => String(o[campoCanal] ?? o.login ?? o.slug ?? '')).filter(Boolean).slice(0, 60),
    } : null;
    return { twitch: um(conta.twitch, 'login'), kick: um(conta.kick, 'slug') };
  }

  // ─────────────── relatório para a barra (a cada segundo) ───────────────
  const telaLogin = () => {
    const p = document.querySelector('#portal'), l = document.querySelector('#login');
    return !!p && !!l && !p.classList.contains('hidden') && !l.classList.contains('hidden');
  };
  // Só manda quando algo mudou (e um "estou viva" a cada 10 s): mandar todo segundo fazia o programa
  // remontar e reenviar o estado inteiro para a barra várias vezes por segundo.
  let ultimoRel = '', ultimoRelEm = 0;
  setInterval(() => {
    const ok = !!conta && !!bus?.conectado();
    const rel = {
      tipo: 'relatorio',
      conectado: ok,
      login: telaLogin(),
      nick: conta?.nick ?? null,
      ouro: ok ? Number(conta.gold) || 0 : null,
      ...(() => { try { const r = ok ? window.__pimXP?.ritmo() : null; return r ? { xpH: r.xpH ? Number(Number(r.xpH).toPrecision(3)) : r.xpH, xpMedindo: !!r.medindo, nivel: r.nivel } : {}; } catch { return {}; } })(),
      reduzir, mudo, zoom, ultra: estadoUltra(),
      // memória de JavaScript da página (de 10 em 10 MB, para não mandar relatório novo a cada byte)
      heapMB: (() => { try { const b = performance.memory?.usedJSHeapSize; return b ? Math.round(b / 1048576 / 10) * 10 : 0; } catch { return 0; } })(),
      recompra: resumoRecompra(),
      lives: resumoLives(),
    };
    const txt = JSON.stringify(rel);
    if (txt === ultimoRel && Date.now() - ultimoRelEm < 10000) return;
    ultimoRel = txt; ultimoRelEm = Date.now();
    host(rel);
  }, 1000);

  // ─────────────── App do celular: o que mostrar e o que ele pode mandar ───────────────
  // Manda ao programa (tipo 'remoto') a hunt atual, o time, as automações e as hunts liberadas,
  // só quando algo muda. O celular só pode pedir o que o próprio jogo pede quando você clica.
  const X = () => window.__pimXP;
  function resumoRemoto() {
    const eu = X()?.estado?.();
    if (!eu) return null;
    const nomeDe = (p) => p.nome ?? X()?.especie?.(p.pokeId)?.name ?? `#${p.pokeId}`;
    const time = (eu.pokemons ?? []).filter((p) => p.slot != null).sort((a, b) => a.slot - b.slot)
      .map((p) => ({ id: p.id, nome: nomeDe(p), nivel: p.level ?? null, sh: !!p.shiny, pot: Number(p.potencia) || 1 }));
    const auto = {};
    for (const [k, v] of Object.entries(eu.automation ?? {})) if (['boolean', 'number', 'string'].includes(typeof v)) auto[k] = v;
    const nivel = Number(eu.level) || 0;
    const hunts = (X()?.hunts?.() ?? []).filter((h) => h?.slug && (h.nivel ?? 0) <= nivel)
      .map((h) => ({ slug: h.slug, nome: h.nome ?? h.slug, nivel: h.nivel ?? 0, regiao: h.regiao ?? '' }));
    return { hunt: eu.huntSlug ?? null, nivel, ativo: eu.activeId ?? null, vip: !!eu.loja?.vip, time, auto, hunts };
  }
  let ultimoRemoto = '';
  setInterval(() => {
    try {
      const r = resumoRemoto();
      if (!r) return;
      const j = JSON.stringify(r);
      if (j !== ultimoRemoto) { ultimoRemoto = j; host({ tipo: 'remoto', ...r }); }
    } catch { }
  }, 2000);
  function comandoRemoto(c) {
    if (!c || typeof c !== 'object' || !window.__pimBus?.conectado?.()) return false;
    if (c.t === 'hunt.select' && typeof c.slug === 'string' && c.slug) return window.__pimBus.send({ t: 'hunt.select', slug: c.slug });
    if (c.t === 'team.active' && Number.isFinite(Number(c.pokemonId))) return window.__pimBus.send({ t: 'team.active', pokemonId: Number(c.pokemonId) });
    if (c.t === 'auto.set' && c.campos && typeof c.campos === 'object') {
      const campos = {};
      for (const [k, v] of Object.entries(c.campos)) if (/^[A-Za-z][A-Za-z0-9]{0,40}$/.test(k) && ['boolean', 'number'].includes(typeof v)) campos[k] = v;
      return Object.keys(campos).length > 0 && window.__pimBus.send({ t: 'auto.set', ...campos });
    }
    return false;
  }

  Object.defineProperty(window, '__pim', {
    value: Object.freeze({
      reduzir(on) { reduzir = !!on; aplicarMovimento(); return reduzir; },
      mudo(on) { mudo = !!on; aplicarMudo(); return mudo; },
      zoom: setZoom,
      ultra: setUltra,
      clique: repetirClique,
      recompra: configurar,
      remoto: comandoRemoto,
      _resumoRemoto: resumoRemoto,
    }),
  });
})();
