package regras

import (
	"testing"
	"time"
)

var t0 = time.Unix(1000, 0)

func novo() *Escolhedor {
	return &Escolhedor{Preferidos: []string{"yoda", "biscoitao", "keenzy", "axt"}, Tolerancia: time.Minute}
}

func sit(noAr []string, fora ...string) *Situacao {
	s := &Situacao{Fora: fora}
	for _, c := range noAr {
		s.NoAr = append(s.NoAr, Oficial{Canal: c})
	}
	return s
}

func TestVagaVaziaPegaOPrimeiroPreferidoNoAr(t *testing.T) {
	e := novo()
	got, motivo := e.Decidir("0/twitch", "", nil, sit([]string{"gaules", "keenzy_tv", "yoda"}), t0)
	if got != "yoda" || motivo != "vaga vazia" {
		t.Fatalf("= %q (%s), quero yoda (vaga vazia)", got, motivo)
	}
}

func TestSemPreferidoNoArPegaQualquerOficial(t *testing.T) {
	if got, _ := novo().Decidir("0/twitch", "", nil, sit([]string{"gaules"}), t0); got != "gaules" {
		t.Fatalf("= %q, quero gaules", got)
	}
}

func TestNaoRepeteOCanalDaOutraVagaDaKick(t *testing.T) {
	got, _ := novo().Decidir("0/kick2", "", []string{"Yoda"}, sit([]string{"yoda", "axt"}), t0)
	if got != "axt" {
		t.Fatalf("= %q, quero axt (yoda já está na outra vaga)", got)
	}
}

func TestSobeParaPreferidoMelhorMasNaoParaPior(t *testing.T) {
	e := novo()
	if got, m := e.Decidir("0/twitch", "gaules", nil, sit([]string{"gaules", "axt"}), t0); got != "axt" || m != "preferido no ar" {
		t.Fatalf("de gaules = %q (%s), quero axt (preferido no ar)", got, m)
	}
	if got, _ := e.Decidir("0/twitch", "keenzy", nil, sit([]string{"keenzy", "axt"}), t0); got != "" {
		t.Fatalf("de keenzy = %q, quero ficar (axt vem depois na lista)", got)
	}
	if got, _ := e.Decidir("0/twitch", "keenzy", nil, sit([]string{"keenzy", "yoda"}), t0); got != "yoda" {
		t.Fatalf("de keenzy = %q, quero yoda", got)
	}
}

func TestOficialForaDoArSoTrocaDepoisDaTolerancia(t *testing.T) {
	e := novo()
	s := sit([]string{"gaules"}, "yoda")
	for _, d := range []time.Duration{0, 30 * time.Second, 59 * time.Second} {
		if got, _ := e.Decidir("0/twitch", "yoda", nil, s, t0.Add(d)); got != "" {
			t.Fatalf("aos %v trocou para %q; quero esperar 1 min", d, got)
		}
	}
	if got, m := e.Decidir("0/twitch", "yoda", nil, s, t0.Add(61*time.Second)); got != "gaules" || m != "saiu do ar" {
		t.Fatalf("depois de 1 min = %q (%s), quero gaules (saiu do ar)", got, m)
	}
}

func TestVoltouAoArZeraAEspera(t *testing.T) {
	e := novo()
	fora, voltou := sit([]string{"gaules"}, "axt"), sit([]string{"axt", "gaules"})
	e.Decidir("0/twitch", "axt", nil, fora, t0)
	e.Decidir("0/twitch", "axt", nil, voltou, t0.Add(40*time.Second))
	if got, _ := e.Decidir("0/twitch", "axt", nil, fora, t0.Add(80*time.Second)); got != "" {
		t.Fatalf("= %q; voltou ao ar no meio, a espera recomeça", got)
	}
}

func TestCanalEscolhidoAMaoNuncaETrocado(t *testing.T) {
	e := novo()
	for k := 0; k < 3; k++ {
		if got, _ := e.Decidir("0/twitch", "meucanal", nil, sit([]string{"yoda"}), t0.Add(time.Duration(k)*time.Hour)); got != "" {
			t.Fatalf("trocou o canal manual para %q", got)
		}
	}
}

func TestNinguemNoArNaoTroca(t *testing.T) {
	e := novo()
	s := sit(nil, "x1")
	e.Decidir("0/kick", "x1", nil, s, t0)
	if got, _ := e.Decidir("0/kick", "x1", nil, s, t0.Add(time.Hour)); got != "" {
		t.Fatalf("= %q sem ninguém no ar", got)
	}
}

func TestNomesComAcentoEPrefixo(t *testing.T) {
	e := novo()
	casos := map[[2]string]string{
		{"Biscoitao", "Biscoitão"}: "Biscoitao",   // pelo nome com acento
		{"biscoitaotv", ""}:        "biscoitaotv", // prefixo com 4+ letras
		{"maxtv", "MaxTV"}:         "",            // 'axt' não casa no meio de outro nome
	}
	for c, want := range casos {
		s := &Situacao{NoAr: []Oficial{{Canal: "gaules"}, {Canal: c[0], Nome: c[1]}}}
		got, _ := e.Decidir("0/twitch", "gaules", nil, s, t0)
		if got != want {
			t.Errorf("%v: = %q, quero %q", c, got, want)
		}
	}
}

func TestPrincipalEAContaDoPrimeiroCartao(t *testing.T) {
	// ordem[conta] = posição do cartão; a conta 2 está na frente
	if got := Principal([]int{1, 2, 0, 3}); got != 2 {
		t.Fatalf("= %d, quero 2", got)
	}
}

func TestNaoFicaTrocandoEntreDoisCanaisDoMesmoPreferido(t *testing.T) {
	e := novo()
	s := sit([]string{"yoda", "yoda_clips"})
	if got, _ := e.Decidir("0/twitch", "yoda", nil, s, t0); got != "" {
		t.Fatalf("de yoda = %q; os dois são o mesmo preferido, fica", got)
	}
	if got, _ := e.Decidir("0/twitch", "", nil, s, t0); got != "yoda" {
		t.Fatalf("vaga vazia = %q; com dois do mesmo preferido, o primeiro da lista do jogo", got)
	}
}

func TestQuemEntraNoArDepoisDeMuitoTempoSemNinguemEntraNaHora(t *testing.T) {
	e := novo()
	e.Decidir("0/kick", "x1", nil, sit(nil, "x1"), t0)
	e.Decidir("0/kick", "x1", nil, sit(nil, "x1"), t0.Add(time.Hour)) // ninguém no ar: espera
	if got, _ := e.Decidir("0/kick", "x1", nil, sit([]string{"gaules"}, "x1"), t0.Add(time.Hour+time.Second)); got != "gaules" {
		t.Fatalf("= %q; x1 está fora há 1 h, quem aparecer entra na hora", got)
	}
}

func TestPreferidoReconhecidoSoPeloNomeComAcento(t *testing.T) {
	s := &Situacao{NoAr: []Oficial{{Canal: "gaules"}, {Canal: "bisco_live", Nome: "Biscoitão"}}}
	if got, _ := novo().Decidir("0/twitch", "gaules", nil, s, t0); got != "bisco_live" {
		t.Fatalf("= %q; o nome Biscoitão é o preferido biscoitao", got)
	}
}

func TestNomeCurtoSoValeExato(t *testing.T) {
	s := sit([]string{"gaules", "axtzinho"})
	if got, _ := novo().Decidir("0/twitch", "gaules", nil, s, t0); got != "" {
		t.Fatalf("= %q; axt (3 letras) não casa com axtzinho", got)
	}
}

func TestNomeCurtoExatoValePeloNomeMostrado(t *testing.T) {
	s := &Situacao{NoAr: []Oficial{{Canal: "gaules"}, {Canal: "axt_live", Nome: "aXt"}}}
	if got, _ := novo().Decidir("0/twitch", "gaules", nil, s, t0); got != "axt_live" {
		t.Fatalf("= %q; o nome mostrado aXt é o preferido axt", got)
	}
}
