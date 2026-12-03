// Package regras guarda as decisões do PokeIdle Multi que não dependem do Windows nem da tela,
// para poderem ser testadas sozinhas.
package regras

import (
	"regexp"
	"strings"
	"time"
)

// Oficial é um streamer oficial do jogo que está no ar.
type Oficial struct {
	Canal string `json:"canal"`
	Nome  string `json:"nome"`
}

// Situacao é o que o jogo informa sobre uma plataforma: quem está no ar e quais oficiais estão fora do ar.
type Situacao struct {
	NoAr []Oficial `json:"noAr"`
	Fora []string  `json:"fora"`
}

// Escolhedor decide a live de cada vaga. Guarda há quanto tempo cada vaga está com o canal fora do ar.
type Escolhedor struct {
	Preferidos []string      // na ordem; vazio = sem preferência
	Tolerancia time.Duration // quanto esperar um oficial fora do ar antes de trocar
	offline    map[string]time.Time
}

// Decidir devolve o canal novo para a vaga (ou "" para não mexer) e o motivo:
// "vaga vazia", "preferido no ar" ou "saiu do ar". vaga identifica a vaga (ex.: "0/kick2"),
// evitar são os canais que não podem ser escolhidos (a outra vaga do mesmo site na mesma conta).
func (e *Escolhedor) Decidir(vaga, canal string, evitar []string, x *Situacao, agora time.Time) (string, string) {
	if x == nil {
		return "", ""
	}
	if e.offline == nil {
		e.offline = map[string]time.Time{}
	}
	proibido := map[string]bool{}
	for _, c := range evitar {
		proibido[strings.ToLower(c)] = true
	}
	// candidatos: oficiais no ar, menos o canal atual e os proibidos; o melhor preferido e o primeiro qualquer
	melhor, melhorPos, primeiro := "", 1<<30, ""
	for _, o := range x.NoAr {
		c := o.Canal
		if c == "" || proibido[strings.ToLower(c)] || !CanalValido(c) {
			continue
		}
		if primeiro == "" {
			primeiro = c
		}
		if p := e.posPreferido(c, o.Nome); p >= 0 && p < melhorPos {
			melhor, melhorPos = c, p
		}
	}
	escolha := melhor
	if escolha == "" {
		escolha = primeiro
	}

	if canal == "" { // vaga vazia
		delete(e.offline, vaga)
		return escolha, "vaga vazia"
	}
	for _, o := range x.NoAr { // no ar: só sobe para um preferido melhor
		if strings.EqualFold(o.Canal, canal) {
			delete(e.offline, vaga)
			atual := e.posPreferido(o.Canal, o.Nome)
			if melhor != "" && (atual < 0 || melhorPos < atual) {
				return melhor, "preferido no ar"
			}
			return "", ""
		}
	}
	oficial := false
	for _, f := range x.Fora {
		oficial = oficial || strings.EqualFold(f, canal)
	}
	if !oficial { // não é oficial: escolha sua, não mexe
		delete(e.offline, vaga)
		return "", ""
	}
	// oficial fora do ar: tolerância antes de trocar
	desde, ok := e.offline[vaga]
	if !ok {
		e.offline[vaga] = agora
		return "", ""
	}
	if agora.Sub(desde) < e.Tolerancia || escolha == "" {
		return "", ""
	}
	delete(e.offline, vaga)
	return escolha, "saiu do ar"
}

var reCanal = regexp.MustCompile(`^[A-Za-z0-9_\-]{2,40}$`)

// CanalValido diz se o texto pode ser nome de canal da Twitch/Kick.
func CanalValido(c string) bool { return reCanal.MatchString(c) }

// tira acento e tudo que não for letra/número: "Biscoitão" -> "biscoitao"
func Normalizar(s string) string {
	troca := map[rune]rune{'á': 'a', 'à': 'a', 'â': 'a', 'ã': 'a', 'ä': 'a', 'é': 'e', 'ê': 'e', 'è': 'e', 'í': 'i', 'î': 'i', 'ó': 'o', 'ô': 'o', 'õ': 'o', 'ö': 'o', 'ú': 'u', 'ü': 'u', 'ç': 'c', 'ñ': 'n'}
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if t, ok := troca[r]; ok {
			r = t
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// posição do canal na lista de preferidos (-1 = não é preferido)
func (e *Escolhedor) posPreferido(canal, nome string) int {
	c, n := Normalizar(canal), Normalizar(nome)
	for k, p := range e.Preferidos {
		t := Normalizar(p)
		if t == "" {
			continue
		}
		if c == t || n == t || (len(t) >= 4 && (strings.HasPrefix(c, t) || strings.HasPrefix(n, t))) {
			return k
		}
	}
	return -1
}

// Principal é a conta do primeiro cartão da barra (a de menor posição em ordem[conta]).
func Principal(ordem []int) int {
	p := 0
	for i := 1; i < len(ordem); i++ {
		if ordem[i] < ordem[p] {
			p = i
		}
	}
	return p
}
