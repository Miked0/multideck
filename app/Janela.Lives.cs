using System;
using System.Collections.Generic;
using System.Linq;
using System.Text.Json.Nodes;
using System.Threading.Tasks;
using System.Windows.Forms;
using Microsoft.Web.WebView2.WinForms;
using MultiDeck.Regras;

namespace MultiDeck
{
    /// <summary>Quadro de live: usa o MESMO perfil da conta, então os pontos do canal caem na conta certa.</summary>
    public class Quadro
    {
        public int Conta;
        public string Plat; // vaga: "twitch" | "kick" | "kick2"
        public Painel Pn;
        public WebView2 Web;
        public bool Carregando;
        public bool Login; // mostrando a página de login em vez do canal
        public string Destino = "";
        public DateTime AbertoEm;
    }

    /// <summary>
    /// Lives (Twitch e Kick) da conta principal, em segundo plano. A aba 📺 Lives mostra uma faixa baixa com
    /// elas no topo e as contas embaixo; fora dela as lives continuam rodando escondidas.
    /// </summary>
    public partial class Janela
    {
        static readonly string[] Plats = { "twitch", "kick", "kick2" };
        const int NVagas = 3;
        readonly Quadro[] quadros = new Quadro[N * NVagas];
        bool modoLives;
        static readonly string[] preferidosPadrao = { "yoda", "biscoitao", "keenzy", "axt" };
        readonly Escolhedor escolhedor = new Escolhedor { Tolerancia = TimeSpan.FromSeconds(60) };
        static readonly TimeSpan ReciclarACada = TimeSpan.FromHours(4);

        static string NomePlat(string p) => p == "kick" ? "Kick" : p == "kick2" ? "Kick 2" : "Twitch";
        static string SitePlat(string p) => p == "kick2" ? "kick" : p; // as duas vagas da Kick são do mesmo site
        static bool VagaValida(string p) => p == "twitch" || p == "kick" || p == "kick2";
        static int IdxPlat(string p) => p == "kick" ? 1 : p == "kick2" ? 2 : 0;
        // Lives só na conta principal: cada quadro é uma página inteira e pesa na RAM.
        static bool VagaLiberada(int i) => i == Cfg.Principal();

        static string CanalDe(int i, string p)
        {
            var l = Cfg.C.Lives[i];
            return (p == "kick" ? l.Kick : p == "kick2" ? l.Kick2 : l.Twitch) ?? "";
        }

        static string UrlLive(string site, string canal)
        {
            if (site == "kick") return canal == "" ? "https://kick.com/" : "https://kick.com/" + canal;
            return canal == "" ? "https://www.twitch.tv/login" : "https://www.twitch.tv/" + canal;
        }

        public string[] Preferidos() => Cfg.C.LivesPreferidos?.Length > 0 ? Cfg.C.LivesPreferidos : preferidosPadrao;

        /// <summary>Etiqueta no canto de cada quadro ("Main · Twitch"), só visual.</summary>
        static string ScriptEtiqueta(string texto) => @"(() => { if (window.top !== window) return;
  const por = () => { if (document.getElementById('pim-etq') || !document.body) return;
    const e = document.createElement('div'); e.id = 'pim-etq'; e.textContent = " + Js(texto) + @";
    e.style.cssText = 'position:fixed;left:6px;top:6px;z-index:2147483647;background:#1d1016e6;color:#ffcf4a;border:1px solid #7b3fd1;border-radius:6px;padding:2px 8px;font:700 12px system-ui,sans-serif;pointer-events:none';
    document.body.appendChild(e); };
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', por); else por();
  setInterval(por, 3000);
})();";

        static string ScriptPontos(string site)
        {
            var c = new JsonObject { ["site"] = site, ["rec"] = string.IsNullOrEmpty(Cfg.C.LivesResgate) ? "xp" : Cfg.C.LivesResgate, ["semVideo"] = !Cfg.C.LivesComVideo };
            return Recursos.Texto("web/live-pontos.js").Replace("/*CFG*/{}", c.ToJsonString());
        }

        static string ScriptLeve() =>
            Recursos.Texto("web/live-leve.js").Replace("/*SEM_VIDEO*/false", Js(!Cfg.C.LivesComVideo));

        void CriarQuadros()
        {
            for (int i = 0; i < N; i++)
                for (int k = 0; k < NVagas; k++)
                {
                    var q = new Quadro { Conta = i, Plat = Plats[k], Pn = NovoPainel() };
                    q.Pn.Aparece = false;
                    quadros[i * NVagas + k] = q;
                }
        }

        /// <summary>Quadros que entram na faixa: os que têm canal escolhido, ou estão na página de login.</summary>
        List<Quadro> QuadrosAtivos()
        {
            var l = new List<Quadro>();
            foreach (var ct in Ordenadas())
                for (int k = 0; k < NVagas; k++)
                {
                    var q = quadros[ct.I * NVagas + k];
                    if ((CanalDe(q.Conta, q.Plat) != "" && VagaLiberada(q.Conta)) || q.Login) l.Add(q);
                }
            return l;
        }

        /// <summary>Liga o navegador de um quadro (se ainda não estiver) e leva ao canal ou ao login.</summary>
        async Task AbrirQuadro(Quadro q)
        {
            var destino = UrlLive(SitePlat(q.Plat), q.Login ? "" : CanalDe(q.Conta, q.Plat));
            if (q.Web != null)
            {
                if (q.Destino != destino) { q.Destino = destino; q.Web.CoreWebView2.Navigate(destino); }
                return;
            }
            if (q.Carregando) return;
            q.Carregando = true;
            WebView2 w;
            try { w = await Navegador.Criar(q.Pn, Cfg.PastaPerfil(q.Conta)); }
            catch (Exception e)
            {
                q.Carregando = false;
                Log.Escrever($"conta {q.Conta + 1}: não consegui abrir a live {q.Plat}: {e.Message}");
                AvisarBarra("Não consegui abrir a live da " + NomePlat(q.Plat) + ".");
                return;
            }
            q.Carregando = false;
            q.Web = w;
            q.AbertoEm = DateTime.Now;
            var core = w.CoreWebView2;
            await core.AddScriptToExecuteOnDocumentCreatedAsync(ScriptEtiqueta($"{Cfg.C.Nomes[q.Conta]} · {NomePlat(q.Plat)}"));
            await core.AddScriptToExecuteOnDocumentCreatedAsync(ScriptPontos(SitePlat(q.Plat)));
            await core.AddScriptToExecuteOnDocumentCreatedAsync(ScriptLeve());
            q.Destino = destino;
            core.Navigate(destino);
            Organizar();
        }

        /// <summary>Abre em segundo plano as lives escolhidas de uma conta ligada que ainda não estão rodando.</summary>
        async Task GarantirLivesDaConta(int i)
        {
            if (contas[i].Web == null) return;
            for (int k = 0; k < NVagas; k++)
            {
                var q = quadros[i * NVagas + k];
                if (q.Web == null && !q.Carregando && CanalDe(i, Plats[k]) != "" && VagaLiberada(i))
                {
                    await AbrirQuadro(q);
                    if (!modoLives) q.Pn.Aparece = false;
                }
            }
        }

        void FecharLivesDaConta(int i)
        {
            for (int k = 0; k < NVagas; k++) FecharQuadro(quadros[i * NVagas + k]);
        }

        /// <summary>Recarrega os quadros abertos (para pegar um script novo, como a troca da recompensa).</summary>
        async void RecarregarQuadros()
        {
            foreach (var q in quadros)
            {
                if (q.Web == null) continue;
                bool l = q.Login;
                FecharQuadro(q);
                q.Login = l;
                if (CanalDe(q.Conta, q.Plat) != "" || l) await AbrirQuadro(q);
            }
            Organizar();
        }

        void FecharQuadro(Quadro q)
        {
            if (q.Web != null) { Navegador.Fechar(q.Web); q.Web = null; }
            q.Destino = "";
            q.Pn.Aparece = false;
        }

        /// <summary>Entra ou sai da aba de lives.</summary>
        async void DefinirModoLives(bool on)
        {
            if (on && QuadrosAtivos().Count == 0)
            {
                AvisarBarra("Escolha um canal no 📺 de alguma conta primeiro.");
                on = false;
            }
            modoLives = on;
            if (!on)
            {
                foreach (var q in quadros)
                {
                    if (q.Login) { q.Login = false; FecharQuadro(q); continue; } // a página de login não fica guardada
                    q.Pn.Aparece = false;
                }
                Organizar();
                EnviarEstado();
                return;
            }
            Organizar();
            foreach (var q in QuadrosAtivos())
            {
                if (!modoLives) break;
                await AbrirQuadro(q);
                Organizar();
            }
            EnviarEstado();
        }

        /// <summary>Escolhe (ou tira, com canal vazio) a live de uma vaga numa conta.</summary>
        void DefinirLive(int i, string plat, string canal)
        {
            canal = canal.Trim().TrimStart('@').Trim();
            if (!VagaValida(plat) || (canal != "" && !VagaLiberada(i))) return;
            if (canal != "" && !Escolhedor.CanalValido(canal)) { AvisarBarra("Nome de canal inválido: " + canal); return; }
            if (canal != "")
            {
                var outra = plat == "kick" ? "kick2" : plat == "kick2" ? "kick" : "";
                if (outra != "" && string.Equals(CanalDe(i, outra), canal, StringComparison.OrdinalIgnoreCase))
                {
                    AvisarBarra(Cfg.C.Nomes[i] + ": esse canal já está na outra vaga da Kick.");
                    return;
                }
            }
            if (plat == "kick") Cfg.C.Lives[i].Kick = canal;
            else if (plat == "kick2") Cfg.C.Lives[i].Kick2 = canal;
            else Cfg.C.Lives[i].Twitch = canal;
            Cfg.Salvar();
            var q = quadros[i * NVagas + IdxPlat(plat)];
            q.Login = false;
            if (canal == "")
            {
                FecharQuadro(q);
                if (modoLives && QuadrosAtivos().Count == 0) { DefinirModoLives(false); return; }
            }
            else _ = AbrirQuadro(q); // fora da aba de lives abre escondida e roda em segundo plano
            Organizar();
            EnviarEstado();
        }

        /// <summary>Abre a página de login da plataforma no quadro da conta (entra na aba de lives).</summary>
        void LoginLive(int i, string plat)
        {
            if (!VagaValida(plat)) return;
            var q = quadros[i * NVagas + IdxPlat(plat)];
            q.Login = true;
            if (!modoLives) { DefinirModoLives(true); return; }
            _ = AbrirQuadro(q);
            Organizar();
        }

        void OrganizarLives(List<Ret> pos)
        {
            var ativos = QuadrosAtivos();
            var vis = new HashSet<Quadro>();
            for (int k = 0; k < pos.Count && k < ativos.Count; k++)
            {
                var r = pos[k];
                ativos[k].Pn.SetBounds(r.X, r.Y, r.W, r.H);
                ativos[k].Pn.Aparece = true;
                vis.Add(ativos[k]);
            }
            foreach (var q in quadros) if (!vis.Contains(q)) q.Pn.Aparece = false;
        }

        void EsconderLives()
        {
            foreach (var q in quadros) q.Pn.Aparece = false;
        }

        bool AlgumQuadroCarregando() => quadros.Any(q => q.Carregando);

        JsonObject EstadoLives(int i) => new JsonObject
        {
            ["twitch"] = Cfg.C.Lives[i].Twitch ?? "", ["kick"] = Cfg.C.Lives[i].Kick ?? "", ["kick2"] = Cfg.C.Lives[i].Kick2 ?? "",
        };

        /// <summary>
        /// Página de vídeo aberta por horas acumula memória. A cada 4 h, fora da aba de lives, cada quadro é
        /// fechado e aberto de novo, um por vez, para a live voltar em segundos.
        /// </summary>
        void ReciclarLives()
        {
            if (modoLives || AlgumQuadroCarregando()) return;
            foreach (var q in quadros)
            {
                if (q.Web == null || q.Login || q.AbertoEm == default(DateTime) || DateTime.Now - q.AbertoEm < ReciclarACada) continue;
                FecharQuadro(q);
                if (CanalDe(q.Conta, q.Plat) != "")
                {
                    _ = AbrirQuadro(q);
                    Log.Escrever($"conta {q.Conta + 1}: live {NomePlat(q.Plat)} reaberta (4 h aberta, libera memória)");
                }
                Organizar();
                return;
            }
        }

        /// <summary>Lives automáticas da conta principal: cada vaga fica num streamer oficial ao vivo.</summary>
        void AutoLive(int i, Relatorio r)
        {
            if (Cfg.C.AutoLivesDesligado || !r.Conectado) return;
            escolhedor.Preferidos = Preferidos().ToList();
            foreach (var plat in Plats)
            {
                if (!VagaLiberada(i)) continue;
                var x = SitePlat(plat) == "kick" ? r.LivesKick : r.LivesTwitch;
                var evitar = Plats.Where(v => v != plat && SitePlat(v) == SitePlat(plat)).Select(v => CanalDe(i, v)).ToList();
                var canal = CanalDe(i, plat);
                var (novo, motivo) = escolhedor.Decidir($"{i}/{plat}", canal, evitar, x, DateTime.Now);
                if (novo == "") continue;
                Log.Escrever($"conta {i + 1}: {NomePlat(plat)} \"{canal}\" → {novo} ({motivo})");
                DefinirLive(i, plat, novo);
                if (motivo == "saiu do ar") AvisarBarra($"{Cfg.C.Nomes[i]}: {canal} saiu do ar na {NomePlat(plat)}. Troquei para {novo}.");
                else if (motivo == "preferido no ar") AvisarBarra($"{Cfg.C.Nomes[i]}: {novo} entrou no ar na {NomePlat(plat)}. Troquei para ele.");
            }
        }
    }
}
