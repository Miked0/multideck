using System;
using System.Collections.Generic;
using System.Linq;
using System.Text.Json.Serialization;

namespace MultiDeck.Regras
{
    /// <summary>Uma hunt liberada, como a página da conta mandou (web/hunts.js).</summary>
    public class HuntInfo
    {
        [JsonPropertyName("slug")] public string Slug { get; set; } = "";
        [JsonPropertyName("nome")] public string Nome { get; set; } = "";
        [JsonPropertyName("nivel")] public int Nivel { get; set; }
        [JsonPropertyName("regiao")] public string Regiao { get; set; }
        [JsonPropertyName("xpH")] public double? XpH { get; set; }
        [JsonPropertyName("ouroH")] public double? OuroH { get; set; }
        [JsonPropertyName("abatesH")] public double? AbatesH { get; set; }
        [JsonPropertyName("medido")] public bool Medido { get; set; }
        [JsonPropertyName("minutos")] public int Minutos { get; set; }
        [JsonPropertyName("bate")] public double? Bate { get; set; }
        [JsonPropertyName("shinies")] public int Shinies { get; set; }
        /// <summary>Tempo médio de um abate ao próximo, em segundos (medido ou estimado).</summary>
        [JsonPropertyName("segAbate")] public double? SegAbate { get; set; }
        [JsonPropertyName("mortesH")] public double? MortesH { get; set; }
        /// <summary>Risco de morte: "baixo", "medio", "alto" ou null (sem dado).</summary>
        [JsonPropertyName("risco")] public string Risco { get; set; }
        /// <summary>De onde saiu o risco: "medido", "estimado" (Analyser do jogo) ou "tipos" (matchup).</summary>
        [JsonPropertyName("riscoFonte")] public string RiscoFonte { get; set; }

        // ── do motor do /hunt do Pro; null na edição gratuita ──
        /// <summary>Tempo médio para o pokémon ativo derrubar um selvagem da hunt, em segundos.</summary>
        [JsonPropertyName("segMatar")] public double? SegMatar { get; set; }
        /// <summary>Chance (0–100) de o pokémon ativo morrer, pelo dano que leva enquanto derruba um selvagem.</summary>
        [JsonPropertyName("riscoPct")] public double? RiscoPct { get; set; }
        /// <summary>Chance de captura por arremesso (%), média da hunt, com a bola e os boosts.</summary>
        [JsonPropertyName("capturaPct")] public double? CapturaPct { get; set; }
        /// <summary>Chance de shiny por arremesso (%), com os boosts (0 na Outland).</summary>
        [JsonPropertyName("shinyPct")] public double? ShinyPct { get; set; }
        /// <summary>Horas, em média, até aparecer um shiny (um arremesso por corpo).</summary>
        [JsonPropertyName("horasShiny")] public double? HorasShiny { get; set; }
        /// <summary>Horas, em média, até capturar um shiny.</summary>
        [JsonPropertyName("horasShinyCap")] public double? HorasShinyCap { get; set; }
        /// <summary>Espécies da hunt que levam ×4 do golpe do ativo, e o peso delas no spawn (%).</summary>
        [JsonPropertyName("x4")] public List<string> X4 { get; set; }
        [JsonPropertyName("pctX4")] public double? PctX4 { get; set; }
    }

    /// <summary>Tempo até um marco de nível do pokémon ativo (+100, +500, +1.000), seguindo a melhor hunt liberada.</summary>
    public class MarcoNivel
    {
        [JsonPropertyName("mais")] public int Mais { get; set; }
        [JsonPropertyName("nivel")] public int Nivel { get; set; }
        [JsonPropertyName("horas")] public double? Horas { get; set; }
        [JsonPropertyName("hunts")] public List<string> Hunts { get; set; }
    }

    /// <summary>
    /// Ranking das hunts por objetivo: "xp" (XP do treinador por hora), "ouro" (ouro por hora) ou "shiny"
    /// (mais encontros por hora = mais chances de shiny; desempata pelos shinies que a conta já pegou ali).
    /// </summary>
    public static class RankingHunts
    {
        public static readonly string[] Objetivos = { "xp", "ouro", "shiny" };

        /// <summary>As listas que a tela mostra (o ×4 é só para ver, não é objetivo da troca automática).</summary>
        public static readonly string[] Vistas = { "xp", "ouro", "shiny", "x4" };

        /// <summary>Ganho mínimo para trocar sozinho (evita ficar pulando entre hunts parecidas).</summary>
        public const double GanhoMinimo = 0.10;

        public static double Valor(HuntInfo h, string objetivo)
        {
            switch (objetivo)
            {
                case "ouro": return h.OuroH ?? 0;
                // com o motor: menos horas até capturar um shiny = melhor; sem ele, mais encontros por hora
                case "shiny": return h.HorasShinyCap > 0 ? 1e6 / h.HorasShinyCap.Value : (h.AbatesH ?? 0) + h.Shinies * 0.001;
                // ×4: as hunts com selvagens fracos ×4 ao ativo, pela fatia do spawn e depois pelo XP
                case "x4": return (h.PctX4 ?? 0) > 0 ? (h.PctX4.Value * 1e9 + (h.XpH ?? 0) / 1e3) : 0;
                default: return h.XpH ?? 0;
            }
        }

        public static List<HuntInfo> Ordenar(IEnumerable<HuntInfo> lista, string objetivo) =>
            (lista ?? new HuntInfo[0]).Where(h => Valor(h, objetivo) > 0)
                .OrderByDescending(h => Valor(h, objetivo)).ThenBy(h => h.Nivel).ToList();

        /// <summary>
        /// Para onde trocar (ou null para ficar): a melhor hunt pelo objetivo, se for outra e render pelo menos
        /// 10% a mais que a atual (ou se a atual não estiver entre as liberadas/medidas). Hunt com risco de
        /// morte alto nunca é escolhida sozinha.
        /// </summary>
        public static HuntInfo Trocar(IEnumerable<HuntInfo> lista, string objetivo, string atual)
        {
            if (!Objetivos.Contains(objetivo)) return null;
            var ord = Ordenar(lista, objetivo);
            var seguras = ord.Where(h => h.Risco != "alto").ToList();
            if (seguras.Count == 0) return null;
            var melhor = seguras[0];
            if (melhor.Slug == atual) return null;
            var aqui = ord.FirstOrDefault(h => h.Slug == atual);
            if (aqui == null || aqui.Risco == "alto") return melhor; // atual fora da lista ou matando: sai
            return Valor(melhor, objetivo) >= Valor(aqui, objetivo) * (1 + GanhoMinimo) ? melhor : null;
        }
    }
}
