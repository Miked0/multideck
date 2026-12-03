using System;
using System.Collections.Generic;
using System.Drawing;
using System.Linq;
using System.Text.Json;
using System.Text.Json.Nodes;
using System.Text.Json.Serialization;

namespace MultiDeck
{
    /// <summary>Pedido da barra (web/barra.html).</summary>
    public class ComandoBarra
    {
        [JsonPropertyName("cmd")] public string Cmd { get; set; } = "";
        [JsonPropertyName("i")] public int I { get; set; }
        [JsonPropertyName("on")] public bool On { get; set; }
        [JsonPropertyName("nome")] public string Nome { get; set; }
        [JsonPropertyName("ordem")] public int[] Ordem { get; set; }
        [JsonPropertyName("cfg")] public JsonNode Cfg { get; set; }
        [JsonPropertyName("acao")] public string Acao { get; set; }
        [JsonPropertyName("plataforma")] public string Plat { get; set; }
        [JsonPropertyName("canal")] public string Canal { get; set; }
        [JsonPropertyName("radar")] public JsonNode Radar { get; set; }
        [JsonPropertyName("valor")] public int Valor { get; set; }
        [JsonPropertyName("aceite")] public string Aceite { get; set; }
    }

    public partial class Janela
    {
        bool iniciouAoAbrir;
        string ultimoEstadoBarra = "";
        Ret caixaModal; // caixa da tela aberta na barra, em pixels; W == 0 = ainda não chegou

        public bool BarraPronta => barraPronta;

        public void EvalBarra(string js)
        {
            try { barra?.CoreWebView2?.ExecuteScriptAsync(js); } catch (Exception e) { Log.Escrever("barra: " + e.Message); }
        }

        /// <summary>Aviso curto na barra.</summary>
        public void AvisarBarra(string texto)
        {
            if (barraPronta) EvalBarra("window.pimAviso && window.pimAviso(" + Js(texto) + ")");
        }

        /// <summary>
        /// Telas da barra (Radar, opções, celular…) abrem como janela flutuante: o painel da barra cresce para a
        /// janela toda, recortado só na faixa de cima e na caixa da tela. Fora dela as contas continuam aparecendo.
        /// </summary>
        void RecortarBarra(int W)
        {
            if (!modal) { barraPn.Region = null; return; }
            var rg = new Region(new Rectangle(0, 0, W, AlturaBarra));
            if (caixaModal.W > 0 && caixaModal.H > 0) rg.Union(new Rectangle(caixaModal.X, caixaModal.Y, caixaModal.W, caixaModal.H));
            barraPn.Region = rg;
        }

        async void IniciarContasAoAbrir()
        {
            // liga todas as contas, uma de cada vez, na ordem da barra
            foreach (var ct in Ordenadas())
                if (ct.Web == null && !ct.Carregando) await Mostrar(ct.I);
        }

        void ComandoDaBarra(string texto)
        {
            ComandoBarra c;
            try { c = JsonSerializer.Deserialize<ComandoBarra>(texto); } catch { return; }
            if (c == null) return;
            bool valida = c.I >= 0 && c.I < N;
            if (Radar.Comando(this, c)) return;
            if (Hunts.Comando(this, c)) return;
            switch (c.Cmd)
            {
                case "pronta":
                    barraPronta = true;
                    ultimoEstadoBarra = ""; // barra nova (ou recarregada): precisa do estado inteiro
                    if (!iniciouAoAbrir) { iniciouAoAbrir = true; IniciarContasAoAbrir(); }
                    break;
                case "modal":
                    modal = c.On;
                    if (!modal) caixaModal = default(Ret);
                    Organizar();
                    break;
                case "modalCaixa": // retângulo da caixa da tela aberta, já em pixels físicos
                    if (modal && c.Ordem?.Length == 4)
                    {
                        caixaModal = new Ret(c.Ordem[0], c.Ordem[1], c.Ordem[2], c.Ordem[3]);
                        RecortarBarra(ClientSize.Width);
                    }
                    return;
                case "alternar":
                    if (valida) Alternar(c.I);
                    break;
                case "live":
                    if (valida)
                    {
                        if (c.Acao == "definir") DefinirLive(c.I, c.Plat ?? "", c.Canal ?? "");
                        else if (c.Acao == "login") LoginLive(c.I, c.Plat ?? "");
                    }
                    break;
                case "lives":
                    DefinirModoLives(c.On);
                    break;
                case "livesPreferidos":
                    var l = (c.Canal ?? "").Split(',').Select(x => x.Trim()).Where(x => x != "").Take(12).ToArray();
                    Cfg.C.LivesPreferidos = l.Length > 0 ? l : null;
                    Cfg.Salvar();
                    break;
                case "livesResgate":
                    if (c.Canal == "xp" || c.Canal == "captura" || c.Canal == "shiny" || c.Canal == "nao")
                    {
                        Cfg.C.LivesResgate = c.Canal;
                        Cfg.Salvar();
                        AvisarBarra("Resgate automático: vale para as lives abertas a partir de agora (as que já estão rodando recarregam).");
                        RecarregarQuadros();
                    }
                    break;
                case "livesSemVideo":
                    Cfg.C.LivesComVideo = !c.On;
                    Cfg.Salvar();
                    RecarregarQuadros();
                    break;
                case "autoLives":
                    Cfg.C.AutoLivesDesligado = !c.On;
                    Cfg.Salvar();
                    break;
                case "celular": // tela 📱 Celular
                    ComandoCelular(c.Acao, c.On, c.Valor);
                    break;
                case "foco": // compatibilidade: foco numa conta = selecionar + layout foco
                    if (c.I < 0) Cfg.C.Layout = "grade";
                    else if (valida) { Cfg.C.Sel = c.I; Cfg.C.Layout = "foco"; }
                    AplicarLayout();
                    break;
                case "layout":
                    if (c.Nome == "grade" || c.Nome == "colunas" || c.Nome == "foco") { Cfg.C.Layout = c.Nome; AplicarLayout(); }
                    break;
                case "selecionar":
                    if (valida) { Cfg.C.Sel = c.I; AplicarLayout(); }
                    break;
                case "zoom":
                    if (c.Valor >= 50 && c.Valor <= 200)
                    {
                        Cfg.C.Zoom = c.Valor;
                        Cfg.Salvar();
                        foreach (var ct in contas) Sincronizar(ct);
                    }
                    break;
                case "mudo":
                    if (valida) { Cfg.C.Mudo[c.I] = c.On; Cfg.Salvar(); Sincronizar(contas[c.I]); }
                    break;
                case "ligar":
                    if (valida) { if (c.On) _ = Mostrar(c.I); else Desligar(c.I); }
                    break;
                case "recarregar":
                    if (valida && contas[c.I].Web != null) { contas[c.I].Rel = null; contas[c.I].Eval("location.reload()"); }
                    break;
                case "renomear":
                    var n = (c.Nome ?? "").Trim();
                    if (valida && n != "")
                    {
                        Cfg.C.Nomes[c.I] = n.Length > 24 ? n.Substring(0, 24) : n;
                        Cfg.Salvar();
                    }
                    break;
                case "ordem":
                    if (c.Ordem?.Length == N && c.Ordem.All(i => i >= 0 && i < N) && c.Ordem.Distinct().Count() == N)
                    {
                        for (int pos = 0; pos < N; pos++) Cfg.C.Ordem[c.Ordem[pos]] = pos;
                        Cfg.Salvar();
                        Organizar();
                    }
                    break;
                case "recompra":
                    if (valida && c.Cfg != null)
                    {
                        Cfg.C.Recompra[c.I] = c.Cfg;
                        Cfg.Salvar();
                        contas[c.I].Eval("window.__pim && window.__pim.recompra(" + c.Cfg.ToJsonString() + ")");
                    }
                    break;
                case "eco":
                    eco = c.On;
                    break;
                case "ultra":
                    Cfg.C.Ultra = c.On;
                    Cfg.Salvar();
                    foreach (var ct in contas) { ct.UltraEm = default(DateTime); Sincronizar(ct); }
                    break;
                case "reduzir":
                    Cfg.C.Reduzir = c.On;
                    Cfg.Salvar();
                    foreach (var ct in contas) Sincronizar(ct);
                    break;
            }
            EnviarEstado();
        }

        /// <summary>Liga o layout escolhido: no "foco" só a conta selecionada aparece (as outras seguem rodando).</summary>
        public void AplicarLayout()
        {
            if (Cfg.C.Sel < 0 || Cfg.C.Sel >= N) Cfg.C.Sel = Cfg.Principal();
            if (Cfg.C.Layout == "foco")
            {
                foco = Cfg.C.Sel;
                if (contas[foco].Web == null || !contas[foco].Aberta) _ = Mostrar(foco);
            }
            else foco = -1;
            Cfg.Salvar();
            Organizar();
            EnviarEstado();
        }

        /// <summary>Manda para a barra o retrato de tudo (só quando algo mudou).</summary>
        public void EnviarEstado()
        {
            if (!barraPronta || barra == null) return;
            var lista = new JsonArray();
            foreach (var ct in contas)
            {
                var o = new JsonObject
                {
                    ["i"] = ct.I, ["nome"] = Cfg.C.Nomes[ct.I], ["ordem"] = Cfg.C.Ordem[ct.I],
                    ["aberta"] = ct.Aberta && ct.Web != null, ["ligada"] = ct.Web != null || ct.Carregando,
                    ["web"] = ct.Web != null, ["mudo"] = Cfg.C.Mudo[ct.I],
                    ["inicioMs"] = ct.Inicio == default(DateTime) ? 0 : new DateTimeOffset(ct.Inicio).ToUnixTimeMilliseconds(),
                    ["rel"] = ct.Web != null && ct.RelBruto != null ? JsonNode.Parse(ct.RelBruto) : null,
                    ["recompraCfg"] = Cfg.C.Recompra[ct.I]?.DeepClone(),
                    ["live"] = EstadoLives(ct.I),
                };
                lista.Add(o);
            }
            var e = new JsonObject
            {
                ["contas"] = lista, ["eco"] = eco, ["ultra"] = Cfg.C.Ultra, ["reduzir"] = Cfg.C.Reduzir, ["foco"] = foco,
                ["layout"] = Cfg.LayoutAtual(), ["sel"] = Cfg.C.Sel, ["zoom"] = Cfg.Zoom(),
                ["lives"] = modoLives, ["quadrosLives"] = QuadrosAtivos().Count, ["autoLives"] = !Cfg.C.AutoLivesDesligado,
                ["principal"] = Cfg.Principal(), ["memoriaMB"] = memoriaMB,
                ["livesPreferidos"] = new JsonArray(Preferidos().Select(x => (JsonNode)x).ToArray()),
                ["livesResgate"] = Cfg.C.LivesResgate, ["livesSemVideo"] = !Cfg.C.LivesComVideo,
                ["celular"] = EstadoCelularBarra(), ["produto"] = Produto.Titulo,
            };
            foreach (var kv in Radar.Estado(this)) e[kv.Key] = kv.Value;
            foreach (var kv in Hunts.Estado(this)) e[kv.Key] = kv.Value;
            var dados = e.ToJsonString();
            if (dados == ultimoEstadoBarra) return; // nada mudou: não faz a barra trabalhar à toa
            ultimoEstadoBarra = dados;
            EvalBarra("window.pimAtualizar && window.pimAtualizar(" + dados + ")");
        }
    }
}
