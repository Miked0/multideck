package remoto

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func pedido(s *Servidor, metodo, caminho, corpo, ip, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(metodo, caminho, strings.NewReader(corpo))
	r.RemoteAddr = net.JoinHostPort(ip, "5555")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func parear(t *testing.T, s *Servidor) string {
	t.Helper()
	pin := s.NovoPIN()
	w := pedido(s, "POST", "/api/parear", `{"pin":"`+pin+`","nome":"Moto"}`, "100.101.1.2", "")
	if w.Code != 200 {
		t.Fatalf("parear: %d %s", w.Code, w.Body)
	}
	var r struct{ Token string }
	_ = json.Unmarshal(w.Body.Bytes(), &r)
	if len(r.Token) != 64 {
		t.Fatalf("token estranho: %q", r.Token)
	}
	return r.Token
}

func TestOrigemPermitida(t *testing.T) {
	casos := []struct {
		ip  string
		lan bool
		ok  bool
	}{
		{"127.0.0.1", false, true},
		{"::1", false, true},
		{"100.64.0.1", false, true},
		{"100.127.255.254", false, true},
		{"100.128.0.1", false, false},
		{"fd7a:115c:a1e0::5", false, true},
		{"192.168.0.10", false, false},
		{"192.168.0.10", true, true},
		{"8.8.8.8", true, false},
	}
	for _, c := range casos {
		if got := OrigemPermitida(net.ParseIP(c.ip), c.lan); got != c.ok {
			t.Errorf("%s lan=%v: %v, queria %v", c.ip, c.lan, got, c.ok)
		}
	}
}

func TestForaDaRedeRecusa(t *testing.T) {
	s := &Servidor{}
	if w := pedido(s, "GET", "/api/ping", "", "8.8.8.8", ""); w.Code != 403 {
		t.Fatalf("internet devia ser recusada: %d", w.Code)
	}
}

func TestPareamentoETokenGuardadoSoComoHash(t *testing.T) {
	var mudou []Aparelho
	s := &Servidor{AoMudar: func(l []Aparelho) { mudou = l }}
	tok := parear(t, s)
	if len(mudou) != 1 || mudou[0].Nome != "Moto" {
		t.Fatalf("AoMudar: %+v", mudou)
	}
	if strings.Contains(mudou[0].Hash, tok) || mudou[0].Hash != hashToken(tok) {
		t.Fatal("o token não pode ser guardado em claro")
	}
	if p, _ := s.PIN(); p != "" {
		t.Fatal("o código deve valer para um pareamento só")
	}
	if w := pedido(s, "GET", "/api/estado", "", "100.101.1.2", tok); w.Code != 200 {
		t.Fatalf("estado com token: %d", w.Code)
	}
	if w := pedido(s, "GET", "/api/estado", "", "100.101.1.2", strings.Repeat("a", 64)); w.Code != 401 {
		t.Fatalf("token falso: %d", w.Code)
	}
	if w := pedido(s, "GET", "/api/estado", "", "100.101.1.2", ""); w.Code != 401 {
		t.Fatalf("sem token: %d", w.Code)
	}
}

func TestPINErradoEsgotaTentativas(t *testing.T) {
	s := &Servidor{}
	pin := s.NovoPIN()
	errado := "000000"
	if pin == errado {
		errado = "111111"
	}
	for i := 0; i < maxTentativas; i++ {
		if w := pedido(s, "POST", "/api/parear", `{"pin":"`+errado+`"}`, "127.0.0.1", ""); w.Code != 403 {
			t.Fatalf("tentativa %d: %d", i, w.Code)
		}
	}
	if w := pedido(s, "POST", "/api/parear", `{"pin":"`+pin+`"}`, "127.0.0.1", ""); w.Code != 403 {
		t.Fatalf("depois de esgotar, nem o certo vale: %d", w.Code)
	}
}

func TestPINVence(t *testing.T) {
	agora := time.Now()
	s := &Servidor{Agora: func() time.Time { return agora }}
	pin := s.NovoPIN()
	agora = agora.Add(validadePIN + time.Second)
	if w := pedido(s, "POST", "/api/parear", `{"pin":"`+pin+`"}`, "127.0.0.1", ""); w.Code != 403 {
		t.Fatalf("código vencido aceito: %d", w.Code)
	}
}

func TestComandosVaoParaAFila(t *testing.T) {
	s := &Servidor{}
	tok := parear(t, s)
	bons := []string{
		`{"conta":0,"t":"hunt.select","slug":"vulcao"}`,
		`{"conta":2,"t":"team.active","pokemonId":7}`,
		`{"conta":1,"t":"auto.set","campos":{"autoBallSemParar":true}}`,
		`{"conta":0,"t":"radar","radar":{"on":false}}`,
	}
	for _, b := range bons {
		if w := pedido(s, "POST", "/api/cmd", b, "100.101.1.2", tok); w.Code != 202 {
			t.Fatalf("%s: %d", b, w.Code)
		}
	}
	ruins := []string{
		`{"conta":9,"t":"hunt.select","slug":"x"}`,
		`{"conta":0,"t":"hunt.select"}`,
		`{"conta":0,"t":"market.comprar"}`,
		`{"conta":0,"t":"auto.set","campos":{}}`,
		`{"conta":0,"t":"radar"}`,
		`lixo`,
	}
	for _, b := range ruins {
		if w := pedido(s, "POST", "/api/cmd", b, "100.101.1.2", tok); w.Code != 400 {
			t.Fatalf("%s devia ser recusado: %d", b, w.Code)
		}
	}
	if w := pedido(s, "POST", "/api/cmd", bons[0], "100.101.1.2", ""); w.Code != 401 {
		t.Fatalf("comando sem token: %d", w.Code)
	}
	l := s.Comandos()
	if len(l) != 4 || l[0].Slug != "vulcao" || l[1].PokemonID != 7 || l[3].Radar.On == nil || *l[3].Radar.On {
		t.Fatalf("fila: %+v", l)
	}
	if len(s.Comandos()) != 0 {
		t.Fatal("a fila devia esvaziar")
	}
}

func TestEstadoDevolveOUltimoRetrato(t *testing.T) {
	s := &Servidor{}
	tok := parear(t, s)
	s.DefinirEstado([]byte(`{"contas":[{"nick":"Miike"}]}`))
	w := pedido(s, "GET", "/api/estado", "", "127.0.0.1", tok)
	if !strings.Contains(w.Body.String(), "Miike") {
		t.Fatalf("estado: %s", w.Body)
	}
}

func TestAparelhosCarregadosDoConfigContinuamValendo(t *testing.T) {
	s := &Servidor{}
	tok := parear(t, s)
	l := s.Aparelhos()
	s2 := &Servidor{}
	s2.DefinirAparelhos(l)
	if w := pedido(s2, "GET", "/api/estado", "", "127.0.0.1", tok); w.Code != 200 {
		t.Fatalf("depois de reabrir: %d", w.Code)
	}
	s2.DefinirAparelhos(nil)
	if w := pedido(s2, "GET", "/api/estado", "", "127.0.0.1", tok); w.Code != 401 {
		t.Fatalf("depois de revogar: %d", w.Code)
	}
}

var _ http.Handler = (*Servidor)(nil)
