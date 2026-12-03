using System;
using System.IO;
using System.Text.Json;
using System.Text.Json.Nodes;
using System.Text.Json.Serialization;
using System.Text.RegularExpressions;
using MultiDeck.Remoto;

namespace MultiDeck
{
    public class LivesConta
    {
        [JsonPropertyName("twitch")] public string Twitch { get; set; } = "";
        [JsonPropertyName("kick")] public string Kick { get; set; } = "";
        [JsonPropertyName("kick2")] public string Kick2 { get; set; } = ""; // segunda live da Kick na mesma conta
    }

    public class ConfigCelular
    {
        [JsonPropertyName("ligado")] public bool Ligado { get; set; }
        [JsonPropertyName("porta")] public int Porta { get; set; }
        [JsonPropertyName("lan")] public bool LAN { get; set; } // aceitar também a rede local
        [JsonPropertyName("aparelhos")] public Aparelho[] Aparelhos { get; set; } = new Aparelho[0];
    }

    /// <summary>Configuração salva (mesmo formato do config.json da versão em Go).</summary>
    public class Configuracao
    {
        const int N = Produto.NumContas;
        [JsonPropertyName("nomes")] public string[] Nomes { get; set; } = new string[N];
        [JsonPropertyName("ordem")] public int[] Ordem { get; set; } = new int[N]; // Ordem[i] = posição da conta i
        [JsonPropertyName("mudo")] public bool[] Mudo { get; set; } = new bool[N];
        [JsonPropertyName("recompra")] public JsonNode[] Recompra { get; set; } = new JsonNode[N];
        [JsonPropertyName("ultra")] public bool Ultra { get; set; }
        [JsonPropertyName("reduzir")] public bool Reduzir { get; set; }
        [JsonPropertyName("hunt")] public bool Hunt { get; set; }
        /// <summary>"grade" (2×2), "colunas" ou "foco" (só a conta selecionada).</summary>
        [JsonPropertyName("layout")] public string Layout { get; set; } = "";
        [JsonPropertyName("sel")] public int Sel { get; set; }
        [JsonPropertyName("zoom")] public int Zoom { get; set; }
        [JsonPropertyName("lives")] public LivesConta[] Lives { get; set; } = new LivesConta[N];
        /// <summary>Conta em que o Google recusou o login: o navegador dela se identifica como o Chrome comum.</summary>
        [JsonPropertyName("uaComum")] public bool[] UAComum { get; set; } = new bool[N];
        [JsonPropertyName("autoLivesDesligado")] public bool AutoLivesDesligado { get; set; }
        [JsonPropertyName("livesPreferidos")] public string[] LivesPreferidos { get; set; }
        /// <summary>Recompensa que os quadros resgatam sozinhos: "xp", "captura", "shiny" ou "nao".</summary>
        [JsonPropertyName("livesResgate")] public string LivesResgate { get; set; } = "";
        /// <summary>Twitch com vídeo (160p) em vez de só áudio.</summary>
        [JsonPropertyName("livesComVideo")] public bool LivesComVideo { get; set; }
        /// <summary>Código de indicação por conta; RefPadrao marca que o padrão já foi aplicado.</summary>
        [JsonPropertyName("ref")] public string[] Ref { get; set; } = new string[N];
        [JsonPropertyName("refPadrao")] public bool RefPadrao { get; set; }
        [JsonPropertyName("celular")] public ConfigCelular Celular { get; set; } = new ConfigCelular();
        /// <summary>Ranking de hunts: o que a conta persegue ("" = nada, "xp", "ouro" ou "shiny") e se troca sozinho.</summary>
        [JsonPropertyName("huntsObjetivo")] public string[] HuntsObjetivo { get; set; } = new string[N];
        [JsonPropertyName("huntsAuto")] public bool[] HuntsAuto { get; set; } = new bool[N];

        /// <summary>Acerta tamanhos e valores vazios (config antigo ou editado à mão).</summary>
        public void Normalizar()
        {
            T[] Ajustar<T>(T[] a) { var b = new T[N]; if (a != null) Array.Copy(a, b, Math.Min(a.Length, N)); return b; }
            Nomes = Ajustar(Nomes); Ordem = Ajustar(Ordem); Mudo = Ajustar(Mudo); Recompra = Ajustar(Recompra);
            Lives = Ajustar(Lives); UAComum = Ajustar(UAComum); Ref = Ajustar(Ref);
            HuntsObjetivo = Ajustar(HuntsObjetivo); HuntsAuto = Ajustar(HuntsAuto);
            for (int i = 0; i < N; i++)
            {
                if (string.IsNullOrWhiteSpace(Nomes[i])) Nomes[i] = $"Conta {i + 1}";
                if (Lives[i] == null) Lives[i] = new LivesConta();
                Ref[i] = Ref[i] ?? "";
                HuntsObjetivo[i] = HuntsObjetivo[i] ?? "";
            }
            // ordem precisa ser uma permutação de 0..N-1
            var visto = new bool[N];
            bool ok = true;
            foreach (var p in Ordem) { if (p < 0 || p >= N || visto[p]) ok = false; else visto[p] = true; }
            if (!ok) for (int i = 0; i < N; i++) Ordem[i] = i;
            if (Celular == null) Celular = new ConfigCelular();
            if (Celular.Aparelhos == null) Celular.Aparelhos = new Aparelho[0];
            if (string.IsNullOrEmpty(LivesResgate)) LivesResgate = "xp";
            Layout = Layout ?? "";
        }
    }

    internal static class Cfg
    {
        public static Configuracao C = new Configuracao();

        public static string PastaBase => Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), Produto.Pasta);
        public static string PastaPerfil(int i) => Path.Combine(PastaBase, $"Conta{i + 1}");
        static string Arquivo => Path.Combine(PastaBase, "config.json");

        static readonly JsonSerializerOptions opcoes = new JsonSerializerOptions
        {
            WriteIndented = true,
            DefaultIgnoreCondition = JsonIgnoreCondition.WhenWritingNull,
            Encoder = System.Text.Encodings.Web.JavaScriptEncoder.UnsafeRelaxedJsonEscaping,
        };

        /// <summary>Código de indicação da conta principal, usado nas alts. Aplicado uma vez só.</summary>
        const string RefDasAlts = "EC3JVF2";

        public static void Carregar()
        {
            MigrarPastaAntiga();
            bool novo = true;
            try
            {
                if (File.Exists(Arquivo))
                {
                    C = JsonSerializer.Deserialize<Configuracao>(File.ReadAllText(Arquivo), opcoes) ?? new Configuracao();
                    novo = false;
                }
            }
            catch (Exception e) { Log.Escrever("config ilegível, começando do zero: " + e.Message); C = new Configuracao(); }
            if (novo) for (int i = 0; i < Produto.NumContas; i++) C.Ordem[i] = i;
            C.Normalizar();
            // as alts não têm lives
            int p = Principal();
            for (int i = 0; i < Produto.NumContas; i++) if (i != p) C.Lives[i] = new LivesConta();
            if (!C.RefPadrao)
            {
                for (int i = 1; i < Produto.NumContas; i++) if (C.Ref[i] == "") C.Ref[i] = RefDasAlts;
                C.RefPadrao = true;
            }
            Salvar();
        }

        /// <summary>Renomeia a pasta da versão antiga (PokeIdle Multi) para a nova, com os logins dentro.</summary>
        static void MigrarPastaAntiga()
        {
            try
            {
                var antiga = Path.Combine(Path.GetDirectoryName(PastaBase), Produto.PastaAntiga);
                if (!Directory.Exists(PastaBase) && Directory.Exists(antiga))
                {
                    Directory.Move(antiga, PastaBase);
                    Log.Escrever("dados da versão antiga movidos de " + antiga);
                }
            }
            catch (Exception e) { Log.Escrever("não consegui mover a pasta antiga: " + e.Message); }
        }

        public static void Salvar()
        {
            try
            {
                Directory.CreateDirectory(PastaBase);
                var tmp = Arquivo + ".tmp";
                File.WriteAllText(tmp, JsonSerializer.Serialize(C, opcoes));
                if (File.Exists(Arquivo)) File.Replace(tmp, Arquivo, null); else File.Move(tmp, Arquivo);
            }
            catch (Exception e) { Log.Escrever("não consegui salvar a configuração: " + e.Message); }
        }

        public static int Principal() => Regras.Contas.Principal(C.Ordem);

        public static string LayoutAtual() => C.Layout == "colunas" || C.Layout == "foco" ? C.Layout : "grade";
        public static int Zoom() => C.Zoom < 50 || C.Zoom > 200 ? 100 : C.Zoom;

        static readonly Regex reRef = new Regex("^[A-Za-z0-9][A-Za-z0-9_-]{1,18}[A-Za-z0-9]$");

        /// <summary>
        /// Guarda o código de indicação no localStorage do jogo (é o que o link ?ref= faz) e preenche o campo
        /// "Alguém te indicou?" (o envio é seu).
        /// </summary>
        public static string ScriptRef(string code)
        {
            if (code == null || !reRef.IsMatch(code)) return "";
            return @"(() => { if (window.top !== window || !/(^|\.)pokeidle\.io$/.test(location.hostname)) return;
  const CODE = '" + code + @"';
  try { if (!localStorage.getItem('pokeidle_ref')) localStorage.setItem('pokeidle_ref', CODE); } catch {}
  setInterval(() => {
    for (const i of document.querySelectorAll('input')) {
      if (i.value || i.dataset.pimRef || !/c[óo]digo (do|del) amigo|friend.?s code/i.test(i.placeholder || '')) continue;
      i.dataset.pimRef = '1'; i.value = CODE; i.dispatchEvent(new Event('input', { bubbles: true }));
    }
  }, 1000);
})();";
        }
    }
}
