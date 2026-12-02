using System;
using System.Collections.Generic;
using System.Text;
using System.Text.Json.Serialization;
using System.Text.RegularExpressions;

namespace MultiDeck.Regras
{
    /// <summary>Streamer oficial do jogo que está no ar.</summary>
    public class Oficial
    {
        [JsonPropertyName("canal")] public string Canal { get; set; } = "";
        [JsonPropertyName("nome")] public string Nome { get; set; } = "";
    }

    /// <summary>O que o jogo informa sobre uma plataforma: quem está no ar e quais oficiais estão fora.</summary>
    public class Situacao
    {
        [JsonPropertyName("noAr")] public List<Oficial> NoAr { get; set; } = new List<Oficial>();
        [JsonPropertyName("fora")] public List<string> Fora { get; set; } = new List<string>();
    }

    /// <summary>Decide a live de cada vaga. Guarda há quanto tempo cada vaga está com o canal fora do ar.</summary>
    public class Escolhedor
    {
        public List<string> Preferidos = new List<string>();
        public TimeSpan Tolerancia = TimeSpan.FromSeconds(60);
        readonly Dictionary<string, DateTime> offline = new Dictionary<string, DateTime>();

        /// <summary>
        /// Canal novo para a vaga (ou "" para não mexer) e o motivo: "vaga vazia", "preferido no ar" ou
        /// "saiu do ar". evitar = canais proibidos (a outra vaga do mesmo site na mesma conta).
        /// </summary>
        public (string canal, string motivo) Decidir(string vaga, string canal, IEnumerable<string> evitar, Situacao x, DateTime agora)
        {
            if (x == null) return ("", "");
            var proibido = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
            foreach (var c in evitar ?? new string[0]) if (!string.IsNullOrEmpty(c)) proibido.Add(c);
            string melhor = "", primeiro = "";
            int melhorPos = int.MaxValue;
            foreach (var o in x.NoAr)
            {
                var c = o.Canal ?? "";
                if (c == "" || proibido.Contains(c) || !CanalValido(c)) continue;
                if (primeiro == "") primeiro = c;
                int p = PosPreferido(c, o.Nome);
                if (p >= 0 && p < melhorPos) { melhor = c; melhorPos = p; }
            }
            var escolha = melhor != "" ? melhor : primeiro;
            if (string.IsNullOrEmpty(canal))
            {
                offline.Remove(vaga);
                return (escolha, "vaga vazia");
            }
            foreach (var o in x.NoAr)
            {
                if (string.Equals(o.Canal, canal, StringComparison.OrdinalIgnoreCase))
                {
                    offline.Remove(vaga);
                    int atual = PosPreferido(o.Canal, o.Nome);
                    if (melhor != "" && (atual < 0 || melhorPos < atual)) return (melhor, "preferido no ar");
                    return ("", "");
                }
            }
            bool oficial = false;
            foreach (var f in x.Fora) oficial |= string.Equals(f, canal, StringComparison.OrdinalIgnoreCase);
            if (!oficial)
            {
                offline.Remove(vaga);
                return ("", "");
            }
            if (!offline.TryGetValue(vaga, out var desde))
            {
                offline[vaga] = agora;
                return ("", "");
            }
            if (agora - desde < Tolerancia || escolha == "") return ("", "");
            offline.Remove(vaga);
            return (escolha, "saiu do ar");
        }

        int PosPreferido(string canal, string nome)
        {
            string c = Texto.Normalizar(canal), n = Texto.Normalizar(nome);
            for (int k = 0; k < Preferidos.Count; k++)
            {
                var t = Texto.Normalizar(Preferidos[k]);
                if (t == "") continue;
                if (c == t || n == t || (t.Length >= 4 && (c.StartsWith(t) || n.StartsWith(t)))) return k;
            }
            return -1;
        }

        static readonly Regex reCanal = new Regex(@"^[A-Za-z0-9_\-]{2,40}$");

        /// <summary>O texto pode ser nome de canal da Twitch/Kick?</summary>
        public static bool CanalValido(string c) => c != null && reCanal.IsMatch(c);
    }

    public static class Texto
    {
        /// <summary>Tira acento e tudo que não for letra/número: "Biscoitão" → "biscoitao".</summary>
        public static string Normalizar(string s)
        {
            if (string.IsNullOrEmpty(s)) return "";
            const string de = "áàâãäéêèíîóôõöúüçñ", para = "aaaaaeeeiioooouucn";
            var b = new StringBuilder();
            foreach (var r0 in s.ToLowerInvariant())
            {
                var r = r0;
                int i = de.IndexOf(r);
                if (i >= 0) r = para[i];
                if ((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) b.Append(r);
            }
            return b.ToString();
        }
    }

    public static class Contas
    {
        /// <summary>A conta principal é a do primeiro cartão da barra (a de menor posição em ordem[conta]).</summary>
        public static int Principal(IList<int> ordem)
        {
            int p = 0;
            for (int i = 1; i < ordem.Count; i++) if (ordem[i] < ordem[p]) p = i;
            return p;
        }
    }

    public static class Processos
    {
        /// <summary>
        /// O processo raiz e todos os que nasceram dele (filhos, netos…), a partir do mapa pid → pai. Serve para
        /// somar a memória do programa e dos navegadores embutidos dele.
        /// </summary>
        public static List<uint> Descendentes(IDictionary<uint, uint> pai, uint raiz)
        {
            var filhos = new Dictionary<uint, List<uint>>();
            foreach (var kv in pai)
            {
                if (kv.Key == kv.Value) continue;
                if (!filhos.TryGetValue(kv.Value, out var l)) filhos[kv.Value] = l = new List<uint>();
                l.Add(kv.Key);
            }
            var out_ = new List<uint> { raiz };
            var visto = new HashSet<uint> { raiz };
            for (int k = 0; k < out_.Count; k++)
                if (filhos.TryGetValue(out_[k], out var fs))
                    foreach (var f in fs) if (visto.Add(f)) out_.Add(f);
            return out_;
        }
    }
}
