using System;
using System.Collections.Generic;
using System.Drawing;
using System.IO;
using System.Linq;
using System.Text.Json;
using System.Text.Json.Nodes;
using System.Threading.Tasks;
using System.Windows.Forms;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;
using MultiDeck.Regras;

namespace MultiDeck
{
    /// <summary>O que a página do jogo manda a cada poucos segundos (web/jogo.js).</summary>
    public class Relatorio
    {
        public bool Conectado, Login, Reduzir, Mudo, Hunt, RecompraConfigurada;
        public string Nick = "", Ultra = "";
        public int HeapMB, Zoom;
        public Situacao LivesTwitch, LivesKick;

        public static Relatorio De(JsonObject o)
        {
            bool B(string k) => o[k] is JsonValue v && v.TryGetValue<bool>(out var b) && b;
            string S(string k) => o[k] is JsonValue v && v.TryGetValue<string>(out var s) ? s : "";
            int I(string k) => o[k] is JsonValue v && v.TryGetValue<double>(out var d) ? (int)d : 0;
            Situacao L(string k)
            {
                try { return o["lives"]?[k]?.Deserialize<Situacao>(); } catch { return null; }
            }
            return new Relatorio
            {
                Conectado = B("conectado"), Login = B("login"), Reduzir = B("reduzir"), Mudo = B("mudo"), Hunt = B("hunt"),
                Nick = S("nick"), Ultra = S("ultra"), HeapMB = I("heapMB"), Zoom = I("zoom"),
                RecompraConfigurada = o["recompra"]?["configurada"] is JsonValue rc && rc.TryGetValue<bool>(out var x) && x,
                LivesTwitch = L("twitch"), LivesKick = L("kick"),
            };
        }
    }

    public class Conta
    {
        public int I;
        public Painel Painel;
        public WebView2 Web;
        public bool Aberta, Carregando;
        public DateTime Inicio;
        public string RelBruto;
        public Relatorio Rel;
        public DateTime UltraEm;
        public string RadarJS = ""; // última configuração do Radar mandada à página
        public string RemotoBruto; // hunt, time e automações (para o app do celular)
        public string HuntsBruto; // hunts liberadas e medições (para o ranking de hunts)
        public bool Pronta => Web?.CoreWebView2 != null;

        public void Eval(string js)
        {
            try { Web?.CoreWebView2?.ExecuteScriptAsync(js); } catch (Exception e) { Log.Escrever($"conta {I + 1}: eval: {e.Message}"); }
        }
    }

    /// <summary>A janela do programa: barra em cima, contas e lives embaixo.</summary>
    public partial class Janela : Form
    {
        const int N = Produto.NumContas;
        public static Janela Atual;

        readonly Conta[] contas = new Conta[N];
        readonly Painel barraPn;
        WebView2 barra;
        bool barraPronta;
        bool modal, eco;
        int foco = -1;
        readonly Timer relogio = new Timer { Interval = 1000 };

        float Escala => DeviceDpi / 96f;
        int AlturaBarra => (int)Math.Round(72 * Escala); // duas linhas: ferramentas (40) + status (32)

        public Janela()
        {
            Atual = this;
            Text = Produto.Titulo;
            Icon = Icon.ExtractAssociatedIcon(Application.ExecutablePath);
            BackColor = Color.FromArgb(0x3a, 0x33, 0x50); // as bordas finas entre as telas
            StartPosition = FormStartPosition.WindowsDefaultBounds;
            WindowState = FormWindowState.Maximized;
            DoubleBuffered = true;
            for (int i = 0; i < N; i++)
            {
                contas[i] = new Conta { I = i, Painel = NovoPainel() };
                contas[i].Painel.Aparece = false;
            }
            CriarQuadros();
            barraPn = NovoPainel();
            barraPn.BringToFront();
            relogio.Tick += (s, e) => Protegido("relógio", Tique);
            Resize += (s, e) => Organizar();
            DpiChanged += (s, e) => Organizar();
            FormClosing += (s, e) => { relogio.Stop(); DesligarCelular(); };
        }

        Painel NovoPainel()
        {
            var p = new Painel { Bounds = new Rectangle(0, 0, 10, 10) };
            Controls.Add(p);
            _ = p.Handle; // cria a janela já: o navegador embutido precisa dela mesmo com o painel escondido
            return p;
        }

        protected override void OnHandleCreated(EventArgs e)
        {
            base.OnHandleCreated(e);
            Win32.TituloEscuro(Handle);
        }

        protected override async void OnShown(EventArgs e)
        {
            base.OnShown(e);
            Organizar();
            try
            {
                barra = await Navegador.Criar(barraPn, Path.Combine(Cfg.PastaBase, "Barra"));
                barra.CoreWebView2.WebMessageReceived += (s, a) => Protegido("barra", () => ComandoDaBarra(Texto(a)));
                barra.CoreWebView2.Settings.AreDefaultContextMenusEnabled = false;
                barra.NavigateToString(Recursos.ComFontes(Radar.PaginaBarra(Recursos.Texto("web/barra.html"))));
                Radar.Iniciar(this);
            }
            catch (Exception ex)
            {
                Erro("Não consegui iniciar o navegador embutido (WebView2).\n\n" + ex.Message);
                return;
            }
            if (Cfg.C.Celular.Ligado) LigarCelular();
            relogio.Start();
        }

        static string Texto(CoreWebView2WebMessageReceivedEventArgs a)
        {
            try { return a.TryGetWebMessageAsString(); } catch { return a.WebMessageAsJson; }
        }

        public static void Erro(string texto) =>
            MessageBox.Show(Atual, texto, Produto.Titulo, MessageBoxButtons.OK, MessageBoxIcon.Error);

        public static void Protegido(string onde, Action f)
        {
            try { f(); }
            catch (Exception e) { Log.Escrever($"ERRO em {onde}: {e}"); }
        }

        void Tique()
        {
            foreach (var ct in contas) Sincronizar(ct);
            MedirMemoria();
            ReciclarLives();
            GiroCelular();
            Hunts.Giro(this);
            EnviarEstado();
        }

        // ───────────── contas ─────────────

        public IEnumerable<Conta> Contas => contas;
        public Conta ContaDe(int i) => i >= 0 && i < N ? contas[i] : null;

        public List<Conta> Ordenadas() => contas.OrderBy(c => Cfg.C.Ordem[c.I]).ToList();

        /// <summary>Dispõe as telas: barra em cima; lives numa faixa (aba de lives); contas na área que sobra.</summary>
        public void Organizar()
        {
            if (barraPn == null) return;
            var cli = ClientSize;
            int W = cli.Width, Htotal = cli.Height;
            if (W <= 0 || Htotal <= 0 || WindowState == FormWindowState.Minimized) return;
            int hb = AlturaBarra;
            SuspendLayout();
            barraPn.SetBounds(0, 0, W, modal ? Htotal : hb);
            RecortarBarra(W);
            barraPn.BringToFront();
            int H = Htotal - hb;

            // layout "foco": só a conta selecionada; desligada, mostra as outras até ela voltar
            foco = -1;
            var s = ContaDe(Cfg.C.Sel);
            if (Cfg.C.Layout == "foco" && s != null && (s.Web != null || s.Carregando) && s.Aberta) foco = s.I;

            var area = new Ret(0, hb, W, H);
            if (modoLives && H > 0)
            {
                var lives = Grade.FaixaLives(W, H, hb, QuadrosAtivos().Count, out area, (int)(360 * Escala));
                OrganizarLives(lives);
            }
            else EsconderLives();

            var vis = Ordenadas().Where(c => c.Aberta && (c.Web != null || c.Carregando) && (foco < 0 || c.I == foco)).ToList();
            foreach (var c in contas)
                if (!vis.Contains(c)) c.Painel.Aparece = false; // só esconde: o jogo continua rodando
            if (vis.Count > 0 && area.H > 0)
            {
                var pos = Grade.Disposicao(Cfg.C.Layout, area.W, area.H, area.Y, vis.Count);
                for (int k = 0; k < vis.Count; k++)
                {
                    var r = pos[k];
                    vis[k].Painel.SetBounds(r.X, r.Y, r.W, r.H);
                    vis[k].Painel.Aparece = true;
                }
            }
            ResumeLayout();
        }

        /// <summary>Mostra a conta (liga o navegador dela, se ainda não estiver ligado).</summary>
        public async Task Mostrar(int i)
        {
            var ct = contas[i];
            if (ct.Carregando) return;
            ct.Aberta = true;
            if (ct.Web != null) { Organizar(); return; }
            ct.Carregando = true;
            Organizar();
            WebView2 w;
            try
            {
                Directory.CreateDirectory(Cfg.PastaPerfil(i));
                w = await Navegador.Criar(ct.Painel, Cfg.PastaPerfil(i));
            }
            catch (Exception e)
            {
                ct.Carregando = false;
                ct.Aberta = false;
                Log.Escrever($"conta {i + 1}: navegador não abriu: {e}");
                Erro($"Não consegui iniciar o navegador embutido (WebView2) da {Cfg.C.Nomes[i]}.\n\n{e.Message}");
                Organizar();
                return;
            }
            ct.Carregando = false;
            ct.Web = w;
            ct.Inicio = DateTime.Now;
            ct.Rel = null;
            ct.RelBruto = null;
            ct.RadarJS = "";
            var core = w.CoreWebView2;
            core.WebMessageReceived += (s, a) => Protegido("conta", () => MensagemDaConta(i, Texto(a)));
            if (Cfg.C.UAComum[i]) AplicarUAComum(w);
            var scripts = new List<string> { Recursos.Texto("web/hook.js"), Recursos.Texto("web/xp.js") };
            scripts.AddRange(Radar.Scripts());
            scripts.Add(Recursos.Texto("web/jogo.js"));
            scripts.AddRange(Hunts.Scripts());
            scripts.Add(Recursos.Texto("web/google.js"));
            var r = Cfg.ScriptRef(Cfg.C.Ref[i]);
            if (r != "") scripts.Add(r);
            foreach (var js in scripts) if (!string.IsNullOrEmpty(js)) await core.AddScriptToExecuteOnDocumentCreatedAsync(js);
            core.Navigate(Produto.UrlJogo);
            Organizar();
            EnviarEstado();
        }

        void Alternar(int i)
        {
            var ct = contas[i];
            if (ct.Web == null || !ct.Aberta) { _ = Mostrar(i); return; }
            ct.Aberta = false; // só esconde: a conta continua logada e rodando
            Organizar();
        }

        /// <summary>Fecha o navegador da conta de verdade (libera memória); o login continua salvo.</summary>
        void Desligar(int i)
        {
            var ct = contas[i];
            if (ct.Web == null) return;
            FecharLivesDaConta(i);
            Navegador.Fechar(ct.Web);
            ct.Web = null;
            ct.Aberta = false;
            ct.Rel = null;
            ct.RelBruto = null;
            ct.Inicio = default(DateTime);
            if (foco == i) foco = -1;
            Organizar();
        }

        /// <summary>Traz a janela para a frente sem tirá-la do maximizado.</summary>
        public void TrazerParaFrente()
        {
            if (WindowState == FormWindowState.Minimized) WindowState = FormWindowState.Maximized;
            Show();
            Activate();
            Win32.SetForegroundWindow(Handle);
        }

        /// <summary>Deixa a conta visível (e selecionada, no layout foco).</summary>
        public void MostrarConta(int i)
        {
            if (!contas[i].Aberta) Alternar(i);
            if (Cfg.C.Layout == "foco" && Cfg.C.Sel != i) { Cfg.C.Sel = i; AplicarLayout(); }
        }

        /// <summary>O Google às vezes recusa login em navegador embutido: a conta passa a se identificar como o Chrome comum.</summary>
        static void AplicarUAComum(WebView2 w)
        {
            try
            {
                var st = w.CoreWebView2.Settings;
                var ua = st.UserAgent ?? "";
                int k = ua.IndexOf(" Edg/", StringComparison.Ordinal);
                if (k >= 0) st.UserAgent = ua.Substring(0, k);
            }
            catch (Exception e) { Log.Escrever("não consegui trocar o user agent: " + e.Message); }
        }

        void GoogleRecusou(int i)
        {
            var ct = contas[i];
            if (ct.Web == null) return;
            if (!Cfg.C.UAComum[i])
            {
                Cfg.C.UAComum[i] = true;
                Cfg.Salvar();
                AplicarUAComum(ct.Web);
                ct.Web.CoreWebView2.Navigate(Produto.UrlJogo);
                AvisarBarra(Cfg.C.Nomes[i] + ": o Google recusou o login. Ajustei o navegador desta conta; clique em Google de novo.");
                Log.Escrever($"conta {i + 1}: Google recusou o login; user agent ajustado");
                return;
            }
            AvisarBarra(Cfg.C.Nomes[i] + ": o Google recusou de novo. Entre pelo Discord ou com e-mail e senha do jogo nesta conta.");
        }

        /// <summary>Deixa a página igual ao que o programa quer (vale também depois que o jogo recarrega sozinho).</summary>
        public void Sincronizar(Conta ct)
        {
            if (ct?.Web == null || ct.Rel == null) return;
            var r = ct.Rel;
            Radar.Sincronizar(this, ct);
            if (r.Reduzir != Cfg.C.Reduzir) { ct.Eval($"window.__pim && window.__pim.reduzir({Js(Cfg.C.Reduzir)})"); r.Reduzir = Cfg.C.Reduzir; }
            int z = Cfg.Zoom();
            if (r.Zoom != z) { ct.Eval($"window.__pim && window.__pim.zoom && window.__pim.zoom({z})"); r.Zoom = z; }
            if (r.Mudo != Cfg.C.Mudo[ct.I]) { ct.Eval($"window.__pim && window.__pim.mudo({Js(Cfg.C.Mudo[ct.I])})"); r.Mudo = Cfg.C.Mudo[ct.I]; }
            if (DateTime.Now - ct.UltraEm > TimeSpan.FromSeconds(20))
            {
                bool ligar = Cfg.C.Ultra && (r.Ultra == "normal" || r.Ultra == "fora");
                bool desligar = !Cfg.C.Ultra && (r.Ultra == "ligado" || r.Ultra == "escolhido");
                if (ligar || desligar)
                {
                    ct.Eval($"window.__pim && window.__pim.ultra({Js(Cfg.C.Ultra)})");
                    ct.UltraEm = DateTime.Now;
                }
            }
            var rc = Cfg.C.Recompra[ct.I];
            if (rc != null && !r.RecompraConfigurada)
            {
                ct.Eval("window.__pim && window.__pim.recompra(" + rc.ToJsonString() + ")");
                r.RecompraConfigurada = true; // até o próximo relatório confirmar
            }
            Hunts.Sincronizar(this, ct);
        }

        public static string Js(bool b) => b ? "true" : "false";
        public static string Js(string s) => JsonSerializer.Serialize(s);

        // ───────────── mensagens das contas ─────────────

        void MensagemDaConta(int i, string texto)
        {
            var ct = contas[i];
            JsonObject o;
            try { o = JsonNode.Parse(texto) as JsonObject; } catch { return; }
            if (o == null) return;
            var tipo = o["tipo"]?.GetValue<string>() ?? "";
            if (Radar.Mensagem(this, i, tipo, texto)) return;
            if (Hunts.Mensagem(this, ct, tipo, o, texto)) return;
            switch (tipo)
            {
                case "relatorio":
                    ct.Rel = Relatorio.De(o);
                    ct.RelBruto = texto;
                    Sincronizar(ct);
                    AutoLive(i, ct.Rel);
                    _ = GarantirLivesDaConta(i);
                    break;
                case "remoto":
                    if (texto.Length < 256 << 10) ct.RemotoBruto = texto;
                    break;
                case "clique":
                    if (eco) RepetirClique(i, o);
                    break;
                case "googleRecusou":
                    GoogleRecusou(i);
                    break;
                case "ecoFalhou":
                    if (barraPronta)
                    {
                        var nome = Js(o["texto"]?.GetValue<string>() ?? "");
                        EvalBarra($"pimNota({i}, 'eco: ' + ({nome} || 'esse botão') + ' não está nesta tela')");
                    }
                    break;
            }
        }

        /// <summary>Repete nas outras contas o clique feito numa (os campos são relidos um a um).</summary>
        void RepetirClique(int origem, JsonObject c)
        {
            string S(string k, int n)
            {
                var s = c[k] is JsonValue v && v.TryGetValue<string>(out var x) ? x : "";
                return s.Length > n ? s.Substring(0, n) : s;
            }
            double F(string k)
            {
                var d = c[k] is JsonValue v && v.TryGetValue<double>(out var x) ? x : 0;
                return double.IsNaN(d) || d < 0 ? 0 : d > 1 ? 1 : d;
            }
            var tag = new string(S("tag", 200).ToLowerInvariant().Where(r => r == '-' || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')).ToArray());
            if (tag.Length > 40) tag = tag.Substring(0, 40);
            var limpo = new JsonObject
            {
                ["caminho"] = S("caminho", 2000), ["tag"] = tag, ["texto"] = S("texto", 80), ["fx"] = F("fx"), ["fy"] = F("fy"),
            }.ToJsonString();
            foreach (var ct in contas)
                if (ct.I != origem && ct.Web != null && ct.Rel != null && ct.Rel.Conectado)
                    ct.Eval("window.__pim && window.__pim.clique(" + limpo + ")");
        }
    }

    /// <summary>Cria os navegadores embutidos. Cada pasta de perfil tem um ambiente (login separado).</summary>
    internal static class Navegador
    {
        static readonly Dictionary<string, Task<CoreWebView2Environment>> ambientes = new Dictionary<string, Task<CoreWebView2Environment>>(StringComparer.OrdinalIgnoreCase);

        // O vídeo das lives escondidas não pode ser pausado (a Twitch só dá pontos com ele rodando).
        const string Argumentos = "--disable-background-media-suspend --autoplay-policy=no-user-gesture-required";

        static Task<CoreWebView2Environment> Ambiente(string pasta)
        {
            if (!ambientes.TryGetValue(pasta, out var t))
                ambientes[pasta] = t = CoreWebView2Environment.CreateAsync(null, pasta, new CoreWebView2EnvironmentOptions(Argumentos));
            return t;
        }

        public static async Task<WebView2> Criar(Control pai, string pasta)
        {
            var w = new WebView2 { Dock = DockStyle.Fill, DefaultBackgroundColor = Color.FromArgb(0x0e, 0x0c, 0x13) };
            pai.Controls.Add(w);
            _ = w.Handle; // o WebView2 só sobe com a janela criada (o painel pode estar escondido)
            try
            {
                await w.EnsureCoreWebView2Async(await Ambiente(pasta));
            }
            catch
            {
                pai.Controls.Remove(w);
                w.Dispose();
                throw;
            }
            w.CoreWebView2.Settings.IsStatusBarEnabled = false;
            return w;
        }

        public static void Fechar(WebView2 w)
        {
            try
            {
                w.Parent?.Controls.Remove(w);
                w.Dispose();
            }
            catch (Exception e) { Log.Escrever("fechar navegador: " + e.Message); }
        }

        public static uint Processo(WebView2 w)
        {
            try { return w?.CoreWebView2?.BrowserProcessId ?? 0; } catch { return 0; }
        }
    }
}
