using System;
using System.Collections.Generic;
using System.Net;
using System.Net.Sockets;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;
using System.Text.Json.Serialization;
using System.Text.RegularExpressions;

namespace MultiDeck.Remoto
{
    /// <summary>Celular pareado (o token nunca é guardado, só o hash SHA-256 dele).</summary>
    public class Aparelho
    {
        [JsonPropertyName("nome")] public string Nome { get; set; } = "";
        [JsonPropertyName("hash")] public string Hash { get; set; } = "";
        [JsonPropertyName("desde")] public string Desde { get; set; } = "";
    }

    /// <summary>O que o celular pode mudar no Radar (null = não mexe).</summary>
    public class BotoesRadar
    {
        [JsonPropertyName("on")] public bool? On { get; set; }
        [JsonPropertyName("compraOn")] public bool? CompraOn { get; set; }
        [JsonPropertyName("travado")] public bool? Travado { get; set; }
    }

    /// <summary>Pedido do celular; o programa executa na thread da janela.</summary>
    public class Comando
    {
        [JsonPropertyName("conta")] public int Conta { get; set; }
        [JsonPropertyName("t")] public string T { get; set; } = "";
        [JsonPropertyName("slug")] public string Slug { get; set; }
        [JsonPropertyName("pokemonId")] public long PokemonId { get; set; }
        [JsonPropertyName("campos")] public Dictionary<string, JsonElement> Campos { get; set; }
        [JsonPropertyName("radar")] public BotoesRadar Radar { get; set; }

        /// <summary>Confere o formato; quem decide o que o jogo aceita é a página (jogo.js).</summary>
        public bool Valido()
        {
            if (Conta < 0 || Conta > 3) return false;
            switch (T)
            {
                case "hunt.select": return !string.IsNullOrEmpty(Slug) && Slug.Length <= 80;
                case "team.active": return PokemonId > 0;
                case "auto.set": return Campos != null && Campos.Count > 0 && Campos.Count <= 20;
                case "radar": return Radar != null;
            }
            return false;
        }
    }

    /// <summary>Resposta HTTP já pronta.</summary>
    public class Resposta
    {
        public int Status;
        public string Tipo = "application/json; charset=utf-8";
        public byte[] Corpo = new byte[0];

        public static Resposta Json(int status, object v) =>
            new Resposta { Status = status, Corpo = JsonSerializer.SerializeToUtf8Bytes(v) };
    }

    /// <summary>
    /// Canal entre o app do celular e o programa.
    /// Segurança: só aceita o próprio PC e a rede do Tailscale (100.64.0.0/10 e fd7a:115c:a1e0::/48); a rede
    /// local só se o usuário ligar. Parear exige o código de 6 dígitos (10 min, 5 tentativas) e depois o app usa
    /// um token aleatório, do qual o programa guarda só o hash. Thread-safe.
    /// </summary>
    public class Servidor
    {
        readonly object trava = new object();
        byte[] estado;
        readonly List<Comando> fila = new List<Comando>();
        List<Aparelho> aparelhos = new List<Aparelho>();
        string pin = "";
        DateTime pinAte;
        int tentativas;

        public bool PermitirLAN;
        public byte[] Pagina = new byte[0];
        public Action<List<Aparelho>> AoMudar;
        public Func<DateTime> Agora = () => DateTime.Now;
        public Action<string> Registrar;

        public static readonly TimeSpan ValidadePIN = TimeSpan.FromMinutes(10);
        public const int MaxTentativas = 5;
        const int MaxFila = 50;

        public void DefinirAparelhos(IEnumerable<Aparelho> l) { lock (trava) aparelhos = new List<Aparelho>(l ?? new Aparelho[0]); }
        public List<Aparelho> Aparelhos() { lock (trava) return new List<Aparelho>(aparelhos); }

        /// <summary>Sorteia um código de 6 dígitos válido por 10 min (a barra mostra).</summary>
        public string NovoPIN()
        {
            var b = new byte[4];
            using (var rng = RandomNumberGenerator.Create()) rng.GetBytes(b);
            var n = BitConverter.ToUInt32(b, 0) % 1000000;
            lock (trava)
            {
                pin = n.ToString("000000");
                pinAte = Agora() + ValidadePIN;
                tentativas = 0;
                return pin;
            }
        }

        /// <summary>Código atual e até quando vale ("" se não há ou venceu).</summary>
        public (string pin, DateTime ate) PIN()
        {
            lock (trava) return pin == "" || Agora() > pinAte ? ("", default(DateTime)) : (pin, pinAte);
        }

        public void DefinirEstado(byte[] j) { lock (trava) estado = j; }

        /// <summary>Esvazia a fila (o programa chama a cada segundo).</summary>
        public List<Comando> Comandos()
        {
            lock (trava)
            {
                var l = new List<Comando>(fila);
                fila.Clear();
                return l;
            }
        }

        /// <summary>O próprio PC e o Tailscale sempre; a rede local só com permitirLAN.</summary>
        public static bool OrigemPermitida(IPAddress ip, bool permitirLAN)
        {
            if (ip == null) return false;
            if (ip.IsIPv4MappedToIPv6) ip = ip.MapToIPv4();
            if (IPAddress.IsLoopback(ip)) return true;
            var b = ip.GetAddressBytes();
            if (ip.AddressFamily == AddressFamily.InterNetwork)
            {
                if (b[0] == 100 && (b[1] & 0xC0) == 64) return true; // 100.64.0.0/10
                return permitirLAN && (b[0] == 10 || (b[0] == 172 && (b[1] & 0xF0) == 16) || (b[0] == 192 && b[1] == 168));
            }
            if (b[0] == 0xfd && b[1] == 0x7a && b[2] == 0x11 && b[3] == 0x5c && b[4] == 0xa1 && b[5] == 0xe0) return true;
            return permitirLAN && (b[0] & 0xFE) == 0xFC; // fc00::/7
        }

        public static string HashToken(string t)
        {
            using (var s = SHA256.Create())
            {
                var h = s.ComputeHash(Encoding.UTF8.GetBytes(t));
                var sb = new StringBuilder();
                foreach (var x in h) sb.Append(x.ToString("x2"));
                return sb.ToString();
            }
        }

        static bool Iguais(string a, string b)
        {
            if (a == null || b == null || a.Length != b.Length) return false;
            int d = 0;
            for (int i = 0; i < a.Length; i++) d |= a[i] ^ b[i];
            return d == 0;
        }

        bool Autorizado(IDictionary<string, string> cab)
        {
            cab.TryGetValue("authorization", out var a);
            var t = (a ?? "").Trim();
            if (t.StartsWith("Bearer ")) t = t.Substring(7).Trim();
            if (t.Length < 32) return false;
            var h = HashToken(t);
            lock (trava)
            {
                bool ok = false;
                foreach (var ap in aparelhos) ok |= Iguais(ap.Hash, h);
                return ok;
            }
        }

        static readonly JsonSerializerOptions opcoes = new JsonSerializerOptions { PropertyNameCaseInsensitive = false };

        /// <summary>Atende um pedido: / (tela), POST /api/parear, GET /api/estado, POST /api/cmd.</summary>
        public Resposta Tratar(string metodo, string caminho, IDictionary<string, string> cab, byte[] corpo, IPAddress origem)
        {
            if (!OrigemPermitida(origem, PermitirLAN))
                return new Resposta { Status = 403, Tipo = "text/plain; charset=utf-8", Corpo = Encoding.UTF8.GetBytes("origem não permitida") };
            if (metodo == "OPTIONS") return new Resposta { Status = 204 };
            var q = caminho.IndexOf('?');
            if (q >= 0) caminho = caminho.Substring(0, q);
            switch (caminho)
            {
                case "/":
                case "/index.html":
                    return new Resposta { Status = 200, Tipo = "text/html; charset=utf-8", Corpo = Pagina };
                case "/api/ping":
                    return Resposta.Json(200, new Dictionary<string, object> { ["ok"] = true, ["app"] = Produto.Nome });
                case "/api/parear":
                    return Parear(metodo, corpo);
                case "/api/estado":
                    if (!Autorizado(cab)) return Erro(401, "pareie de novo");
                    byte[] e;
                    lock (trava) e = estado;
                    return new Resposta { Status = 200, Corpo = e ?? Encoding.UTF8.GetBytes("{\"contas\":[]}") };
                case "/api/cmd":
                    if (metodo != "POST") return Erro(405, "use POST");
                    if (!Autorizado(cab)) return Erro(401, "pareie de novo");
                    Comando c = null;
                    try { if (corpo.Length <= 16 << 10) c = JsonSerializer.Deserialize<Comando>(corpo, opcoes); } catch { }
                    if (c == null || !c.Valido()) return Erro(400, "comando inválido");
                    lock (trava)
                    {
                        if (fila.Count >= MaxFila) return Erro(429, "calma: muitos comandos de uma vez");
                        fila.Add(c);
                    }
                    return Resposta.Json(202, new Dictionary<string, bool> { ["ok"] = true });
            }
            return new Resposta { Status = 404, Tipo = "text/plain; charset=utf-8", Corpo = Encoding.UTF8.GetBytes("não encontrado") };
        }

        static Resposta Erro(int status, string msg) => Resposta.Json(status, new Dictionary<string, string> { ["erro"] = msg });

        class PedidoParear
        {
            [JsonPropertyName("pin")] public string Pin { get; set; }
            [JsonPropertyName("nome")] public string Nome { get; set; }
        }

        Resposta Parear(string metodo, byte[] corpo)
        {
            if (metodo != "POST") return Erro(405, "use POST");
            PedidoParear p = null;
            try { if (corpo.Length <= 4 << 10) p = JsonSerializer.Deserialize<PedidoParear>(corpo); } catch { }
            if (p == null) return Erro(400, "pedido inválido");
            string token;
            List<Aparelho> copia;
            string nome;
            lock (trava)
            {
                if (pin == "" || Agora() > pinAte || tentativas >= MaxTentativas)
                    return Erro(403, "código vencido: abra 📱 Celular na barra do PC para gerar outro");
                if (!Iguais((p.Pin ?? "").Trim(), pin))
                {
                    tentativas++;
                    return Erro(403, $"código errado ({MaxTentativas - tentativas} tentativa(s) restante(s))");
                }
                var b = new byte[32];
                using (var rng = RandomNumberGenerator.Create()) rng.GetBytes(b);
                var sb = new StringBuilder();
                foreach (var x in b) sb.Append(x.ToString("x2"));
                token = sb.ToString();
                nome = (p.Nome ?? "").Trim();
                if (nome == "" || nome.Length > 40) nome = "Celular";
                aparelhos.Add(new Aparelho { Nome = nome, Hash = HashToken(token), Desde = Agora().ToString("dd/MM/yyyy HH:mm") });
                pin = ""; // um código, um pareamento
                copia = new List<Aparelho>(aparelhos);
            }
            Registrar?.Invoke("celular pareado: " + nome);
            AoMudar?.Invoke(copia);
            return Resposta.Json(200, new Dictionary<string, string> { ["token"] = token });
        }

        /// <summary>
        /// Aplica no config do Radar só os três botões que o celular pode mexer (ligar o Radar, a compra
        /// automática e a trava). O resto fica como estava.
        /// </summary>
        public static JsonNode AjustarRadar(JsonNode atual, BotoesRadar r)
        {
            var c = atual?.DeepClone() as JsonObject ?? new JsonObject();
            var compra = c["compra"] as JsonObject ?? new JsonObject();
            if (r.On.HasValue) c["on"] = r.On.Value;
            if (r.CompraOn.HasValue) compra["on"] = r.CompraOn.Value;
            if (r.Travado.HasValue) compra["travado"] = r.Travado.Value;
            if (compra.Count > 0 && c["compra"] == null) c["compra"] = compra;
            return c;
        }
    }
}
