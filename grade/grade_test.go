package grade

import "testing"

// Janela de 1000×644 com a barra de 44 px: área das telas de 1000×600 a partir de y=44; espaço de 4 px.
func TestTresLivesOcupamAAreaSemBuraco(t *testing.T) {
	got := Lives(1000, 600, 44, 3)
	want := []Ret{
		{4, 48, 494, 294}, {502, 48, 494, 294}, // duas em cima
		{4, 346, 992, 294}, // a terceira ocupa a linha de baixo inteira (antes sobrava um quarto vazio)
	}
	if len(got) != len(want) {
		t.Fatalf("Lives(3) = %v, quero %v", got, want)
	}
	for k := range want {
		if got[k] != want[k] {
			t.Errorf("quadro %d = %+v, quero %+v", k, got[k], want[k])
		}
	}
}

func TestContasUmaATresEQuatro(t *testing.T) {
	casos := map[int][]Ret{
		1: {{4, 48, 992, 592}},
		2: {{4, 48, 494, 592}, {502, 48, 494, 592}},
		3: {{4, 48, 494, 294}, {502, 48, 494, 294}, {4, 346, 992, 294}},
		4: {{4, 48, 494, 294}, {502, 48, 494, 294}, {4, 346, 494, 294}, {502, 346, 494, 294}},
	}
	for n, want := range casos {
		got := Contas(1000, 600, 44, n)
		if len(got) != len(want) {
			t.Errorf("Contas(%d) = %v, quero %v", n, got, want)
			continue
		}
		for k := range want {
			if got[k] != want[k] {
				t.Errorf("Contas(%d)[%d] = %+v, quero %+v", n, k, got[k], want[k])
			}
		}
	}
}

func TestUltimaColunaELinhaAbsorvemOPixelQueSobra(t *testing.T) {
	// 1001×601: a divisão não é exata; a borda de 4 px tem que continuar certa na direita e embaixo
	got := Contas(1001, 601, 44, 4)
	ult := got[3]
	if direita, baixo := ult.X+ult.W, ult.Y+ult.H; direita != 1001-4 || baixo != 44+601-4 {
		t.Fatalf("última tela termina em (%d, %d), quero (997, 641)", direita, baixo)
	}
}

func TestDuasLivesFicamLadoALado(t *testing.T) {
	got := Lives(1000, 600, 44, 2)
	want := []Ret{{4, 48, 494, 592}, {502, 48, 494, 592}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("Lives(2) = %v, quero %v", got, want)
	}
}

func TestJanelaMinusculaNuncaDaTamanhoZeroOuNegativo(t *testing.T) {
	// ao encolher muito a janela, um tamanho negativo vira um número enorme ao ir para o Windows
	for _, r := range append(Contas(9, 9, 44, 4), Lives(9, 9, 44, 3)...) {
		if r.W < 1 || r.H < 1 {
			t.Fatalf("tela com tamanho %dx%d numa janela minúscula", r.W, r.H)
		}
	}
}

func TestPainelDeAvisosNoCantoSuperiorDireito(t *testing.T) {
	area := Ret{0, 0, 1920, 1040} // tela 1920×1080 com a barra de tarefas embaixo
	if got, want := AvisosTopo(area, 380, 300), (Ret{1528, 12, 380, 300}); got != want {
		t.Errorf("= %+v, quero %+v", got, want)
	}
	area = Ret{0, 48, 1920, 1032} // barra de tarefas em cima: o painel começa abaixo dela
	if got := AvisosTopo(area, 380, 300); got.Y != 60 {
		t.Errorf("Y = %d, quero 60", got.Y)
	}
}

func TestColunasLadoALado(t *testing.T) {
	r := Colunas(1000, 600, 70, 4)
	if len(r) != 4 {
		t.Fatalf("4 colunas: %v", r)
	}
	for k, c := range r {
		if c.Y != 70+Espaco || c.H != 600-2*Espaco {
			t.Fatalf("coluna %d deveria ter a altura toda: %+v", k, c)
		}
		if k > 0 && c.X != r[k-1].X+r[k-1].W+Espaco {
			t.Fatalf("coluna %d deveria vir logo depois da anterior: %+v %+v", k, r[k-1], c)
		}
	}
	if u := r[3]; u.X+u.W != 1000-Espaco {
		t.Fatalf("a última vai até a borda: %+v", u)
	}
}

func TestDisposicao(t *testing.T) {
	if g, c := Disposicao("grade", 1000, 600, 70, 4), Contas(1000, 600, 70, 4); g[3] != c[3] {
		t.Fatalf("grade = Contas: %v %v", g, c)
	}
	if g, c := Disposicao("colunas", 1000, 600, 70, 4), Colunas(1000, 600, 70, 4); g[3] != c[3] {
		t.Fatalf("colunas = Colunas: %v %v", g, c)
	}
	if f := Disposicao("foco", 1000, 600, 70, 1); len(f) != 1 || f[0].W != 1000-2*Espaco {
		t.Fatalf("foco com uma conta ocupa tudo: %v", f)
	}
}

func TestFaixaLivesPequenaECentralizada(t *testing.T) {
	l, resto := FaixaLives(1900, 1200, 72, 3)
	if len(l) != 3 {
		t.Fatalf("%v", l)
	}
	for _, r := range l {
		if r.H != 360-2*Espaco || r.W != r.H*16/9 || r.Y != 72+Espaco {
			t.Fatalf("quadro %v", r)
		}
	}
	esq, dir := l[0].X, 1900-(l[2].X+l[2].W)
	if d := esq - dir; d < -1 || d > 1 {
		t.Fatalf("não está centralizada: %d %d", esq, dir)
	}
	if resto.Y != 72+360 || resto.H != 1200-360 || resto.W != 1900 {
		t.Fatalf("resto %v", resto)
	}
}

func TestFaixaLivesEstreitaDivideALargura(t *testing.T) {
	l, _ := FaixaLives(900, 1000, 0, 3)
	if fim := l[2].X + l[2].W; fim > 900-Espaco || l[0].X < Espaco {
		t.Fatalf("passou da janela: %v", l)
	}
	if l[0].W*9/16 > l[0].H {
		t.Fatalf("mais largo que a faixa: %v", l[0])
	}
}

func TestFaixaLivesSemLives(t *testing.T) {
	l, resto := FaixaLives(900, 600, 50, 0)
	if l != nil || resto != (Ret{0, 50, 900, 600}) {
		t.Fatalf("%v %v", l, resto)
	}
}
