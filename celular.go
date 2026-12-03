package main

// Canal do app do celular (ver remoto/). Liga um servidor HTTP que só atende o próprio PC e a rede do
// Tailscale; o celular pareado vê o estado das contas e pede troca de hunt, pokémon ativo, automações
// e os botões do Radar. Tudo que mexe nas páginas acontece aqui, na thread da janela (wmTimer).

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"

	"pokeidle-multi/remoto"
)

//go:embed web/celular.html
var htmlCelular []byte

type configCelular struct {
	Ligado    bool              `json:"ligado"`
	Porta     int               `json:"porta,omitempty"`
	LAN       bool              `json:"lan,omitempty"` // aceitar também a rede local (Wi-Fi de casa)
	Aparelhos []remoto.Aparelho `json:"aparelhos,omitempty"`
}

const portaCelularPadrao = 8787

var (
	srvCelular  *remoto.Servidor
	httpCelular *http.Server
	erroCelular string
	// o servidor avisa da thread dele que um celular pareou; a janela salva no próximo giro
	celularPareou = make(chan []remoto.Aparelho, 4)
)

func portaCelular() int {
	if p := cfg.Celular.Porta; p >= 1024 && p <= 65535 {
		return p
	}
	return portaCelularPadrao
}

func ligarCelular() {
	desligarCelular()
	erroCelular = ""
	s := &remoto.Servidor{
		PermitirLAN: cfg.Celular.LAN,
		Pagina:      htmlCelular,
		Registrar:   log.Printf,
		AoMudar: func(l []remoto.Aparelho) {
			select {
			case celularPareou <- l:
			default:
			}
		},
	}
	s.DefinirAparelhos(cfg.Celular.Aparelhos)
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", portaCelular()))
	if err != nil {
		erroCelular = fmt.Sprintf("não consegui abrir a porta %d (outro programa usando?)", portaCelular())
		log.Printf("celular: %v", err)
		return
	}
	h := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
	srvCelular, httpCelular = s, h
	go func() {
		defer protegido("celular")
		if err := h.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("celular: servidor parou: %v", err)
		}
	}()
	log.Printf("celular: ouvindo na porta %d (LAN: %v)", portaCelular(), cfg.Celular.LAN)
}

func desligarCelular() {
	if httpCelular != nil {
		_ = httpCelular.Close()
	}
	srvCelular, httpCelular = nil, nil
}

var (
	endCacheEm              time.Time
	endCacheTS, endCacheLAN []string
)

// Endereços que o celular pode usar: os do Tailscale e (se liberado) os da rede local (relidos a cada 30 s).
func enderecosCelular() (tailscale, lan []string) {
	if time.Since(endCacheEm) < 30*time.Second {
		return endCacheTS, endCacheLAN
	}
	defer func() { endCacheEm, endCacheTS, endCacheLAN = time.Now(), tailscale, lan }()
	ifs, _ := net.InterfaceAddrs()
	for _, a := range ifs {
		ipn, ok := a.(*net.IPNet)
		if !ok || ipn.IP.IsLoopback() {
			continue
		}
		ip := ipn.IP
		end := fmt.Sprintf("http://%s/", net.JoinHostPort(ip.String(), fmt.Sprint(portaCelular())))
		if remoto.OrigemPermitida(ip, false) {
			if ip.To4() != nil { // o IPv4 do Tailscale é o mais fácil de digitar
				tailscale = append(tailscale, end)
			}
		} else if ip.To4() != nil && ip.IsPrivate() {
			lan = append(lan, end)
		}
	}
	return
}

// Chamado a cada segundo (wmTimer): salva pareamentos, publica o estado e executa os pedidos.
func giroCelular() {
	select {
	case l := <-celularPareou:
		cfg.Celular.Aparelhos = l
		salvarConfig()
		avisarBarra("📱 Celular pareado: " + l[len(l)-1].Nome)
		enviarEstado()
	default:
	}
	if srvCelular == nil {
		return
	}
	srvCelular.DefinirEstado(estadoCelular())
	for _, c := range srvCelular.Comandos() {
		executarDoCelular(c)
	}
}

func estadoCelular() []byte {
	type contaCel struct {
		I      int             `json:"i"`
		Nome   string          `json:"nome"`
		Ligada bool            `json:"ligada"`
		Rel    json.RawMessage `json:"rel,omitempty"`
		Jogo   json.RawMessage `json:"jogo,omitempty"`
	}
	l := []contaCel{}
	for _, ct := range ordenadas() {
		c := contaCel{I: ct.i, Nome: cfg.Nomes[ct.i], Ligada: ct.web != nil}
		if ct.web != nil {
			c.Rel = enxugarRel(ct.relBruto)
			c.Jogo = ct.remotoBruto
		}
		l = append(l, c)
	}
	e := map[string]any{"app": "PokeIdle Multi", "agora": time.Now().UnixMilli(), "principal": principal(), "contas": l}
	for k, v := range radarCelularEstado() {
		e[k] = v
	}
	b, _ := json.Marshal(e)
	return b
}

// O relatório da conta tem coisas que o celular não usa (lives etc.): manda só o que a tela mostra.
func enxugarRel(bruto json.RawMessage) json.RawMessage {
	if len(bruto) == 0 {
		return nil
	}
	var r map[string]json.RawMessage
	if json.Unmarshal(bruto, &r) != nil {
		return nil
	}
	m := map[string]json.RawMessage{}
	for _, k := range []string{"conectado", "login", "nick", "ouro", "xpH", "xpMedindo", "nivel", "radar"} {
		if v, ok := r[k]; ok {
			m[k] = v
		}
	}
	b, _ := json.Marshal(m)
	return b
}

func executarDoCelular(c remoto.Comando) {
	if c.Conta < 0 || c.Conta >= numContas {
		return
	}
	ct := contas[c.Conta]
	if c.T == "radar" {
		radarDoCelular(c)
		return
	}
	if ct.web == nil {
		return
	}
	var pedido any
	switch c.T {
	case "hunt.select":
		pedido = map[string]any{"t": c.T, "slug": c.Slug}
	case "team.active":
		pedido = map[string]any{"t": c.T, "pokemonId": c.PokemonID}
	case "auto.set":
		pedido = map[string]any{"t": c.T, "campos": c.Campos}
	default:
		return
	}
	b, err := json.Marshal(pedido)
	if err != nil {
		return
	}
	ct.web.Eval("window.__pim && window.__pim.remoto && window.__pim.remoto(" + string(b) + ")")
	log.Printf("celular: %s na conta %s", c.T, cfg.Nomes[c.Conta])
}

// Estado do canal para a tela 📱 Celular da barra.
func estadoCelularBarra() map[string]any {
	ts, lan := enderecosCelular()
	ap := []map[string]string{}
	for _, a := range cfg.Celular.Aparelhos {
		ap = append(ap, map[string]string{"nome": a.Nome, "desde": a.Desde})
	}
	e := map[string]any{"ligado": srvCelular != nil, "porta": portaCelular(), "lan": cfg.Celular.LAN,
		"tailscale": ts, "rede": lan, "aparelhos": ap, "erro": erroCelular}
	if srvCelular != nil {
		if p, ate := srvCelular.PIN(); p != "" {
			e["pin"] = p
			e["pinAte"] = ate.UnixMilli()
		}
	}
	return e
}

// Pedidos da tela 📱 Celular da barra.
func comandoCelular(acao string, on bool, valor int) {
	switch acao {
	case "ligar":
		cfg.Celular.Ligado = on
		if on {
			ligarCelular()
			if srvCelular != nil {
				srvCelular.NovoPIN()
			}
		} else {
			desligarCelular()
		}
	case "lan":
		cfg.Celular.LAN = on
		if srvCelular != nil {
			ligarCelular()
		}
	case "porta":
		if valor >= 1024 && valor <= 65535 {
			cfg.Celular.Porta = valor
			if srvCelular != nil {
				ligarCelular()
			}
		}
	case "pin":
		if srvCelular != nil {
			srvCelular.NovoPIN()
		}
	case "revogar":
		cfg.Celular.Aparelhos = nil
		if srvCelular != nil {
			srvCelular.DefinirAparelhos(nil)
		}
		avisarBarra("📱 Todos os celulares foram desconectados: pareie de novo para usar.")
	default:
		return
	}
	salvarConfig()
	enviarEstado()
}
