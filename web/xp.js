// SID Multideck — dados de XP de cada conta (para a aba XP).
// Mantém o estado da conta remontado dos deltas, mede o ritmo real da sessão (XP de cada pokémon
// derrotado) e por hunt, e estima o XP/h das hunts liberadas com o Hunt Analyser do próprio jogo
// (o módulo /hunt-analyser.mjs que o site do jogo publica).
(() => {
  if (window.top !== window || window.__pimXP || !/(^|\.)pokeidle\.io$/.test(location.hostname)) return;
  const bus = window.__pimBus;
  if (!bus) return;

  // curva do jogo (Wiki → Níveis e XP): xpTotal(L) = arred(50/3 × (L³ − 6L² + 17L − 12))
  const xpTotal = (L) => (L <= 1 ? 0 : Math.round((50 / 3) * (L ** 3 - 6 * L ** 2 + 17 * L - 12)));

  let campos = null;
  let pks = new Map();
  let eu = null;
  let hunts = [];
  let tiposBoost = [];
  let tabelaTipos = {};
  let economia = null;
  const MIN_RITMO = 5 * 60_000;

  // ritmo real: sessão (desde que a página abriu) e acumulado por hunt (guardado no navegador, 7 dias)
  const sessao = { inicio: 0, xp: 0, xpPk: 0, ouro: 0, abates: 0 };
  const CHAVE = 'pim-xp-hunts';
  let porHunt = {};
  try { porHunt = JSON.parse(localStorage.getItem(CHAVE) || '{}') || {}; } catch { }
  const semana = Date.now() - 7 * 86_400_000;
  for (const [k, v] of Object.entries(porHunt)) if (!v || (v.em ?? 0) < semana) delete porHunt[k];
  let ultimoTique = 0;
  let salvarEm = 0;

  function mesclar(p) {
    if (!p || typeof p !== 'object') return;
    const { cheio, pokemons, pkMud, pkFora, dexMud, dexFora, ...resto } = p;
    if (cheio || !campos) {
      campos = { ...resto };
      pks = new Map((pokemons ?? []).map((k) => [k.id, k]));
    } else {
      Object.assign(campos, resto);
      if (pokemons) pks = new Map(pokemons.map((k) => [k.id, k]));
      for (const k of pkMud ?? []) pks.set(k.id, k);
      for (const id of pkFora ?? []) pks.delete(id);
      // a Pokédex também chega em pedaços (o mesmo formato do mesclador do jogo)
      if (dexMud || dexFora) {
        campos.pokedex = { ...(campos.pokedex ?? {}), ...(dexMud ?? {}) };
        for (const chave of dexFora ?? []) delete campos.pokedex[chave];
      }
    }
    eu = { ...campos, pokemons: [...pks.values()] };
  }

  bus.on((m) => {
    if (m.t === 'welcome') {
      campos = null;
      mesclar(m.estado);
      if (Array.isArray(m.hunts)) hunts = m.hunts;
      tiposBoost = m.tiposBoost ?? tiposBoost;
      tabelaTipos = m.tabelaTipos ?? tabelaTipos;
      if (!sessao.inicio) sessao.inicio = Date.now();
      ultimoTique = Date.now();
    } else if (m.t === 'estado') {
      mesclar(m.estado);
    } else if (m.t === 'economia') {
      const { t, ...resto } = m;
      economia = { ...resto, recebidoEm: Date.now() };
    } else if (m.t === 'batalha') {
      for (const e of m.ev ?? []) {
        if (e?.k !== 'morte' || e.safari) continue;
        if (e.quem !== 'selvagem') {
          // quem caiu foi um pokémon da conta: conta para o risco de morte da hunt
          const slug = eu?.huntSlug;
          if (slug) { const h = (porHunt[slug] ??= { xp: 0, ouro: 0, abates: 0, ms: 0, em: 0 }); h.mortes = (h.mortes || 0) + 1; h.em = Date.now(); }
          continue;
        }
        const xp = Number(e.xpTreinador ?? e.xp) || 0;
        sessao.xp += xp;
        sessao.xpPk += Number(e.xpPokemon ?? e.xp) || 0;
        sessao.ouro += Number(e.ouro) || 0;
        sessao.abates++;
        const slug = eu?.huntSlug;
        if (slug) {
          const h = (porHunt[slug] ??= { xp: 0, ouro: 0, abates: 0, ms: 0, em: 0 });
          h.xp += xp; h.ouro += Number(e.ouro) || 0; h.abates++; h.em = Date.now();
        }
      }
    }
  });

  // conta o tempo em cada hunt (só com o jogo conectado)
  setInterval(() => {
    const agora = Date.now();
    const slug = eu?.huntSlug;
    if (bus.conectado() && slug && ultimoTique) {
      const h = (porHunt[slug] ??= { xp: 0, ouro: 0, abates: 0, ms: 0, em: agora });
      h.ms += Math.min(agora - ultimoTique, 10_000);
    }
    ultimoTique = agora;
    if (agora - salvarEm > 30_000) {
      salvarEm = agora;
      try { localStorage.setItem(CHAVE, JSON.stringify(porHunt)); } catch { }
    }
  }, 2000);

  const nomeHunt = (slug) => hunts.find((h) => h.slug === slug)?.nome ?? slug;

  function ritmo() {
    if (!eu) return null;
    const horas = Math.max(Date.now() - (sessao.inicio || Date.now()), MIN_RITMO) / 3_600_000;
    const xpH = sessao.xp / horas;
    const nivel = Number(eu.level) || 0;
    const xp = Number(eu.xp) || 0;
    const xpNivel = Number(eu.xpNivel) || xpTotal(nivel);
    const xpProx = Number(eu.xpProximo) || xpTotal(nivel + 1);
    const falta = Math.max(0, xpProx - xp);
    const meta = 1000;
    const falta1000 = Math.max(0, xpTotal(meta) - xp);
    return {
      nivel, xpNoNivel: xp - xpNivel, xpDoNivel: xpProx - xpNivel,
      pctNivel: xpProx > xpNivel ? (xp - xpNivel) / (xpProx - xpNivel) : 0,
      sessaoMin: Math.round((Date.now() - (sessao.inicio || Date.now())) / 60000),
      xpH: Math.round(xpH), ouroH: Math.round(sessao.ouro / horas), abatesH: Math.round(sessao.abates / horas),
      faltaProximo: falta, horasProximo: xpH > 0 ? falta / xpH : null,
      meta, faltaMeta: falta1000, horasMeta: xpH > 0 ? falta1000 / xpH : null,
      medindo: Date.now() - sessao.inicio < MIN_RITMO,
      huntAtual: eu.huntSlug ? nomeHunt(eu.huntSlug) : null,
    };
  }

  function reaisPorHunt() {
    return Object.entries(porHunt)
      .filter(([, v]) => v.ms >= 3 * 60_000 && v.abates >= 10)
      .map(([slug, v]) => ({
        slug, nome: nomeHunt(slug), xpH: Math.round(v.xp / (v.ms / 3_600_000)), ouroH: Math.round(v.ouro / (v.ms / 3_600_000)),
        abatesH: Math.round(v.abates / (v.ms / 3_600_000)), mortesH: Math.round(((v.mortes || 0) / (v.ms / 3_600_000)) * 100) / 100,
        // tempo médio entre um abate e o próximo (luta + espera do próximo selvagem)
        segPorAbate: Math.round((v.ms / 1000 / v.abates) * 10) / 10, minutos: Math.round(v.ms / 60000),
      }))
      .sort((a, b) => b.xpH - a.xpH);
  }

  // estimativas do Hunt Analyser (o mesmo cálculo do Mapa, com os boosts ativos da conta)
  let modAnalyser = null;
  let especies = null;
  let carregando = null;
  async function preparar() {
    if (modAnalyser && especies) return;
    carregando ??= (async () => {
      modAnalyser = await import('/hunt-analyser.mjs');
      const mapa = new Map();
      for (const url of ['/assets/creatures.json', '/assets/creatures-novos.json']) {
        try {
          const j = await fetch(url).then((r) => (r.ok ? r.json() : null));
          for (const c of j?.creatures ?? []) mapa.set(c.pokeId, c);
        } catch { }
      }
      especies = mapa;
    })().finally(() => { carregando = null; });
    await carregando;
  }
  // tipos do pokémon ativo (quem luta): os golpes dele são desses tipos
  function tiposDoAtivo() {
    const p = eu?.pokemons.find((k) => k.id === eu.activeId);
    const esp = p && especies?.get(p.pokeId);
    return { nome: p?.nome ?? esp?.name ?? null, tipos: [esp?.type1, esp?.type2].filter(Boolean).map((t) => String(t).toUpperCase()) };
  }

  // Quanto o ativo bate nos selvagens da hunt (×4, ×2, ×1, ×0,5…) e quanto eles batem nele, ponderado pelo spawn.
  function matchupDaHunt(h, ataque) {
    if (!ataque.length || typeof modAnalyser?.melhorEfetividadeContra !== 'function') return null;
    const total = h.especies.reduce((s2, e) => s2 + (e.pontos || 0), 0) || 1;
    let media = 0, min = Infinity, max = 0, apanhaMax = 0, peso4 = 0, peso2 = 0, pesoResiste = 0;
    const meus = ataque;
    for (const e of h.especies) {
      const esp = especies.get(e.pokeId);
      if (!esp?.type1) continue;
      const w = (e.pontos || 0) / total;
      const bate = modAnalyser.melhorEfetividadeContra(ataque, esp.type1, esp.type2 ?? null, tabelaTipos);
      const apanha = modAnalyser.melhorEfetividadeContra([esp.type1, esp.type2].filter(Boolean), meus[0], meus[1] ?? null, tabelaTipos);
      media += bate * w; min = Math.min(min, bate); max = Math.max(max, bate); apanhaMax = Math.max(apanhaMax, apanha);
      if (bate >= 4) peso4 += w; else if (bate >= 2) peso2 += w; else if (bate <= 0.5) pesoResiste += w;
    }
    if (!Number.isFinite(min)) return null;
    return {
      bateMedia: Math.round(media * 100) / 100, bateMin: min, bateMax: max, apanhaMax,
      pctX4: Math.round(peso4 * 100), pctX2: Math.round(peso2 * 100), pctResiste: Math.round(pesoResiste * 100),
      tiposSelvagens: [...new Set(h.especies.map((e) => especies.get(e.pokeId)).filter(Boolean).flatMap((x) => [x.type1, x.type2]).filter(Boolean))],
    };
  }

  async function estimativas(limite = 15) {
    if (!eu || !hunts.length) return [];
    await preparar();
    const nivel = Number(eu.level) || 0;
    const ctx = { especies, tabelaTipos, eu, tiposBoost, farmEventoPct: Number(eu.evento?.farmPct) || 0 };
    const ataque = tiposDoAtivo().tipos;
    const out = [];
    for (const h of hunts) {
      if (!(h.nivel <= nivel) || !Array.isArray(h.especies) || !h.especies.length) continue;
      try {
        const r = modAnalyser.analisarHunt(h, ctx, ataque);
        if (Number.isFinite(r.xpTreinadorH) && r.xpTreinadorH > 0) {
          const num = (v) => (Number.isFinite(Number(v)) && v !== null && v !== '' ? Number(v) : null);
          out.push({
            fonte: 'analyser', slug: h.slug, nome: h.nome, nivel: h.nivel, regiao: h.regiao ?? null, xpH: r.xpTreinadorH, xpPokemonH: r.xpPokemonH,
            ouroH: r.goldH, abatesH: r.killsH, matchup: matchupDaHunt(h, ataque),
            // se o Analyser do jogo trouxer tempo de abate / mortes, usa; senão o tempo sai dos abates por hora
            segPorAbate: num(r.ttk ?? r.segPorAbate) ?? (r.killsH > 0 ? Math.round((3600 / r.killsH) * 10) / 10 : null),
            mortesH: num(r.mortesH ?? r.deathsH), inviavel: !!r.inviavel,
          });
        }
      } catch { }
    }
    // as melhores por XP/h, e mais as que o ativo bate ×2/×4 (mesmo com XP/h um pouco menor)
    const porXp = [...out].sort((a, b) => b.xpH - a.xpH);
    const top = porXp.slice(0, limite);
    const fortes = porXp.filter((h) => !top.includes(h) && (h.matchup?.bateMedia ?? 0) >= 2).slice(0, 5);
    return [...top, ...fortes];
  }

  function time() {
    if (!eu) return [];
    return eu.pokemons.filter((p) => p.slot != null).sort((a, b) => a.slot - b.slot).map((p) => ({
      nome: p.nome ?? especies?.get(p.pokeId)?.name ?? `#${p.pokeId}`, nivel: p.level ?? null,
      tipos: [especies?.get(p.pokeId)?.type1, especies?.get(p.pokeId)?.type2].filter(Boolean).map((t) => String(t).toUpperCase()),
      ativo: p.id === eu.activeId,
    }));
  }

  function boosts() {
    // o que estiver no estado com cara de boost ativo (o jogo guarda os prazos em campos "...Ate")
    if (!eu) return {};
    const agora = Date.now();
    const out = {};
    for (const [k, v] of Object.entries(eu)) {
      if (/ate$/i.test(k) && typeof v === 'number' && v > agora) out[k] = Math.round((v - agora) / 60000) + ' min';
    }
    if (eu.loja?.vip) out.vip = true;
    return out;
  }

  async function pedirEconomia() {
    if (economia && Date.now() - economia.recebidoEm < 10 * 60_000) return economia;
    bus.send({ t: 'wiki.economia' });
    for (let i = 0; i < 15 && !(economia && Date.now() - economia.recebidoEm < 10 * 60_000); i++) await new Promise((r) => setTimeout(r, 200));
    return economia;
  }

  Object.defineProperty(window, '__pimXP', {
    value: Object.freeze({
      ritmo, reaisPorHunt, estimativas, time,
      nick: () => eu?.nick ?? null,
      // para o bot de captura
      estado: () => eu, hunts: () => hunts, preparar, especie: (id) => especies?.get(id) ?? null,
      // para o motor do /hunt: o módulo do Hunt Analyser, as espécies e os boosts que o jogo mandou
      analyser: () => modAnalyser, especies: () => especies, tiposBoost: () => tiposBoost,
      tiposDe: (p) => { const esp = p && especies?.get(p.pokeId); return [esp?.type1, esp?.type2].filter(Boolean).map((t) => String(t).toUpperCase()); },
      matchupPara: (h, p) => { const esp = p && especies?.get(p.pokeId); return matchupDaHunt(h, [esp?.type1, esp?.type2].filter(Boolean).map((t) => String(t).toUpperCase())); },
      efetividade: (atk, d1, d2) => (typeof modAnalyser?.melhorEfetividadeContra === 'function' && tabelaTipos ? modAnalyser.melhorEfetividadeContra(atk, d1, d2 ?? null, tabelaTipos) : null), boosts, pedirEconomia, ativo: () => tiposDoAtivo(),
      economia: () => economia,
      zerarSessao() { Object.assign(sessao, { inicio: Date.now(), xp: 0, xpPk: 0, ouro: 0, abates: 0 }); },
    }),
  });
})();
