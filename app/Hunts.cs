using System;
using System.Collections.Generic;
using System.Linq;
using System.Text.Json;
using System.Text.Json.Nodes;
using MultiDeck.Regras;

namespace MultiDeck
{
    /// <summary>
    /// Ranking de hunts por conta (botão 🗺 Hunts da barra). A página de cada conta manda as hunts liberadas
    /// com o XP/ouro/abates por hora (medido ou estimado pelo Hunt Analyser do jogo); aqui fica o objetivo de
    /// cada conta e, com o automático ligado, a troca para a melhor hunt (no máximo a cada 15 min).
    /// </summary>
    internal static class Hunts
    {
        class Dados
        {
            public string Atual, Ativo;
            public int Nivel;
            public List<HuntInfo> Lista = new List<HuntInfo>();
            public List<MarcoNivel> Marcos;
            public bool Motor;
            public int? AtivoNivel;
            public DateTime Em, TrocouEm;
        }

        static readonly Dados[] dados = Enumerable.Range(0, Produto.NumContas).Select(_ => new Dados()).ToArray();
        static readonly TimeSpan IntervaloTroca = TimeSpan.FromMinutes(15);

        /// <summary>Scripts da página de cada conta: o motor do Pro (contas do /hunt) antes do hunts.js.</summary>
        public static IEnumerable<string> Scripts()
        {
            yield return Recursos.Texto("web/hunts.js");
        }

        public static void Sincronizar(Janela j, Conta ct) { }

        public static void Giro(Janela j) { }

        public static bool Mensagem(Janela j, Conta ct, string tipo, JsonObject o, string texto)
        {
            if (tipo != "hunts") return false;
            var d = dados[ct.I];
            try { d.Lista = o["lista"]?.Deserialize<List<HuntInfo>>() ?? new List<HuntInfo>(); } catch { d.Lista = new List<HuntInfo>(); }
            d.Atual = o["atual"] is JsonValue a && a.TryGetValue<string>(out var s) ? s : null;
            d.Ativo = o["ativo"] is JsonValue b && b.TryGetValue<string>(out var t) ? t : null;
            d.Nivel = o["nivel"] is JsonValue n && n.TryGetValue<double>(out var x) ? (int)x : 0;
            d.Motor = o["motor"] is JsonValue mv && mv.TryGetValue<bool>(out var tem) && tem;
            try { d.Marcos = o["marcos"]?.Deserialize<List<MarcoNivel>>(); } catch { d.Marcos = null; }
            d.AtivoNivel = o["ativoNivel"] is JsonValue an && an.TryGetValue<double>(out var y) ? (int?)y : null;
            d.Em = DateTime.Now;
            TrocarSePreciso(j, ct);
            return true;
        }

        static void TrocarSePreciso(Janela j, Conta ct)
        {
            var d = dados[ct.I];
            var obj = Cfg.C.HuntsObjetivo[ct.I];
            if (!Cfg.C.HuntsAuto[ct.I] || obj == "" || ct.Rel?.Conectado != true) return;
            if (DateTime.Now - d.TrocouEm < IntervaloTroca) return;
            var nova = RankingHunts.Trocar(d.Lista, obj, d.Atual);
            if (nova == null) return;
            var aqui = d.Lista.FirstOrDefault(h => h.Slug == d.Atual);
            var antes = aqui?.Nome ?? d.Atual ?? "nenhuma";
            var porque = aqui?.Risco == "alto" ? "risco de morte alto onde estava" : "melhor em " + Rotulo(obj);
            d.TrocouEm = DateTime.Now;
            Ir(ct, nova.Slug);
            Log.Escrever($"conta {ct.I + 1}: hunts automático ({obj}): {antes} → {nova.Nome} ({porque})");
            j.AvisarBarra($"{Cfg.C.Nomes[ct.I]}: troquei de {antes} para {nova.Nome} ({porque}).");
        }

        static string Rotulo(string obj) => obj == "ouro" ? "ouro" : obj == "shiny" ? "chance de shiny" : "XP";

        static void Ir(Conta ct, string slug) =>
            ct.Eval("window.__pimHunts && window.__pimHunts.ir(" + Janela.Js(slug) + ")");

        public static bool Comando(Janela j, ComandoBarra c)
        {
            var ct = j.ContaDe(c.I);
            switch (c.Cmd)
            {
                case "huntsObjetivo":
                    if (ct == null) return true;
                    Cfg.C.HuntsObjetivo[c.I] = RankingHunts.Objetivos.Contains(c.Nome) ? c.Nome : "";
                    Cfg.Salvar();
                    dados[c.I].TrocouEm = default(DateTime);
                    TrocarSePreciso(j, ct);
                    break;
                case "huntsAuto":
                    if (ct == null) return true;
                    Cfg.C.HuntsAuto[c.I] = c.On;
                    Cfg.Salvar();
                    dados[c.I].TrocouEm = default(DateTime);
                    TrocarSePreciso(j, ct);
                    break;
                case "huntsIr":
                    if (ct?.Web != null && !string.IsNullOrEmpty(c.Canal) && c.Canal.Length <= 80) Ir(ct, c.Canal);
                    break;
                case "huntsAtualizar":
                    ct?.Eval("window.__pimHunts && window.__pimHunts.atualizar()");
                    break;
                default:
                    return false;
            }
            j.EnviarEstado();
            return true;
        }

        public static Dictionary<string, JsonNode> Estado(Janela j)
        {
            var l = new JsonArray();
            for (int i = 0; i < Produto.NumContas; i++)
            {
                var d = dados[i];
                var obj = Cfg.C.HuntsObjetivo[i];
                var porObj = new JsonObject();
                foreach (var o in RankingHunts.Vistas)
                    porObj[o] = JsonSerializer.SerializeToNode(RankingHunts.Ordenar(d.Lista, o).Take(8).ToList());
                l.Add(new JsonObject
                {
                    ["i"] = i, ["atual"] = d.Atual, ["ativo"] = d.Ativo, ["nivel"] = d.Nivel, ["objetivo"] = obj,
                    ["auto"] = Cfg.C.HuntsAuto[i], ["tem"] = d.Lista.Count > 0, ["top"] = porObj,
                    ["atualInfo"] = JsonSerializer.SerializeToNode(d.Lista.FirstOrDefault(h => h.Slug == d.Atual)),
                    ["motor"] = d.Motor, ["ativoNivel"] = d.AtivoNivel, ["marcos"] = JsonSerializer.SerializeToNode(d.Marcos),
                });
            }
            return new Dictionary<string, JsonNode> { ["hunts"] = l };
        }
    }
}
