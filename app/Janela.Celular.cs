using System;
using System.Collections.Concurrent;
using System.Collections.Generic;
using System.Linq;
using System.Net;
using System.Net.NetworkInformation;
using System.Net.Sockets;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;
using MultiDeck.Remoto;

namespace MultiDeck
{
    /// <summary>
    /// Canal do app do celular: servidor que só atende o próprio PC e o Tailscale; o celular pareado vê o
    /// estado das contas e pede troca de hunt, pokémon ativo, automações e os botões do Radar. Tudo que mexe
    /// nas páginas acontece aqui, na thread da janela (a cada segundo).
    /// </summary>
    public partial class Janela
    {
        const int PortaPadrao = 8787;
        Servidor srvCelular;
        Http httpCelular;
        string erroCelular = "";
        readonly ConcurrentQueue<List<Aparelho>> celularPareou = new ConcurrentQueue<List<Aparelho>>();
        DateTime endCacheEm;
        List<string> endTS = new List<string>(), endLAN = new List<string>();

        static int PortaCelular() => Cfg.C.Celular.Porta >= 1024 && Cfg.C.Celular.Porta <= 65535 ? Cfg.C.Celular.Porta : PortaPadrao;

        void LigarCelular()
        {
            DesligarCelular();
            erroCelular = "";
            var s = new Servidor
            {
                PermitirLAN = Cfg.C.Celular.LAN,
                Pagina = Recursos.Bytes("web/celular.html"),
                Registrar = Log.Escrever,
                AoMudar = l => celularPareou.Enqueue(l),
            };
            s.DefinirAparelhos(Cfg.C.Celular.Aparelhos);
            try
            {
                var h = new Http(s, PortaCelular());
                h.Iniciar();
                srvCelular = s;
                httpCelular = h;
                Log.Escrever($"celular: ouvindo na porta {PortaCelular()} (LAN: {Cfg.C.Celular.LAN})");
            }
            catch (Exception e)
            {
                erroCelular = $"não consegui abrir a porta {PortaCelular()} (outro programa usando?)";
                Log.Escrever("celular: " + e.Message);
            }
        }

        void DesligarCelular()
        {
            httpCelular?.Dispose();
            httpCelular = null;
            srvCelular = null;
        }

        /// <summary>Endereços que o celular pode usar: os do Tailscale e os da rede local (relidos a cada 30 s).</summary>
        (List<string> ts, List<string> lan) EnderecosCelular()
        {
            if (DateTime.Now - endCacheEm < TimeSpan.FromSeconds(30)) return (endTS, endLAN);
            var ts = new List<string>();
            var lan = new List<string>();
            try
            {
                foreach (var ni in NetworkInterface.GetAllNetworkInterfaces())
                {
                    if (ni.OperationalStatus != OperationalStatus.Up) continue;
                    foreach (var a in ni.GetIPProperties().UnicastAddresses)
                    {
                        var ip = a.Address;
                        if (ip.AddressFamily != AddressFamily.InterNetwork || IPAddress.IsLoopback(ip)) continue;
                        var end = $"http://{ip}:{PortaCelular()}/";
                        if (Servidor.OrigemPermitida(ip, false)) ts.Add(end);
                        else if (Servidor.OrigemPermitida(ip, true)) lan.Add(end);
                    }
                }
            }
            catch { }
            endCacheEm = DateTime.Now;
            endTS = ts;
            endLAN = lan;
            return (ts, lan);
        }

        /// <summary>A cada segundo: salva pareamentos, publica o estado e executa os pedidos.</summary>
        void GiroCelular()
        {
            while (celularPareou.TryDequeue(out var l))
            {
                Cfg.C.Celular.Aparelhos = l.ToArray();
                Cfg.Salvar();
                AvisarBarra("📱 Celular pareado: " + l.Last().Nome);
            }
            if (srvCelular == null) return;
            srvCelular.DefinirEstado(EstadoCelular());
            foreach (var c in srvCelular.Comandos()) ExecutarDoCelular(c);
        }

        byte[] EstadoCelular()
        {
            var l = new JsonArray();
            foreach (var ct in Ordenadas())
            {
                var o = new JsonObject { ["i"] = ct.I, ["nome"] = Cfg.C.Nomes[ct.I], ["ligada"] = ct.Web != null };
                if (ct.Web != null)
                {
                    o["rel"] = EnxugarRel(ct.RelBruto);
                    o["jogo"] = ct.RemotoBruto != null ? JsonNode.Parse(ct.RemotoBruto) : null;
                }
                l.Add(o);
            }
            var e = new JsonObject
            {
                ["app"] = Produto.Titulo, ["agora"] = DateTimeOffset.Now.ToUnixTimeMilliseconds(), ["principal"] = Cfg.Principal(), ["contas"] = l,
            };
            foreach (var kv in Radar.EstadoCelular(this)) e[kv.Key] = kv.Value;
            return Encoding.UTF8.GetBytes(e.ToJsonString());
        }

        /// <summary>Do relatório, só o que a tela do celular mostra.</summary>
        static JsonObject EnxugarRel(string bruto)
        {
            if (bruto == null) return null;
            if (!(JsonNode.Parse(bruto) is JsonObject r)) return null;
            var m = new JsonObject();
            foreach (var k in new[] { "conectado", "login", "nick", "ouro", "xpH", "xpMedindo", "nivel", "radar" })
                if (r.TryGetPropertyValue(k, out var v)) m[k] = v?.DeepClone();
            return m;
        }

        void ExecutarDoCelular(Comando c)
        {
            var ct = ContaDe(c.Conta);
            if (ct == null) return;
            if (c.T == "radar") { Radar.DoCelular(this, c); return; }
            if (ct.Web == null) return;
            JsonObject pedido;
            switch (c.T)
            {
                case "hunt.select": pedido = new JsonObject { ["t"] = c.T, ["slug"] = c.Slug }; break;
                case "team.active": pedido = new JsonObject { ["t"] = c.T, ["pokemonId"] = c.PokemonId }; break;
                case "auto.set":
                    var campos = new JsonObject();
                    foreach (var kv in c.Campos) campos[kv.Key] = JsonNode.Parse(kv.Value.GetRawText());
                    pedido = new JsonObject { ["t"] = c.T, ["campos"] = campos };
                    break;
                default: return;
            }
            ct.Eval("window.__pim && window.__pim.remoto && window.__pim.remoto(" + pedido.ToJsonString() + ")");
            Log.Escrever($"celular: {c.T} na conta {Cfg.C.Nomes[c.Conta]}");
        }

        /// <summary>Estado do canal para a tela 📱 Celular da barra.</summary>
        JsonObject EstadoCelularBarra()
        {
            var (ts, lan) = EnderecosCelular();
            var ap = new JsonArray(Cfg.C.Celular.Aparelhos.Select(a => (JsonNode)new JsonObject { ["nome"] = a.Nome, ["desde"] = a.Desde }).ToArray());
            var e = new JsonObject
            {
                ["ligado"] = srvCelular != null, ["porta"] = PortaCelular(), ["lan"] = Cfg.C.Celular.LAN,
                ["tailscale"] = new JsonArray(ts.Select(x => (JsonNode)x).ToArray()),
                ["rede"] = new JsonArray(lan.Select(x => (JsonNode)x).ToArray()),
                ["aparelhos"] = ap, ["erro"] = erroCelular,
            };
            if (srvCelular != null)
            {
                var (p, ate) = srvCelular.PIN();
                if (p != "") { e["pin"] = p; e["pinAte"] = new DateTimeOffset(ate).ToUnixTimeMilliseconds(); }
            }
            return e;
        }

        /// <summary>Pedidos da tela 📱 Celular da barra.</summary>
        void ComandoCelular(string acao, bool on, int valor)
        {
            switch (acao)
            {
                case "ligar":
                    Cfg.C.Celular.Ligado = on;
                    if (on) { LigarCelular(); srvCelular?.NovoPIN(); }
                    else DesligarCelular();
                    break;
                case "lan":
                    Cfg.C.Celular.LAN = on;
                    if (srvCelular != null) LigarCelular();
                    break;
                case "porta":
                    if (valor < 1024 || valor > 65535) return;
                    Cfg.C.Celular.Porta = valor;
                    if (srvCelular != null) LigarCelular();
                    break;
                case "pin":
                    srvCelular?.NovoPIN();
                    break;
                case "revogar":
                    Cfg.C.Celular.Aparelhos = new Aparelho[0];
                    srvCelular?.DefinirAparelhos(null);
                    AvisarBarra("📱 Todos os celulares foram desconectados: pareie de novo para usar.");
                    break;
                default: return;
            }
            Cfg.Salvar();
        }
    }
}
