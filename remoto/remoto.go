// Package remoto é o canal entre o app do celular e o PokeIdle Multi.
//
// Segurança:
//   - só aceita conexões do próprio PC e da rede do Tailscale (100.64.0.0/10 e fd7a:115c:a1e0::/48);
//     a rede local (Wi-Fi) só se o usuário ligar essa opção;
//   - parear exige o código de 6 dígitos mostrado na barra do programa (vale 10 min, 5 tentativas);
//   - depois de parear o app usa um token aleatório; o programa guarda só o hash (SHA-256) dele;
//   - o celular só consegue pedir o que a página do jogo já aceita (hunt, pokémon ativo, automações)
//     e ligar/desligar o Radar e a compra automática.
//
// O programa (thread da janela) chama DefinirEstado com o retrato das contas e lê Comandos a cada
// segundo; o servidor HTTP roda nas goroutines dele e nunca mexe na janela nem nos navegadores.
package remoto

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Aparelho é um celular pareado (o token em si nunca é guardado, só o hash).
type Aparelho struct {
	Nome  string `json:"nome"`
	Hash  string `json:"hash"`
	Desde string `json:"desde"`
}

// Comando é o que o celular pediu; o programa executa na thread da janela.
type Comando struct {
	Conta     int            `json:"conta"`
	T         string         `json:"t"` // hunt.select | team.active | auto.set | radar
	Slug      string         `json:"slug,omitempty"`
	PokemonID int            `json:"pokemonId,omitempty"`
	Campos    map[string]any `json:"campos,omitempty"`
	Radar     *Radar         `json:"radar,omitempty"`
}

// Radar: o que o celular pode mudar no Radar de Mercado (nil = não mexe).
type Radar struct {
	On       *bool `json:"on,omitempty"`
	CompraOn *bool `json:"compraOn,omitempty"`
	Travado  *bool `json:"travado,omitempty"`
}

// Servidor guarda o estado e a fila; é seguro para usar de várias goroutines.
type Servidor struct {
	mu          sync.Mutex
	estado      []byte
	fila        []Comando
	aparelhos   []Aparelho
	pin         string
	pinAte      time.Time
	tentativas  int
	PermitirLAN bool
	Pagina      []byte             // a tela do celular (web/celular.html)
	AoMudar     func(l []Aparelho) // chamado (fora do lock) quando um aparelho é pareado
	Agora       func() time.Time   // para os testes
	Registrar   func(format string, a ...any)
}

const (
	validadePIN   = 10 * time.Minute
	maxTentativas = 5
	maxFila       = 50
)

func (s *Servidor) agora() time.Time {
	if s.Agora != nil {
		return s.Agora()
	}
	return time.Now()
}

func (s *Servidor) log(format string, a ...any) {
	if s.Registrar != nil {
		s.Registrar(format, a...)
	}
}

// DefinirAparelhos carrega os aparelhos já pareados (do config).
func (s *Servidor) DefinirAparelhos(l []Aparelho) {
	s.mu.Lock()
	s.aparelhos = append([]Aparelho(nil), l...)
	s.mu.Unlock()
}

// Aparelhos devolve a lista atual.
func (s *Servidor) Aparelhos() []Aparelho {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Aparelho(nil), s.aparelhos...)
}

// NovoPIN sorteia um código de 6 dígitos válido por 10 min (a barra mostra).
func (s *Servidor) NovoPIN() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return ""
	}
	s.mu.Lock()
	s.pin = fmt.Sprintf("%06d", n.Int64())
	s.pinAte = s.agora().Add(validadePIN)
	s.tentativas = 0
	p := s.pin
	s.mu.Unlock()
	return p
}

// PIN devolve o código atual e até quando vale ("" se não há ou venceu).
func (s *Servidor) PIN() (string, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pin == "" || s.agora().After(s.pinAte) {
		return "", time.Time{}
	}
	return s.pin, s.pinAte
}

// DefinirEstado troca o retrato das contas que o celular recebe em /api/estado.
func (s *Servidor) DefinirEstado(j []byte) {
	s.mu.Lock()
	s.estado = j
	s.mu.Unlock()
}

// Comandos esvazia a fila (o programa chama a cada segundo).
func (s *Servidor) Comandos() []Comando {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.fila
	s.fila = nil
	return l
}

// OrigemPermitida: o próprio PC e o Tailscale sempre; a rede local só com permitirLAN.
func OrigemPermitida(ip net.IP, permitirLAN bool) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	_, ts4, _ := net.ParseCIDR("100.64.0.0/10")
	_, ts6, _ := net.ParseCIDR("fd7a:115c:a1e0::/48")
	if ts4.Contains(ip) || ts6.Contains(ip) {
		return true
	}
	return permitirLAN && ip.IsPrivate()
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func (s *Servidor) autorizado(r *http.Request) bool {
	t := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if len(t) < 32 {
		return false
	}
	h := hashToken(t)
	s.mu.Lock()
	defer s.mu.Unlock()
	ok := false
	for _, a := range s.aparelhos {
		if subtle.ConstantTimeCompare([]byte(a.Hash), []byte(h)) == 1 {
			ok = true
		}
	}
	return ok
}

func escreverJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// ServeHTTP: / (tela), POST /api/parear, GET /api/estado, POST /api/cmd.
func (s *Servidor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if !OrigemPermitida(net.ParseIP(host), s.PermitirLAN) {
		http.Error(w, "origem não permitida", http.StatusForbidden)
		return
	}
	// a tela de pareamento do app roda de dentro do APK (origem "null"): libera o pareamento e a API
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	switch r.URL.Path {
	case "/", "/index.html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(s.Pagina)
	case "/api/ping":
		escreverJSON(w, http.StatusOK, map[string]any{"ok": true, "app": "PokeIdle Multi"})
	case "/api/parear":
		s.parear(w, r)
	case "/api/estado":
		if !s.autorizado(r) {
			escreverJSON(w, http.StatusUnauthorized, map[string]string{"erro": "pareie de novo"})
			return
		}
		s.mu.Lock()
		e := s.estado
		s.mu.Unlock()
		if e == nil {
			e = []byte(`{"contas":[]}`)
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(e)
	case "/api/cmd":
		if r.Method != http.MethodPost {
			http.Error(w, "use POST", http.StatusMethodNotAllowed)
			return
		}
		if !s.autorizado(r) {
			escreverJSON(w, http.StatusUnauthorized, map[string]string{"erro": "pareie de novo"})
			return
		}
		var c Comando
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&c); err != nil || !valido(c) {
			escreverJSON(w, http.StatusBadRequest, map[string]string{"erro": "comando inválido"})
			return
		}
		s.mu.Lock()
		if len(s.fila) >= maxFila {
			s.mu.Unlock()
			escreverJSON(w, http.StatusTooManyRequests, map[string]string{"erro": "calma: muitos comandos de uma vez"})
			return
		}
		s.fila = append(s.fila, c)
		s.mu.Unlock()
		escreverJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
	default:
		http.NotFound(w, r)
	}
}

// valido confere o formato; quem decide o que a página do jogo aceita é ela (jogo.js).
func valido(c Comando) bool {
	if c.Conta < 0 || c.Conta > 3 {
		return false
	}
	switch c.T {
	case "hunt.select":
		return c.Slug != "" && len(c.Slug) <= 80
	case "team.active":
		return c.PokemonID > 0
	case "auto.set":
		return len(c.Campos) > 0 && len(c.Campos) <= 20
	case "radar":
		return c.Radar != nil
	}
	return false
}

func (s *Servidor) parear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "use POST", http.StatusMethodNotAllowed)
		return
	}
	var p struct {
		PIN  string `json:"pin"`
		Nome string `json:"nome"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&p); err != nil {
		escreverJSON(w, http.StatusBadRequest, map[string]string{"erro": "pedido inválido"})
		return
	}
	s.mu.Lock()
	if s.pin == "" || s.agora().After(s.pinAte) || s.tentativas >= maxTentativas {
		s.mu.Unlock()
		escreverJSON(w, http.StatusForbidden, map[string]string{"erro": "código vencido: abra 📱 Celular na barra do PC para gerar outro"})
		return
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(p.PIN)), []byte(s.pin)) != 1 {
		s.tentativas++
		resta := maxTentativas - s.tentativas
		s.mu.Unlock()
		escreverJSON(w, http.StatusForbidden, map[string]string{"erro": fmt.Sprintf("código errado (%d tentativa(s) restante(s))", resta)})
		return
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		s.mu.Unlock()
		escreverJSON(w, http.StatusInternalServerError, map[string]string{"erro": "falha ao gerar o token"})
		return
	}
	token := hex.EncodeToString(b)
	nome := strings.TrimSpace(p.Nome)
	if nome == "" || len(nome) > 40 {
		nome = "Celular"
	}
	s.aparelhos = append(s.aparelhos, Aparelho{Nome: nome, Hash: hashToken(token), Desde: s.agora().Format("02/01/2006 15:04")})
	s.pin = "" // um código, um pareamento
	l := append([]Aparelho(nil), s.aparelhos...)
	s.mu.Unlock()
	s.log("celular pareado: %s", nome)
	if s.AoMudar != nil {
		s.AoMudar(l)
	}
	escreverJSON(w, http.StatusOK, map[string]string{"token": token})
}
