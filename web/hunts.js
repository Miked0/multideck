// SID Multideck — ranking de hunts da conta (feito do zero; não usa código nem listas de terceiros).
// Para cada hunt liberada junta:
//   - a estimativa do Hunt Analyser do próprio jogo (XP/h, ouro/h, abates/h, com os boosts e o pokémon ativo);
//   - o que esta conta mediu de verdade em cada hunt (XP, ouro, abates e mortes por hora, guardado 7 dias);
//   - o tempo médio de abate e o risco de morte (medidos ou estimados);
//   - os shinies que esta conta capturou em cada hunt.
// A cada minuto manda a lista para o programa, que monta o ranking por objetivo (XP, ouro ou shiny) e, se
// o usuário ligar, troca a hunt sozinho para a melhor.
(() => {
  if (window.top !== window || window.__pimHunts || !/(^|\.)pokeidle\.io$/.test(location.hostname)) return;
  const bus = window.__pimBus;
  if (!bus) return;
  const host = (o) => { try { window.chrome.webview.postMessage(JSON.stringify(o)); } catch { } };

  // shinies capturados por hunt (7 dias)
  const CHAVE = 'pim-hunts-shiny';
  let shinies = {};
  try { shinies = JSON.parse(localStorage.getItem(CHAVE) || '{}') || {}; } catch { }
  const semana = Date.now() - 7 * 86_400_000;
  for (const [k, v] of Object.entries(shinies)) if (!v || (v.em ?? 0) < semana) delete shinies[k];
  const conhecidos = new Set();
  let primeiraLeitura = true;

  // pokémon shiny novo no estado = captura na hunt atual
  bus.on((m) => {
    if (m.t !== 'welcome' && m.t !== 'estado') return;
    const e = m.estado;
    const lista = [...(e?.pokemons ?? []), ...(e?.pkMud ?? [])];
    const slug = window.__pimXP?.estado?.()?.huntSlug;
    for (const p of lista) {
      if (!p?.shiny || p.id == null || conhecidos.has(p.id)) continue;
      conhecidos.add(p.id);
      if (primeiraLeitura || m.t === 'welcome' || !slug) continue; // os que a conta já tinha não contam
      const h = (shinies[slug] ??= { n: 0, em: 0 });
      h.n++; h.em = Date.now();
      try { localStorage.setItem(CHAVE, JSON.stringify(shinies)); } catch { }
    }
    if (m.t === 'welcome') primeiraLeitura = false;
  });

  const n = (v) => (Number.isFinite(v) ? Math.round(v) : null);

  // Risco de morte da hunt: o que a conta mediu (10+ min) vale mais; senão as mortes/h do Analyser do jogo;
  // senão o quanto os selvagens batem no ativo (×4 = alto, ×2 = médio).
  function risco(r, e) {
    if (e?.inviavel) return { risco: 'alto', fonte: 'estimado' };
    const nivelDe = (m) => (m >= 2 ? 'alto' : m >= 0.5 ? 'medio' : 'baixo');
    if (r && r.minutos >= 10 && Number.isFinite(r.mortesH)) return { risco: nivelDe(r.mortesH), fonte: 'medido' };
    if (Number.isFinite(e?.mortesH)) return { risco: nivelDe(e.mortesH), fonte: 'estimado' };
    const ap = e?.matchup?.apanhaMax;
    if (Number.isFinite(ap)) return { risco: ap >= 4 ? 'alto' : ap >= 2 ? 'medio' : 'baixo', fonte: 'tipos' };
    return { risco: null, fonte: null };
  }

  const RISCO_DE = (pct) => (pct >= 60 ? 'alto' : pct >= 25 ? 'medio' : 'baixo');
  const contextoMotor = () => null, calcularMarcos = () => null; // o motor do /hunt é do Pro

  async function calcular() {
    const X = window.__pimXP;
    const eu = X?.estado?.();
    if (!eu || !X.hunts?.().length) return null;
    let est = [];
    try { est = await X.estimativas(999); } catch { }
    const reais = new Map((X.reaisPorHunt?.() ?? []).map((r) => [r.slug, r]));
    const nivel = Number(eu.level) || 0;
    const mt = contextoMotor(X, eu);
    const liberadas = X.hunts().filter((h) => h.nivel <= nivel && Array.isArray(h.especies) && h.especies.length);
    const lista = [];
    for (const h of X.hunts()) {
      if (!(h.nivel <= nivel)) continue;
      const e = est.find((x) => x.slug === h.slug);
      const r = reais.get(h.slug);
      let m = null;
      if (mt && Array.isArray(h.especies) && h.especies.length) {
        const pk = mt.porKill(h);
        try { m = pk ? mt.M.analisarHunt(h, { ...mt.ctx, porKill: pk }) : null; } catch { m = null; }
      }
      if (!e && !r && !m) continue;
      const riscoMotor = m ? { risco: RISCO_DE(m.riscoPct), fonte: 'modelo' } : null;
      const rr = risco(r, e);
      lista.push({
        ...(m ? {
          // estimado pelo motor (o medido, quando existe, continua valendo mais)
          xpH: n(r?.xpH ?? m.xpH), ouroH: n(r?.ouroH ?? m.ouroH), abatesH: n(r?.abatesH ?? m.abatesH),
          segMatar: m.segMatar, riscoPct: r && r.minutos >= 10 && rr.fonte === 'medido' ? null : m.riscoPct,
          capturaPct: m.capturaPct, shinyPct: m.shinyPct, horasShiny: m.horasShiny, horasShinyCap: m.horasShinyCap,
          x4: m.x4, pctX4: m.pctX4,
        } : {}),
        slug: h.slug, nome: h.nome, nivel: h.nivel, regiao: h.regiao ?? null,
        // medido vale mais que estimado
        ...(m ? {} : { xpH: n(r?.xpH ?? e?.xpH), ouroH: n(r?.ouroH ?? e?.ouroH), abatesH: n(r?.abatesH ?? e?.abatesH) }),
        medido: !!r, minutos: r?.minutos ?? 0, estXpH: n(e?.xpH), estOuroH: n(e?.ouroH),
        bate: e?.matchup?.bateMedia ?? null, shinies: shinies[h.slug]?.n ?? 0,
        segAbate: r?.segPorAbate ?? (m?.abatesH > 0 ? Math.round((3600 / m.abatesH) * 10) / 10 : null) ?? e?.segPorAbate ?? null, mortesH: r && r.minutos >= 10 ? r.mortesH : (e?.mortesH ?? null),
        // risco: medido (10+ min) > motor > Analyser/tipos
        ...(({ risco: x, fonte }) => ({ risco: x, riscoFonte: fonte }))(rr.fonte === 'medido' || !riscoMotor ? rr : riscoMotor),
      });
    }
    const out = { atual: eu.huntSlug ?? null, nivel, ativo: X.ativo?.()?.nome ?? null, lista };
    if (mt) {
      out.motor = true;
      out.ativoNivel = Number(mt.pk.level) || null;
      out.marcos = calcularMarcos(mt, eu, liberadas);
    }
    return out;
  }

  let ultimo = '';
  async function enviar(forcar) {
    const r = await calcular();
    if (!r) return;
    const j = JSON.stringify(r);
    if (!forcar && j === ultimo) return;
    ultimo = j;
    host({ tipo: 'hunts', ...r });
  }
  setTimeout(() => enviar(true), 15_000);
  setInterval(() => enviar(false), 60_000);

  Object.defineProperty(window, '__pimHunts', {
    value: Object.freeze({
      ir(slug) { if (typeof slug === 'string' && slug.length <= 80) bus.send({ t: 'hunt.select', slug }); setTimeout(() => enviar(true), 5000); },
      atualizar: () => enviar(true),
    }),
  });
})();
