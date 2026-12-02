//go:build windows

// Painel multistream: uma aba do programa (botão "📺 Lives" da barra) que troca a tela das contas por uma
// grade com as lives escolhidas, todas visíveis, para assistir de verdade. Cada conta do jogo pode ter uma
// live da Twitch e uma da Kick; cada quadro usa o MESMO perfil da conta (o login da Twitch/Kick fica salvo
// por conta), então os pontos do canal caem na conta certa. Fora da aba as lives ficam PAUSADAS (sem
// recarregar ao voltar): live que ninguém vê não é live assistida, então não fica tocando escondida. Player e anúncios normais; o resgate das recompensas é feito por você no canal.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"pokeidle-multi/grade"
	"pokeidle-multi/regras"
	"strings"
	"time"

	"github.com/jchv/go-webview2/pkg/edge"
)

type livesConta struct {
	Twitch string `json:"twitch,omitempty"`
	Kick   string `json:"kick,omitempty"`
	Kick2  string `json:"kick2,omitempty"` // segunda live da Kick na mesma conta
}

type quadro struct {
	conta      int
	plat       string // vaga: "twitch" | "kick" | "kick2"
	pn         uintptr
	web        *edge.Chromium
	carregando bool
	login      bool   // mostrando a página de login em vez do canal
	destino    string // endereço carregado agora
	abertoEm   time.Time
}

var (
	plats     = []string{"twitch", "kick", "kick2"} // vagas de live por conta
	quadros   [numContas * nVagas]*quadro
	modoLives bool
)

const nVagas = 3

func nomePlat(p string) string {
	switch p {
	case "kick":
		return "Kick"
	case "kick2":
		return "Kick 2"
	}
	return "Twitch"
}

// site da vaga: as duas vagas da Kick são do mesmo site (e do mesmo login)
func sitePlat(p string) string {
	if p == "kick2" {
		return "kick"
	}
	return p
}

func vagaValida(p string) bool { return p == "twitch" || p == "kick" || p == "kick2" }

// Lives só na conta principal (a do 1º cartão da barra): cada quadro é uma página inteira e pesa na RAM.
func vagaLiberada(i int, p string) bool { return i == principal() }

func principal() int { return regras.Principal(cfg.Ordem[:]) }

func idxPlat(p string) int {
	switch p {
	case "kick":
		return 1
	case "kick2":
		return 2
	}
	return 0
}

func canalDe(i int, p string) string {
	switch p {
	case "kick":
		return cfg.Lives[i].Kick
	case "kick2":
		return cfg.Lives[i].Kick2
	}
	return cfg.Lives[i].Twitch
}

func urlLive(plataforma, canal string) string {
	if plataforma == "kick" {
		if canal == "" {
			return "https://kick.com/"
		}
		return "https://kick.com/" + canal
	}
	if canal == "" {
		return "https://www.twitch.tv/login"
	}
	return "https://www.twitch.tv/" + canal
}

// Etiqueta no canto de cada quadro ("Main · Twitch"), só visual.
func scriptEtiqueta(texto string) string {
	lit, _ := json.Marshal(texto)
	return `(() => { if (window.top !== window) return;
  const por = () => { if (document.getElementById('pim-etq') || !document.body) return;
    const e = document.createElement('div'); e.id = 'pim-etq'; e.textContent = ` + string(lit) + `;
    e.style.cssText = 'position:fixed;left:6px;top:6px;z-index:2147483647;background:#1d1016e6;color:#ffcf4a;border:1px solid #7b3fd1;border-radius:6px;padding:2px 8px;font:700 12px system-ui,sans-serif;pointer-events:none';
    document.body.appendChild(e); };
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', por); else por();
  setInterval(por, 3000);
})();`
}

func criarQuadros() {
	for i := 0; i < numContas; i++ {
		for k, p := range plats {
			quadros[i*nVagas+k] = &quadro{conta: i, plat: p,
				pn: criar("PokeIdlePainel", "", wsChild|wsClipChildren|wsClipSiblings, 0, alturaBarra, 10, 10, janela)}
		}
	}
}

// Quadros que entram na grade: os que têm canal escolhido, ou estão na página de login.
func quadrosAtivos() []*quadro {
	var l []*quadro
	for _, ct := range ordenadas() {
		for k := range plats {
			q := quadros[ct.i*nVagas+k]
			if (canalDe(q.conta, q.plat) != "" && vagaLiberada(q.conta, q.plat)) || q.login {
				l = append(l, q)
			}
		}
	}
	return l
}

// Liga o navegador de um quadro (se ainda não estiver) e leva ao canal ou ao login.
func abrirQuadro(q *quadro) {
	destino := urlLive(sitePlat(q.plat), canalDe(q.conta, q.plat))
	if q.login {
		destino = urlLive(sitePlat(q.plat), "")
	}
	if q.web != nil {
		if q.destino != destino {
			q.destino = destino
			q.web.Navigate(destino)
		}
		return
	}
	if q.carregando {
		return
	}
	q.carregando = true
	organizar()
	w := edge.NewChromium()
	w.DataPath = pastaPerfil(q.conta) // mesmo perfil da conta do jogo
	ok := w.Embed(q.pn)
	q.carregando = false
	pPostMessage.Call(janela, wmApp, 0, 0)
	if !ok {
		log.Printf("conta %d: não consegui abrir a live %s", q.conta+1, q.plat)
		avisarBarra("Não consegui abrir a live da " + nomePlat(q.plat) + ".")
		return
	}
	q.web = w
	q.abertoEm = time.Now()
	w.Init(scriptEtiqueta(fmt.Sprintf("%s · %s", cfg.Nomes[q.conta], nomePlat(q.plat))))
	w.Init(scriptPontos(sitePlat(q.plat), cfg.LivesResgate, !cfg.LivesComVideo))
	w.Init(scriptLeve(!cfg.LivesComVideo))
	q.destino = destino
	w.Navigate(destino)
}

// Sai da tela sem fechar: a live continua rodando em segundo plano (os pontos do canal seguem caindo).
func pausarQuadro(q *quadro) {
	pShowWindow.Call(q.pn, swHide)
}

// Abre em segundo plano as lives escolhidas de uma conta ligada que ainda não estão rodando.
func garantirLivesDaConta(i int) {
	if contas[i].web == nil {
		return
	}
	for k, p := range plats {
		q := quadros[i*nVagas+k]
		if q.web == nil && !q.carregando && canalDe(i, p) != "" && vagaLiberada(i, p) {
			abrirQuadro(q)
			if !modoLives {
				pShowWindow.Call(q.pn, swHide)
			}
		}
	}
}

// Conta desligada: as lives dela também fecham (o login delas é o da conta).
func fecharLivesDaConta(i int) {
	for k := range plats {
		fecharQuadro(quadros[i*nVagas+k])
	}
}

// Recarrega os quadros abertos (para pegar um script novo, como a troca da recompensa automática).
func recarregarQuadros() {
	for _, q := range quadros {
		if q != nil && q.web != nil {
			c, pn, l := q.conta, q.plat, q.login
			fecharQuadro(q)
			q.login = l
			if canalDe(c, pn) != "" || l {
				abrirQuadro(q)
			}
		}
	}
	organizar()
}

func fecharQuadro(q *quadro) {
	if q.web != nil {
		fecharControlador(q.web)
		q.web = nil
	}
	q.destino = ""
	pShowWindow.Call(q.pn, swHide)
}

// Entra ou sai da aba de lives.
func definirModoLives(on bool) {
	if on && len(quadrosAtivos()) == 0 {
		avisarBarra("Escolha um canal no 📺 de alguma conta primeiro.")
		on = false
	}
	modoLives = on
	if !on {
		for _, q := range quadros {
			if q.login { // a página de login não precisa ficar guardada
				q.login = false
				fecharQuadro(q)
				continue
			}
			pausarQuadro(q)
		}
		organizar()
		enviarEstado()
		return
	}
	organizar()
	for _, q := range quadrosAtivos() {
		if !modoLives {
			break
		}
		abrirQuadro(q)
		organizar()
	}
	enviarEstado()
}

// Escolhe (ou tira, com canal vazio) a live de uma plataforma numa conta.
func definirLive(i int, plat, canal string) {
	if !vagaValida(plat) || (canal != "" && !vagaLiberada(i, plat)) {
		return
	}
	canal = strings.TrimSpace(strings.TrimPrefix(canal, "@"))
	if canal != "" && !regras.CanalValido(canal) {
		avisarBarra("Nome de canal inválido: " + canal)
		return
	}
	if canal != "" {
		// o mesmo canal nas duas vagas da Kick da mesma conta não soma nada
		outra := map[string]string{"kick": "kick2", "kick2": "kick"}[plat]
		if outra != "" && strings.EqualFold(canalDe(i, outra), canal) {
			avisarBarra(cfg.Nomes[i] + ": esse canal já está na outra vaga da Kick.")
			return
		}
	}
	switch plat {
	case "kick":
		cfg.Lives[i].Kick = canal
	case "kick2":
		cfg.Lives[i].Kick2 = canal
	default:
		cfg.Lives[i].Twitch = canal
	}
	salvarConfig()
	q := quadros[i*nVagas+idxPlat(plat)]
	q.login = false
	if canal == "" {
		fecharQuadro(q)
		if modoLives && len(quadrosAtivos()) == 0 {
			definirModoLives(false)
			return
		}
		organizar()
	} else {
		abrirQuadro(q) // fora da aba de lives abre escondida e roda em segundo plano
		organizar()
	}
	enviarEstado()
}

// Abre a página de login da plataforma no quadro da conta (entra na aba de lives).
func loginLive(i int, plat string) {
	if !vagaValida(plat) {
		return
	}
	q := quadros[i*nVagas+idxPlat(plat)]
	q.login = true
	if !modoLives {
		definirModoLives(true)
		return
	}
	abrirQuadro(q)
	organizar()
}

// Grade dos quadros na área abaixo da barra (chamado por organizar quando a aba de lives está aberta).
func organizarLives(pos []grade.Ret) {
	ativos := quadrosAtivos()
	mostrar := map[*quadro]bool{}
	{
		for k, rr := range pos {
			if k >= len(ativos) {
				break
			}
			q := ativos[k]
			pMoveWindow.Call(q.pn, uintptr(rr.X), uintptr(rr.Y), uintptr(rr.W), uintptr(rr.H), 1)
			pShowWindow.Call(q.pn, swShow)
			if q.web != nil {
				q.web.Show()
				q.web.Resize()
			}
			mostrar[q] = true
		}
	}
	for _, q := range quadros {
		if !mostrar[q] {
			pShowWindow.Call(q.pn, swHide)
		}
	}
}

func esconderLives() {
	for _, q := range quadros {
		if q != nil {
			pShowWindow.Call(q.pn, swHide)
		}
	}
}

func algumQuadroCarregando() bool {
	for _, q := range quadros {
		if q != nil && q.carregando {
			return true
		}
	}
	return false
}

func redimensionarQuadro(hwnd uintptr) {
	for _, q := range quadros {
		if q != nil && q.pn == hwnd && q.web != nil {
			q.web.Resize()
		}
	}
}

func estadoLives(i int) json.RawMessage {
	d, _ := json.Marshal(map[string]any{"twitch": cfg.Lives[i].Twitch, "kick": cfg.Lives[i].Kick, "kick2": cfg.Lives[i].Kick2})
	return d
}

// Página de vídeo aberta por horas vai acumulando memória (o player da Twitch/Kick não devolve tudo).
// A cada 4 h, fora da aba de lives, cada quadro é fechado e aberto de novo — um por vez, para a live
// voltar em segundos e os pontos continuarem caindo.
const reciclarLivesACada = 4 * time.Hour

func reciclarLives() {
	if modoLives || algumQuadroCarregando() {
		return
	}
	for _, q := range quadros {
		if q == nil || q.web == nil || q.login || q.abertoEm.IsZero() || time.Since(q.abertoEm) < reciclarLivesACada {
			continue
		}
		c, p := q.conta, q.plat
		fecharQuadro(q)
		if canalDe(c, p) != "" {
			abrirQuadro(q)
			log.Printf("conta %d: live %s reaberta (4 h aberta, libera memória)", c+1, nomePlat(p))
		}
		organizar()
		return
	}
}
