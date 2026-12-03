//go:build windows

// PokeIdle Multi — as 4 contas do PokeIdle numa janela só.
//
// Cada conta é um painel com navegador embutido (WebView2) e sessão própria. A barra de cima também é
// uma página (web/barra.html): mostra um cartão por conta e as chaves globais. Dentro de cada conta roda
// web/hook.js (escuta do socket do jogo), web/xp.js, web/analise-mercado.js (abas XP, PvP e bot de captura) e web/jogo.js (ULTRA, menos animações,
// silenciar, eco, recompra e o relatório que alimenta a barra).
//
// Recompra, eco e "menos animações" adaptados do PokeIdle Deck (https://github.com/darlanhms/pokeidleDeck,
// licença MIT, Copyright (c) 2026 Darlan H.).
package main

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"pokeidle-multi/grade"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
	"github.com/jchv/go-webview2/webviewloader"
)

//go:embed web/hook.js
var jsHook string

//go:embed web/jogo.js
var jsJogo string

//go:embed web/xp.js
var jsXP string

//go:embed web/google.js
var jsGoogle string

//go:embed web/barra.html
var htmlBarra string

const (
	urlJogo     = "https://pokeidle.io/app"
	numContas   = 4
	alturaBarra = 72 // duas linhas: ferramentas (40) + status da conta selecionada (32)
	timerID     = 1
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	pCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	pDwmSetAttr       = dwmapi.NewProc("DwmSetWindowAttribute")

	pRegisterClassEx = user32.NewProc("RegisterClassExW")
	pCreateWindowEx  = user32.NewProc("CreateWindowExW")
	pDefWindowProc   = user32.NewProc("DefWindowProcW")
	pGetMessage      = user32.NewProc("GetMessageW")
	pTranslateMsg    = user32.NewProc("TranslateMessage")
	pDispatchMsg     = user32.NewProc("DispatchMessageW")
	pPostQuitMessage = user32.NewProc("PostQuitMessage")
	pPostMessage     = user32.NewProc("PostMessageW")
	pShowWindow      = user32.NewProc("ShowWindow")
	pUpdateWindow    = user32.NewProc("UpdateWindow")
	pLoadCursor      = user32.NewProc("LoadCursorW")
	pLoadIcon        = user32.NewProc("LoadIconW")
	pLoadImage       = user32.NewProc("LoadImageW")
	pGetSysMetrics   = user32.NewProc("GetSystemMetrics")
	pMessageBox      = user32.NewProc("MessageBoxW")
	pGetClientRect   = user32.NewProc("GetClientRect")
	pMoveWindow      = user32.NewProc("MoveWindow")
	pSetTimer        = user32.NewProc("SetTimer")
	pGetModuleHandle = kernel32.NewProc("GetModuleHandleW")
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsClipChildren     = 0x02000000
	wsClipSiblings     = 0x04000000
	wmDestroy          = 0x0002
	wmSize             = 0x0005
	wmTimer            = 0x0113
	wmApp              = 0x8000
	swHide             = 0
	swShow             = 5
	swMaximize         = 3
	colorBtnFace       = 15
	idcArrow           = 32512
	idiApplication     = 32512
	mbIconError        = 0x10
)

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	ptX     int32
	ptY     int32
	private uint32
}

type rect struct{ left, top, right, bottom int32 }

// ───────────────────────── configuração salva ─────────────────────────

type configuracao struct {
	Nomes    [numContas]string          `json:"nomes"`
	Ordem    [numContas]int             `json:"ordem"` // Ordem[i] = posição da conta i
	Mudo     [numContas]bool            `json:"mudo"`
	Recompra [numContas]json.RawMessage `json:"recompra"`
	Ultra    bool                       `json:"ultra"`
	Reduzir  bool                       `json:"reduzir"`
	Hunt     bool                       `json:"hunt"`
	// desenho da área das contas: "grade" (2×2), "colunas" ou "foco" (só a conta selecionada)
	Layout string                `json:"layout,omitempty"`
	Sel    int                   `json:"sel"`            // conta selecionada nas abas da barra
	Zoom   int                   `json:"zoom,omitempty"` // zoom da página do jogo em % (0 = 100)
	Lives  [numContas]livesConta `json:"lives"`
	// conta em que o Google recusou o login: o navegador dela passa a se identificar como o Chrome comum
	UAComum [numContas]bool `json:"uaComum,omitempty"`
	// troca a live sozinho quando o streamer oficial sai do ar (ligado por padrão)
	AutoLivesDesligado bool `json:"autoLivesDesligado,omitempty"`
	// streamers preferidos (na ordem) para a escolha automática; "" = padrão
	LivesPreferidos []string `json:"livesPreferidos,omitempty"`
	// recompensa que os quadros resgatam sozinhos: "xp", "captura", "shiny" ou "nao"
	LivesResgate string `json:"livesResgate,omitempty"`
	// Twitch com vídeo (160p) em vez de só áudio; o padrão é só áudio (menos memória e CPU)
	LivesComVideo bool `json:"livesComVideo,omitempty"`
	// código de indicação usado por conta (vazio = nenhum); RefPadrao marca que o padrão já foi aplicado
	Ref       [numContas]string `json:"ref"`
	RefPadrao bool              `json:"refPadrao,omitempty"`
	// app do celular (ver celular.go)
	Celular configCelular `json:"celular"`
}

var cfg configuracao

func pastaBase() string { return filepath.Join(os.Getenv("LOCALAPPDATA"), "PokeIdleMulti") }
func pastaPerfil(i int) string {
	return filepath.Join(pastaBase(), fmt.Sprintf("Conta%d", i+1))
}
func arquivoConfig() string { return filepath.Join(pastaBase(), "config.json") }

func carregarConfig() {
	for i := 0; i < numContas; i++ {
		cfg.Nomes[i] = fmt.Sprintf("Conta %d", i+1)
		cfg.Ordem[i] = i
	}
	if dados, err := os.ReadFile(arquivoConfig()); err == nil {
		var c configuracao
		if json.Unmarshal(dados, &c) == nil {
			cfg = c
		}
		for i := range cfg.Nomes {
			if strings.TrimSpace(cfg.Nomes[i]) == "" {
				cfg.Nomes[i] = fmt.Sprintf("Conta %d", i+1)
			}
		}
		aplicarRefPadrao()
		return
	}
	// primeira vez: aproveita os nomes do contas.txt (versão anterior), se houver
	if exe, err := os.Executable(); err == nil {
		if f, err := os.Open(filepath.Join(filepath.Dir(exe), "contas.txt")); err == nil {
			s := bufio.NewScanner(f)
			for i := 0; i < numContas && s.Scan(); i++ {
				if n := strings.TrimSpace(s.Text()); n != "" {
					cfg.Nomes[i] = n
				}
			}
			f.Close()
		}
	}
	aplicarRefPadrao()
	salvarConfig()
}

// Código de indicação da conta principal, usado nas contas 2, 3 e 4 (as alts). Aplicado uma vez só:
// depois disso vale o que estiver no config.json.
const refDasAlts = "EC3JVF2"

func limparKick2DasAlts() {
	p := principal()
	for i := 0; i < numContas; i++ {
		if i != p {
			cfg.Lives[i] = livesConta{} // as alts não têm lives
		}
	}
}

func aplicarRefPadrao() {
	limparKick2DasAlts()
	if cfg.LivesResgate == "" {
		cfg.LivesResgate = "xp"
	}
	if cfg.RefPadrao {
		return
	}
	for i := 1; i < numContas; i++ {
		if cfg.Ref[i] == "" {
			cfg.Ref[i] = refDasAlts
		}
	}
	cfg.RefPadrao = true
	salvarConfig()
}

var reRef = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{1,18}[A-Za-z0-9]$`)

// Guarda o código no localStorage do jogo (é o que o link ?ref= faz, sem contar visita) para uma conta
// criada neste painel já nascer indicada, e preenche o campo "Alguém te indicou?" (o envio é seu).
func scriptRef(code string) string {
	if !reRef.MatchString(code) {
		return ""
	}
	return `(() => { if (window.top !== window || !/(^|\.)pokeidle\.io$/.test(location.hostname)) return;
  const CODE = '` + code + `';
  try { if (!localStorage.getItem('pokeidle_ref')) localStorage.setItem('pokeidle_ref', CODE); } catch {}
  setInterval(() => {
    for (const i of document.querySelectorAll('input')) {
      if (i.value || i.dataset.pimRef || !/c[óo]digo (do|del) amigo|friend.?s code/i.test(i.placeholder || '')) continue;
      i.dataset.pimRef = '1'; i.value = CODE; i.dispatchEvent(new Event('input', { bubbles: true }));
    }
  }, 1000);
})();`
}

func salvarConfig() {
	os.MkdirAll(pastaBase(), 0o755)
	dados, _ := json.MarshalIndent(cfg, "", "  ")
	if err := os.WriteFile(arquivoConfig(), dados, 0o644); err != nil {
		log.Printf("não consegui salvar a configuração: %v", err)
	}
}

// ───────────────────────── estado em memória ─────────────────────────

type relatorio struct {
	Conectado bool   `json:"conectado"`
	Login     bool   `json:"login"`
	Nick      string `json:"nick"`
	HeapMB    int    `json:"heapMB"` // memória de JavaScript da página do jogo (MB)
	Reduzir   bool   `json:"reduzir"`
	Mudo      bool   `json:"mudo"`
	Zoom      int    `json:"zoom"`
	Ultra     string `json:"ultra"`
	Hunt      bool   `json:"hunt"`
	Recompra  struct {
		Configurada bool `json:"configurada"`
	} `json:"recompra"`
	Lives struct {
		Twitch *livesDoJogo `json:"twitch"`
		Kick   *livesDoJogo `json:"kick"`
	} `json:"lives"`
}

type conta struct {
	i           int
	painel      uintptr
	web         *edge.Chromium
	aberta      bool // visível
	carregando  bool
	inicio      time.Time
	relBruto    json.RawMessage
	rel         *relatorio
	ultraEm     time.Time
	huntEm      time.Time
	huntVersao  string          // versão da /hunt já posta neste navegador
	remotoBruto json.RawMessage // hunt, time e automações (para o app do celular)
}

var (
	hInst      uintptr
	janela     uintptr
	barraPn    uintptr
	barra      *edge.Chromium
	barraPront bool
	contas     [numContas]*conta
	foco       = -1
	modal      bool
	eco        bool

	filaMu sync.Mutex
	fila   []mensagem
)

type mensagem struct {
	origem int // -1 = barra, 0..3 = conta
	texto  string
}

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func erro(texto string) {
	pMessageBox.Call(janela, uintptr(unsafe.Pointer(u16(texto))), uintptr(unsafe.Pointer(u16("PokeIdle Multi"))), mbIconError)
}

// ───────────────────────── mensagens das páginas ─────────────────────────

// O WebView2 entrega as mensagens dentro de um evento dele; criar navegador ou rodar laço de mensagens ali
// dentro trava. Então só enfileira e trata depois, pelo laço normal da janela (WM_APP).
func enfileirar(origem int) func(string) {
	return func(texto string) {
		filaMu.Lock()
		fila = append(fila, mensagem{origem, texto})
		filaMu.Unlock()
		pPostMessage.Call(janela, wmApp, 0, 0)
	}
}

func tratarFila() {
	// enquanto uma conta sobe o navegador, os comandos esperam (evita abrir dois navegadores um dentro do outro)
	if algumQuadroCarregando() {
		return
	}
	for _, ct := range contas {
		if ct.carregando {
			return
		}
	}
	filaMu.Lock()
	lote := fila
	fila = nil
	filaMu.Unlock()
	defer iniciarProxima()
	for _, m := range lote {
		if m.origem == -3 {
			huntDownloadTerminou(m.texto)
		} else if m.origem == -4 {
			huntWishlistEntregar(m.texto)
		} else if m.origem == -6 {
			mensagemDosAvisos(m.texto)
		} else if m.origem < 0 {
			comandoDaBarra(m.texto)
		} else {
			mensagemDaConta(m.origem, m.texto)
		}
	}
}

var (
	iniciouAoAbrir bool
	iniciarAoAbrir []int
)

// Liga a próxima conta da fila de abertura (uma por vez; a próxima sai no próximo giro da fila).
func iniciarProxima() {
	for len(iniciarAoAbrir) > 0 {
		i := iniciarAoAbrir[0]
		iniciarAoAbrir = iniciarAoAbrir[1:]
		if contas[i].web == nil && !contas[i].carregando {
			mostrar(i)
			pPostMessage.Call(janela, wmApp, 0, 0)
			return
		}
	}
}

type comandoBarra struct {
	Cmd    string          `json:"cmd"`
	I      int             `json:"i"`
	On     bool            `json:"on"`
	Nome   string          `json:"nome"`
	Ordem  []int           `json:"ordem"`
	Cfg    json.RawMessage `json:"cfg"`
	Acao   string          `json:"acao"`
	Plat   string          `json:"plataforma"`
	Canal  string          `json:"canal"`
	Radar  json.RawMessage `json:"radar"`
	Valor  int             `json:"valor"`
	Aceite string          `json:"aceite"`
}

func comandoDaBarra(texto string) {
	var c comandoBarra
	if json.Unmarshal([]byte(texto), &c) != nil {
		return
	}
	valida := c.I >= 0 && c.I < numContas
	if radarComando(c) {
		return
	}
	switch c.Cmd {
	case "pronta":
		barraPront = true
		ultimoEstadoBarra = "" // barra nova (ou recarregada): precisa do estado inteiro
		if !iniciouAoAbrir {
			// ao abrir, liga todas as contas, uma de cada vez, na ordem da barra
			iniciouAoAbrir = true
			for _, ct := range ordenadas() {
				iniciarAoAbrir = append(iniciarAoAbrir, ct.i)
			}
			pPostMessage.Call(janela, wmApp, 0, 0)
		}
	case "modal":
		modal = c.On
		if !modal {
			caixaModal.W = 0
		}
		organizar()
	case "modalCaixa": // retângulo da caixa da tela aberta, já em pixels físicos
		if modal && len(c.Ordem) == 4 {
			caixaModal.X, caixaModal.Y, caixaModal.W, caixaModal.H = int32(c.Ordem[0]), int32(c.Ordem[1]), int32(c.Ordem[2]), int32(c.Ordem[3])
			var r rect
			pGetClientRect.Call(janela, uintptr(unsafe.Pointer(&r)))
			recortarBarra(r.right)
		}
		return
	case "alternar":
		if valida {
			alternar(c.I)
		}
	case "live":
		if valida {
			switch c.Acao {
			case "definir":
				definirLive(c.I, c.Plat, c.Canal)
			case "login":
				loginLive(c.I, c.Plat)
			}
		}
	case "lives":
		definirModoLives(c.On)
	case "livesPreferidos":
		var l []string
		for _, x := range strings.Split(c.Canal, ",") {
			if x = strings.TrimSpace(x); x != "" && len(l) < 12 {
				l = append(l, x)
			}
		}
		cfg.LivesPreferidos = l
		if len(l) == 0 {
			cfg.LivesPreferidos = nil
		}
		salvarConfig()
		enviarEstado()
	case "livesResgate":
		switch c.Canal {
		case "xp", "captura", "shiny", "nao":
			cfg.LivesResgate = c.Canal
			salvarConfig()
			enviarEstado()
			avisarBarra("Resgate automático: vale para as lives abertas a partir de agora (as que já estão rodando recarregam).")
			recarregarQuadros()
		}
	case "livesSemVideo":
		cfg.LivesComVideo = !c.On
		salvarConfig()
		enviarEstado()
		recarregarQuadros()
	case "autoLives":
		cfg.AutoLivesDesligado = !c.On
		salvarConfig()
		enviarEstado()
	case "celular": // tela 📱 Celular
		comandoCelular(c.Acao, c.On, c.Valor)
	case "foco": // compatibilidade: foco numa conta = selecionar + layout foco
		if c.I < 0 {
			cfg.Layout = "grade"
		} else if valida {
			cfg.Sel = c.I
			cfg.Layout = "foco"
		}
		aplicarLayout()
	case "layout":
		if c.Nome == "grade" || c.Nome == "colunas" || c.Nome == "foco" {
			cfg.Layout = c.Nome
			aplicarLayout()
		}
	case "selecionar":
		if valida {
			cfg.Sel = c.I
			aplicarLayout()
		}
	case "zoom":
		if v := c.Valor; v >= 50 && v <= 200 {
			cfg.Zoom = v
			salvarConfig()
			for _, ct := range contas {
				sincronizar(ct)
			}
			enviarEstado()
		}
	case "mudo":
		if valida {
			cfg.Mudo[c.I] = c.On
			salvarConfig()
			sincronizar(contas[c.I])
		}
	case "ligar":
		if valida {
			if c.On {
				mostrar(c.I)
			} else {
				desligar(c.I)
			}
		}
	case "recarregar":
		if valida && contas[c.I].web != nil {
			contas[c.I].rel = nil
			contas[c.I].web.Eval("location.reload()")
		}
	case "renomear":
		if n := strings.TrimSpace(c.Nome); valida && n != "" {
			if len([]rune(n)) > 24 {
				n = string([]rune(n)[:24])
			}
			cfg.Nomes[c.I] = n
			salvarConfig()
		}
	case "ordem":
		if len(c.Ordem) == numContas {
			visto := map[int]bool{}
			for _, i := range c.Ordem {
				if i < 0 || i >= numContas || visto[i] {
					return
				}
				visto[i] = true
			}
			for pos, i := range c.Ordem {
				cfg.Ordem[i] = pos
			}
			salvarConfig()
			organizar()
		}
	case "recompra":
		if valida && len(c.Cfg) > 0 && json.Valid(c.Cfg) {
			cfg.Recompra[c.I] = c.Cfg
			salvarConfig()
			if w := contas[c.I].web; w != nil {
				w.Eval("window.__pim && window.__pim.recompra(" + string(c.Cfg) + ")")
			}
		}
	case "eco":
		eco = c.On
	case "hunt":
		huntAlternar(c.On)
	case "ultra":
		cfg.Ultra = c.On
		salvarConfig()
		for _, ct := range contas {
			ct.ultraEm = time.Time{}
			sincronizar(ct)
		}
	case "reduzir":
		cfg.Reduzir = c.On
		salvarConfig()
		for _, ct := range contas {
			sincronizar(ct)
		}
	}
	enviarEstado()
}

func mensagemDaConta(i int, texto string) {
	ct := contas[i]
	var cab struct {
		Tipo  string `json:"tipo"`
		Texto string `json:"texto"`
	}
	if json.Unmarshal([]byte(texto), &cab) != nil {
		return
	}
	if radarMensagem(i, cab.Tipo, texto) {
		return
	}
	switch cab.Tipo {
	case "relatorio":
		var r relatorio
		if json.Unmarshal([]byte(texto), &r) == nil {
			ct.rel = &r
			ct.relBruto = json.RawMessage(texto)
			sincronizar(ct)
			autoLive(i, &r)
			garantirLivesDaConta(i)
		}
	case "remoto":
		if json.Valid([]byte(texto)) && len(texto) < 256<<10 {
			ct.remotoBruto = json.RawMessage(texto)
		}
	case "clique":
		if eco {
			repetirClique(i, texto)
		}
	case "huntWishlist":
		var w struct {
			ID string `json:"id"`
		}
		if json.Unmarshal([]byte(texto), &w) == nil {
			huntWishlist(i, w.ID)
		}
	case "googleRecusou":
		googleRecusou(i)
	case "ecoFalhou":
		if barraPront {
			nome, _ := json.Marshal(cab.Texto)
			barra.Eval(fmt.Sprintf("pimNota(%d, 'eco: ' + (%s || 'esse botão') + ' não está nesta tela')", i, nome))
		}
	}
}

// Repete nas outras contas o clique feito numa (os campos são relidos um a um: a página não escolhe o script).
func repetirClique(origem int, texto string) {
	var c struct {
		Caminho string  `json:"caminho"`
		Tag     string  `json:"tag"`
		Texto   string  `json:"texto"`
		Fx      float64 `json:"fx"`
		Fy      float64 `json:"fy"`
	}
	if json.Unmarshal([]byte(texto), &c) != nil {
		return
	}
	limitar := func(s string, n int) string {
		r := []rune(s)
		if len(r) > n {
			return string(r[:n])
		}
		return s
	}
	tag := strings.Map(func(r rune) rune {
		if r == '-' || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, strings.ToLower(c.Tag))
	clamp := func(v float64) float64 {
		if v < 0 || v != v {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	limpo, _ := json.Marshal(map[string]any{
		"caminho": limitar(c.Caminho, 2000), "tag": limitar(tag, 40), "texto": limitar(c.Texto, 80),
		"fx": clamp(c.Fx), "fy": clamp(c.Fy),
	})
	for _, ct := range contas {
		if ct.i != origem && ct.web != nil && ct.rel != nil && ct.rel.Conectado {
			ct.web.Eval("window.__pim && window.__pim.clique(" + string(limpo) + ")")
		}
	}
}

// Deixa a página igual ao que o programa quer (vale também depois que o jogo recarrega sozinho).
func sincronizar(ct *conta) {
	if ct == nil || ct.web == nil || ct.rel == nil {
		return
	}
	r := ct.rel
	radarSincronizar(ct)
	if r.Reduzir != cfg.Reduzir {
		ct.web.Eval(fmt.Sprintf("window.__pim && window.__pim.reduzir(%v)", cfg.Reduzir))
		r.Reduzir = cfg.Reduzir
	}
	if z := zoomDaConta(); r.Zoom != z {
		ct.web.Eval(fmt.Sprintf("window.__pim && window.__pim.zoom && window.__pim.zoom(%d)", z))
		r.Zoom = z
	}
	if r.Mudo != cfg.Mudo[ct.i] {
		ct.web.Eval(fmt.Sprintf("window.__pim && window.__pim.mudo(%v)", cfg.Mudo[ct.i]))
		r.Mudo = cfg.Mudo[ct.i]
	}
	if time.Since(ct.ultraEm) > 20*time.Second {
		querLigar := cfg.Ultra && (r.Ultra == "normal" || r.Ultra == "fora")
		querDesligar := !cfg.Ultra && (r.Ultra == "ligado" || r.Ultra == "escolhido")
		if querLigar || querDesligar {
			ct.web.Eval(fmt.Sprintf("window.__pim && window.__pim.ultra(%v)", cfg.Ultra))
			ct.ultraEm = time.Now()
		}
	}
	if huntAtual != nil && r.Hunt != cfg.Hunt && time.Since(ct.huntEm) > 30*time.Second {
		huntInjetar(ct)
		huntAplicar(ct, true) // a página ficou com a marca antiga (ex.: conta que estava fechada): acerta e recarrega
		ct.huntEm = time.Now()
		ct.rel = nil
		return
	}
	if rc := cfg.Recompra[ct.i]; len(rc) > 0 && !r.Recompra.Configurada {
		ct.web.Eval("window.__pim && window.__pim.recompra(" + string(rc) + ")")
		r.Recompra.Configurada = true // até o próximo relatório confirmar
	}
}

func layoutAtual() string {
	if cfg.Layout == "colunas" || cfg.Layout == "foco" {
		return cfg.Layout
	}
	return "grade"
}

func zoomDaConta() int {
	if cfg.Zoom < 50 || cfg.Zoom > 200 {
		return 100
	}
	return cfg.Zoom
}

// Liga o layout escolhido na barra: no "foco" só a conta selecionada aparece (as outras seguem rodando).
func aplicarLayout() {
	if cfg.Sel < 0 || cfg.Sel >= numContas {
		cfg.Sel = principal()
	}
	if cfg.Layout == "foco" {
		foco = cfg.Sel
		if contas[foco].web == nil || !contas[foco].aberta {
			mostrar(foco)
		}
	} else {
		foco = -1
	}
	salvarConfig()
	organizar()
	enviarEstado()
}

// Manda para a barra o retrato de tudo.
var ultimoEstadoBarra string

func enviarEstado() {
	if !barraPront || barra == nil {
		return
	}
	type cartao struct {
		I           int             `json:"i"`
		Nome        string          `json:"nome"`
		Ordem       int             `json:"ordem"`
		Aberta      bool            `json:"aberta"`
		Ligada      bool            `json:"ligada"`
		Web         bool            `json:"web"`
		Mudo        bool            `json:"mudo"`
		InicioMs    int64           `json:"inicioMs"`
		Rel         json.RawMessage `json:"rel"`
		RecompraCfg json.RawMessage `json:"recompraCfg"`
		Live        json.RawMessage `json:"live"`
	}
	var lista []cartao
	for _, ct := range contas {
		c := cartao{I: ct.i, Nome: cfg.Nomes[ct.i], Ordem: cfg.Ordem[ct.i], Aberta: ct.aberta && ct.web != nil,
			Ligada: ct.web != nil || ct.carregando, Web: ct.web != nil, Mudo: cfg.Mudo[ct.i]}
		if !ct.inicio.IsZero() {
			c.InicioMs = ct.inicio.UnixMilli()
		}
		if ct.web != nil && len(ct.relBruto) > 0 {
			c.Rel = ct.relBruto
		}
		if len(cfg.Recompra[ct.i]) > 0 {
			c.RecompraCfg = cfg.Recompra[ct.i]
		}
		c.Live = estadoLives(ct.i)
		lista = append(lista, c)
	}
	estado := map[string]any{
		"contas": lista, "eco": eco, "ultra": cfg.Ultra, "reduzir": cfg.Reduzir, "foco": foco, "layout": layoutAtual(), "sel": cfg.Sel, "zoom": zoomDaConta(),
		"hunt": cfg.Hunt, "huntBaixando": huntBaixando, "huntVersao": huntVersaoAtual(),
		"lives": modoLives, "quadrosLives": len(quadrosAtivos()), "autoLives": !cfg.AutoLivesDesligado, "principal": principal(), "memoriaMB": memoriaMB, "livesPreferidos": preferidos(), "livesResgate": cfg.LivesResgate, "livesSemVideo": !cfg.LivesComVideo,
		"celular": estadoCelularBarra(),
	}
	for k, v := range radarEstado() {
		estado[k] = v
	}
	dados, _ := json.Marshal(estado)
	if string(dados) == ultimoEstadoBarra {
		return // nada mudou: não faz a barra trabalhar à toa
	}
	ultimoEstadoBarra = string(dados)
	barra.Eval("window.pimAtualizar && window.pimAtualizar(" + string(dados) + ")")
}

func huntVersaoAtual() string {
	if huntAtual == nil {
		return ""
	}
	return huntAtual.versao
}

// Mostra um aviso curto na barra.
func avisarBarra(texto string) {
	if barraPront && barra != nil {
		lit, _ := json.Marshal(texto)
		barra.Eval("window.pimAviso && window.pimAviso(" + string(lit) + ")")
	}
}

// O Google às vezes recusa login em navegador embutido. Na primeira recusa, a conta passa a se identificar
// como o Chrome comum (sem o "Edg/" do WebView2) e volta para o jogo, para tentar de novo.
func aplicarUAComum(w *edge.Chromium) {
	st, err := w.GetSettings()
	if err != nil || st == nil {
		return
	}
	ua, err := st.GetUserAgent()
	if err != nil || ua == "" {
		return
	}
	if k := strings.Index(ua, " Edg/"); k >= 0 {
		ua = ua[:k]
	}
	if err := st.PutUserAgent(ua); err != nil {
		log.Printf("não consegui trocar o user agent: %v", err)
	}
}

func googleRecusou(i int) {
	ct := contas[i]
	if ct.web == nil {
		return
	}
	if !cfg.UAComum[i] {
		cfg.UAComum[i] = true
		salvarConfig()
		aplicarUAComum(ct.web)
		ct.web.Navigate(urlJogo)
		avisarBarra(cfg.Nomes[i] + ": o Google recusou o login. Ajustei o navegador desta conta; clique em Google de novo.")
		log.Printf("conta %d: Google recusou o login; user agent ajustado", i+1)
		return
	}
	avisarBarra(cfg.Nomes[i] + ": o Google recusou de novo. Entre pelo Discord ou com e-mail e senha do jogo nesta conta.")
}

// ───────────────────────── contas ─────────────────────────

func ordenadas() []*conta {
	l := append([]*conta(nil), contas[:]...)
	sort.SliceStable(l, func(a, b int) bool { return cfg.Ordem[l[a].i] < cfg.Ordem[l[b].i] })
	return l
}

// Dispõe os painéis: 1 = tela cheia, 2 = lado a lado, 3 = dois em cima e um embaixo, 4 = grade 2x2.
// Com uma conta ampliada (foco), só ela aparece; as outras continuam rodando escondidas.
func organizar() {
	var r rect
	pGetClientRect.Call(janela, uintptr(unsafe.Pointer(&r)))
	W, Htotal := r.right, r.bottom
	if W <= 0 || Htotal <= 0 {
		return
	}
	hBarra := int32(alturaBarra)
	if modal {
		hBarra = Htotal
	}
	pMoveWindow.Call(barraPn, 0, 0, uintptr(W), uintptr(hBarra), 1)
	recortarBarra(W)
	if barra != nil {
		barra.Resize()
	}
	H := Htotal - alturaBarra

	// layout "foco": só a conta selecionada; se ela estiver desligada, mostra as outras até ela voltar
	foco = -1
	if cfg.Layout == "foco" && cfg.Sel >= 0 && cfg.Sel < numContas && (contas[cfg.Sel].web != nil || contas[cfg.Sel].carregando) && contas[cfg.Sel].aberta {
		foco = cfg.Sel
	}
	// área das contas: a janela toda abaixo da barra, ou o que sobra embaixo da faixa de lives
	area := grade.Ret{X: 0, Y: alturaBarra, W: W, H: H}
	if modoLives && H > 0 {
		// aba de lives: uma faixa baixa de lives no topo (telas menores pesam menos) e as contas embaixo
		var lives []grade.Ret
		lives, area = grade.FaixaLives(W, H, alturaBarra, len(quadrosAtivos()))
		organizarLives(lives)
	} else {
		esconderLives()
	}
	var vis []*conta
	for _, ct := range ordenadas() {
		if ct.aberta && (ct.web != nil || ct.carregando) && (foco < 0 || ct.i == foco) {
			vis = append(vis, ct)
		}
	}
	mostrar := map[int]bool{}
	for _, ct := range vis {
		mostrar[ct.i] = true
	}
	for _, ct := range contas {
		if !mostrar[ct.i] {
			// só esconde a janela: o jogo continua rodando em segundo plano, sem ser desacelerado
			// pelo navegador (o que fazia o jogo achar que caiu e recarregar ao voltar)
			pShowWindow.Call(ct.painel, swHide)
		}
	}
	n := len(vis)
	if n == 0 || area.H <= 0 {
		return
	}
	for k, rr := range grade.Disposicao(cfg.Layout, area.W, area.H, area.Y, n) {
		ct := vis[k]
		pMoveWindow.Call(ct.painel, uintptr(rr.X), uintptr(rr.Y), uintptr(rr.W), uintptr(rr.H), 1)
		pShowWindow.Call(ct.painel, swShow)
		if ct.web != nil {
			ct.web.Show()
			ct.web.Resize()
		}
	}
}

// Mostra a conta (liga o navegador dela, se ainda não estiver ligado).
func mostrar(i int) {
	ct := contas[i]
	if ct.carregando {
		return
	}
	ct.aberta = true
	if ct.web != nil {
		organizar()
		return
	}
	if err := os.MkdirAll(pastaPerfil(i), 0o755); err != nil {
		erro("Não consegui criar a pasta do perfil:\n" + err.Error())
		ct.aberta = false
		return
	}
	ct.carregando = true
	organizar()
	w := edge.NewChromium()
	w.DataPath = pastaPerfil(i)
	w.MessageCallback = enfileirar(i)
	ok := w.Embed(ct.painel) // processa mensagens enquanto o WebView2 sobe
	ct.carregando = false
	pPostMessage.Call(janela, wmApp, 0, 0) // trata o que ficou na fila durante o carregamento
	if !ok {
		erro("Não consegui iniciar o navegador embutido (WebView2) da " + cfg.Nomes[i] + ".")
		ct.aberta = false
		organizar()
		return
	}
	ct.web = w
	ct.inicio = time.Now()
	ct.huntVersao = ""
	ct.rel = nil
	ct.relBruto = nil
	w.Init(jsHook)
	w.Init(jsXP)
	radarScripts(w)
	w.Init(jsJogo)
	w.Init(jsGoogle)
	if js := scriptRef(cfg.Ref[i]); js != "" {
		w.Init(js)
	}
	if cfg.UAComum[i] {
		aplicarUAComum(w)
	}
	huntInjetar(ct) // só roda com a /hunt ligada (marca 'pim-hunt' na página)
	w.Navigate(urlJogo)
	organizar()
	enviarEstado()
}

func alternar(i int) {
	ct := contas[i]
	if ct.web == nil || !ct.aberta {
		mostrar(i)
		return
	}
	ct.aberta = false // só esconde: a conta continua logada e rodando em segundo plano
	organizar()
}

// Fecha o navegador da conta de verdade (libera memória). Ao ligar de novo, o login continua salvo.
func desligar(i int) {
	ct := contas[i]
	if ct.web == nil {
		return
	}
	fecharLivesDaConta(i)
	fecharControlador(ct.web)
	ct.web = nil
	ct.aberta = false
	ct.rel = nil
	ct.relBruto = nil
	ct.inicio = time.Time{}
	if foco == i {
		foco = -1
	}
	organizar()
}

// ICoreWebView2Controller::Close (posição 24 da tabela do COM; a biblioteca não expõe).
func fecharControlador(w *edge.Chromium) {
	ctrl := w.GetController()
	if ctrl == nil {
		return
	}
	type tabela struct{ fn [26]uintptr }
	type objeto struct{ vtbl *tabela }
	o := (*objeto)(unsafe.Pointer(ctrl))
	syscall.SyscallN(o.vtbl.fn[24], uintptr(unsafe.Pointer(ctrl)))
}

// ───────────────────────── janela ─────────────────────────

func protegido(onde string) {
	if r := recover(); r != nil {
		log.Printf("ERRO em %s: %v\n%s", onde, r, debug.Stack())
		erro(fmt.Sprintf("Ocorreu um erro (%s): %v\n\nDetalhes em PokeIdleMulti.log, ao lado do .exe.", onde, r))
	}
}

func abrirLog() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(filepath.Dir(exe), "PokeIdleMulti.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	log.SetOutput(f)
	log.Printf("--- iniciado ---")
}

func wndProc(hwnd, m, wParam, lParam uintptr) uintptr {
	defer protegido("janela")
	switch m {
	case wmApp:
		tratarFila()
		return 0
	case wmTimer:
		for _, ct := range contas {
			sincronizar(ct)
		}
		medirMemoria()
		reciclarLives()
		giroCelular()
		enviarEstado()
		return 0
	case wmSize:
		if janela != 0 {
			organizar()
		}
		return 0
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, m, wParam, lParam)
	return r
}

func painelProc(hwnd, m, wParam, lParam uintptr) uintptr {
	defer protegido("painel")
	if m == wmSize {
		if hwnd == barraPn && barra != nil {
			barra.Resize()
		}
		redimensionarQuadro(hwnd)
		for _, ct := range contas {
			if ct != nil && ct.painel == hwnd && ct.web != nil {
				ct.web.Resize()
			}
		}
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, m, wParam, lParam)
	return r
}

// Ícone do programa (recurso 1, embutido pelo rsrc_windows_amd64.syso), no tamanho pedido.
func carregarIcone(tamanho int32) uintptr {
	const imageIcon, lrShared = 1, 0x8000
	h, _, _ := pLoadImage.Call(hInst, 1, imageIcon, uintptr(tamanho), uintptr(tamanho), lrShared)
	return h
}

// Barra de título escura (Windows 10 20H1+ e 11); no 11 também a cor da borda e da legenda.
func barraDeTituloEscura(hw uintptr) {
	if pDwmSetAttr.Find() != nil {
		return
	}
	um := int32(1)
	pDwmSetAttr.Call(hw, 20, uintptr(unsafe.Pointer(&um)), 4) // DWMWA_USE_IMMERSIVE_DARK_MODE
	legenda := uint32(rgb(0x14, 0x11, 0x1b))
	pDwmSetAttr.Call(hw, 35, uintptr(unsafe.Pointer(&legenda)), 4) // DWMWA_CAPTION_COLOR (Windows 11)
	borda := uint32(rgb(0x3a, 0x33, 0x50))
	pDwmSetAttr.Call(hw, 34, uintptr(unsafe.Pointer(&borda)), 4) // DWMWA_BORDER_COLOR (Windows 11)
}

// Cor no formato do Windows (0x00BBGGRR).
func rgb(r, g, b uint32) uintptr { return uintptr(r | g<<8 | b<<16) }

func pincel(cor uintptr) uintptr {
	h, _, _ := pCreateSolidBrush.Call(cor)
	if h == 0 {
		return colorBtnFace + 1
	}
	return h
}

func registrar(nome string, proc uintptr, cursor, icone, iconePeq, fundo uintptr) bool {
	wc := wndClassEx{lpfnWndProc: proc, hInstance: hInst, hIcon: icone, hIconSm: iconePeq, hCursor: cursor,
		hbrBackground: fundo, lpszClassName: u16(nome)}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	a, _, _ := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	return a != 0
}

func criar(classe, texto string, estilo uintptr, x, y, w, h int32, pai uintptr) uintptr {
	hw, _, _ := pCreateWindowEx.Call(0,
		uintptr(unsafe.Pointer(u16(classe))), uintptr(unsafe.Pointer(u16(texto))),
		estilo, uintptr(x), uintptr(y), uintptr(w), uintptr(h), pai, 0, hInst, 0)
	return hw
}

func main() {
	abrirLog()
	defer protegido("início")
	// O vídeo das lives escondidas não pode ser pausado (a Twitch só dá pontos com o vídeo rodando).
	// O resto das economias do navegador fica ligado: desenhar e rodar a 100% as contas e lives escondidas
	// travava o PC.
	os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", "--disable-background-media-suspend --autoplay-policy=no-user-gesture-required")
	if _, err := webviewloader.GetInstalledVersion(); err != nil {
		erro("O Microsoft Edge WebView2 Runtime não está instalado.\n\nBaixe em: https://developer.microsoft.com/microsoft-edge/webview2/\n(normalmente já vem no Windows 10/11)")
		return
	}
	carregarConfig()
	huntCarregar()
	if cfg.Celular.Ligado {
		ligarCelular()
	}

	hInst, _, _ = pGetModuleHandle.Call(0)
	cursor, _, _ := pLoadCursor.Call(0, idcArrow)
	// ícone grande (barra de tarefas, Alt+Tab) e pequeno (título da janela); sem o recurso, o genérico do Windows
	const smCxIcon, smCxSmIcon = 11, 49
	grande, _, _ := pGetSysMetrics.Call(smCxIcon)
	pequeno, _, _ := pGetSysMetrics.Call(smCxSmIcon)
	icone := carregarIcone(int32(grande))
	iconePeq := carregarIcone(int32(pequeno))
	if icone == 0 {
		icone, _, _ = pLoadIcon.Call(0, idiApplication)
		iconePeq = icone
	}
	// fundo da janela = a cor das bordas entre as telas; fundo dos painéis = o escuro do tema
	if !registrar("PokeIdleMulti", syscall.NewCallback(wndProc), cursor, icone, iconePeq, pincel(rgb(0x3a, 0x33, 0x50))) ||
		!registrar("PokeIdlePainel", syscall.NewCallback(painelProc), cursor, icone, iconePeq, pincel(rgb(0x0e, 0x0c, 0x13))) {
		erro("Falha ao registrar as janelas.")
		return
	}

	janela = criar("PokeIdleMulti", "PokeIdle MultiDeck", wsOverlappedWindow|wsClipChildren, -0x80000000, -0x80000000, 1280, 800, 0)
	barraDeTituloEscura(janela)
	for i := 0; i < numContas; i++ {
		contas[i] = &conta{i: i}
		contas[i].painel = criar("PokeIdlePainel", "", wsChild|wsClipChildren|wsClipSiblings, 0, alturaBarra, 10, 10, janela)
	}
	criarQuadros()
	barraPn = criar("PokeIdlePainel", "", wsChild|wsVisible|wsClipChildren|wsClipSiblings, 0, 0, 10, alturaBarra, janela)

	pShowWindow.Call(janela, swMaximize)
	pUpdateWindow.Call(janela)
	organizar()

	if exe, err := os.Executable(); err == nil {
		if _, err := os.Stat(filepath.Join(filepath.Dir(exe), "WebView2Loader.dll")); err != nil {
			erro("Falta o arquivo WebView2Loader.dll na mesma pasta do PokeIdleMulti.exe.\nEle vem junto com o programa (é da Microsoft): coloque os dois na mesma pasta.")
			return
		}
	}
	barra = edge.NewChromium()
	barra.DataPath = filepath.Join(pastaBase(), "Barra")
	barra.MessageCallback = enfileirar(-1)
	if !barra.Embed(barraPn) {
		erro("Não consegui iniciar o navegador embutido (WebView2).")
		return
	}
	barra.Resize()
	barra.NavigateToString(radarPaginaBarra(htmlBarra))
	iniciarAvisos() // avisos do Radar de Mercado (escondido até chegar o primeiro)
	pSetTimer.Call(janela, timerID, 1000, 0)
	if cfg.Hunt {
		huntBaixarAsync(huntAtual == nil) // baixa se faltar, ou só confere se há versão nova
	}

	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMsg.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMsg.Call(uintptr(unsafe.Pointer(&m)))
	}
}
