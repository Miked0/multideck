// SID Multideck — núcleo da avaliação do Mercado: contas puras, sem tocar no jogo nem na página.
// Recebe vendas da Tabela de preços do jogo (já reduzidas, sem nick de ninguém) e diz quanto um
// anúncio vale, se é uma boa compra e se uma regra de compra automática deixa comprar.
(() => {
  // ─────────────── vereditos ───────────────
  // preço ÷ valor estimado. EXCEPCIONAL ainda exige muitas vendas confirmando.
  const VEREDITOS = [
    { id: 'excepcional', nome: 'EXCEPCIONAL', ate: 0.65 },
    { id: 'otimo', nome: 'ÓTIMO', ate: 0.8 },
    { id: 'bom', nome: 'BOM', ate: 0.92 },
    { id: 'justo', nome: 'JUSTO', ate: 1.08 },
    { id: 'caro', nome: 'CARO', ate: Infinity },
  ];
  const RANK = { caro: 0, justo: 1, bom: 2, otimo: 3, excepcional: 4 };
  const MIN_REFS = 3; // menos que isso: "POUCAS REFERÊNCIAS"
  const MIN_REFS_EXCEPCIONAL = 6;
  const MEIA_VIDA_DIAS = 7; // venda de uma semana atrás pesa metade
  const DIA = 86_400_000;

  const nomeDoVeredito = (id) => VEREDITOS.find((v) => v.id === id)?.nome ?? (id === 'poucas' ? 'POUCAS REFERÊNCIAS' : id);
  const rank = (id) => RANK[id] ?? -1;

  // ─────────────── perfil de um pokémon ───────────────
  // o que importa para comparar preço: espécie, shiny, potência, TM elemental, nível e nota
  function perfil(ficha, notaDe) {
    if (!ficha || !(Number(ficha.speciesId) > 0)) return null;
    let nota = null;
    try { nota = notaDe ? notaDe(ficha) : (Number.isFinite(Number(ficha.nota)) ? Number(ficha.nota) : null); } catch { nota = null; }
    return {
      sp: Number(ficha.speciesId),
      sh: !!ficha.shiny,
      pot: Math.min(5, Math.max(1, Number(ficha.potencia) || 1)),
      tm: !!ficha.tmElemental,
      lv: Math.max(1, Number(ficha.level) || 1),
      nota: Number.isFinite(nota) ? nota : null,
    };
  }

  // uma linha da Tabela de preços (market.historicoGlobal) → venda reduzida (sem vendedor nem comprador)
  function reduzirVenda(l, notaDe) {
    if (!l || l.tipo !== 'pokemon' || !l.ficha || l.ficha.leilao === true) return null;
    const p = perfil(l.ficha, notaDe);
    const qtd = Math.max(1, Number(l.qtd) || 1);
    const preco = Number(l.bruto) / qtd;
    const em = Number(l.em);
    if (!p || !(preco > 0) || !Number.isFinite(em) || (l.moeda !== 'orb' && l.moeda !== 'gold')) return null;
    return { ...p, preco, moeda: l.moeda, em };
  }

  // ─────────────── vendas parecidas ───────────────
  // degraus de tolerância: começa estrito e abre até achar MIN_REFS vendas
  const DEGRAUS = [
    { nota: 0.35, nivelAbs: 8, nivelPct: 0.12 },
    { nota: 0.7, nivelAbs: 15, nivelPct: 0.25 },
    { nota: 1.2, nivelAbs: 25, nivelPct: 0.4 },
  ];

  function comparaveis(alvo, moeda, vendas) {
    const base = (vendas ?? []).filter((v) => v && v.sp === alvo.sp && v.sh === alvo.sh && v.pot === alvo.pot
      && v.tm === alvo.tm && v.moeda === moeda);
    let l = [];
    for (const d of DEGRAUS) {
      const tolNv = Math.max(d.nivelAbs, alvo.lv * d.nivelPct);
      l = base.filter((v) => Math.abs(v.lv - alvo.lv) <= tolNv
        && (alvo.nota == null || v.nota == null || Math.abs(v.nota - alvo.nota) <= d.nota));
      if (l.length >= MIN_REFS) return l;
    }
    return l; // menos que MIN_REFS: quem chama mostra "POUCAS REFERÊNCIAS" com quantas achou
  }

  // peso: venda recente e parecida pesa mais
  function peso(v, alvo, agora) {
    const idade = Math.max(0, (agora - v.em) / DIA);
    const recencia = 0.5 ** (idade / MEIA_VIDA_DIAS);
    const dn = alvo.nota == null || v.nota == null ? 0 : Math.abs(v.nota - alvo.nota);
    const dl = Math.abs(v.lv - alvo.lv) / alvo.lv;
    return recencia / (1 + dn * 2 + dl);
  }

  // quantil ponderado (q de 0 a 1)
  function quantil(pares, q) {
    const l = pares.filter((p) => p.w > 0).sort((a, b) => a.v - b.v);
    if (!l.length) return null;
    const total = l.reduce((s, p) => s + p.w, 0);
    let acc = 0;
    for (const p of l) {
      acc += p.w;
      if (acc >= q * total - 1e-9) return p.v;
    }
    return l[l.length - 1].v;
  }

  // quanto vale: mediana ponderada e faixa (25%–75%) das vendas parecidas
  function estimar(alvo, moeda, vendas, agora) {
    const refs = comparaveis(alvo, moeda, vendas);
    if (refs.length < MIN_REFS) return { n: refs.length, valor: null };
    const pares = refs.map((v) => ({ v: v.preco, w: peso(v, alvo, agora) }));
    return { n: refs.length, valor: quantil(pares, 0.5), p25: quantil(pares, 0.25), p75: quantil(pares, 0.75) };
  }

  function vereditoDe(razao, n) {
    for (const v of VEREDITOS) {
      if (razao <= v.ate) return v.id === 'excepcional' && n < MIN_REFS_EXCEPCIONAL ? 'otimo' : v.id;
    }
    return 'caro';
  }

  // avalia um anúncio de pokémon: preço por unidade, na moeda do anúncio
  function avaliar(alvo, preco, moeda, vendas, agora) {
    if (!alvo || !(preco > 0)) return { veredito: 'poucas', n: 0 };
    const e = estimar(alvo, moeda, vendas, agora);
    if (e.valor == null || !(e.valor > 0)) return { veredito: 'poucas', n: e.n };
    const razao = preco / e.valor;
    return {
      veredito: vereditoDe(razao, e.n),
      valor: e.valor,
      faixa: [e.p25, e.p75],
      n: e.n,
      pct: Math.round((razao - 1) * 1000) / 10, // −23,5 = 23,5% abaixo do mercado
    };
  }

  // item: compara com a média de 7 dias do próprio jogo (market.medias)
  function avaliarItem(preco, media, unidades) {
    if (!(preco > 0) || !(media > 0)) return { veredito: 'poucas', n: Number(unidades) || 0 };
    const razao = preco / media;
    const n = Number(unidades) || 0;
    return { veredito: vereditoDe(razao, n), valor: media, n, pct: Math.round((razao - 1) * 1000) / 10 };
  }

  const api = { VEREDITOS, RANK, MIN_REFS, MIN_REFS_EXCEPCIONAL, nomeDoVeredito, rank, perfil, reduzirVenda, comparaveis, estimar, avaliar, avaliarItem, quantil };
  if (typeof window !== 'undefined') window.__pimRadarNucleo = api;
  if (typeof module !== 'undefined') module.exports = api;
})();
