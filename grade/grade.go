// Package grade calcula onde cada tela (conta ou live) fica dentro da janela: posições e tamanhos em
// pixels, com um espaço fino entre as telas. Não depende do Windows, então dá para testar em qualquer lugar.
package grade

// Espaco é o vão entre as telas (e em volta delas); o fundo da janela aparece ali como uma borda fina.
const Espaco = 4

// Ret é um retângulo em pixels, relativo ao canto da área do cliente da janela.
type Ret struct{ X, Y, W, H int32 }

// Celula é a posição da célula (c, l) numa grade de cols × linhas dentro da área de W × H que começa em topo.
func Celula(W, H, topo, cols, linhas, c, l int32) Ret {
	cw := (W - Espaco*(cols+1)) / cols
	lh := (H - Espaco*(linhas+1)) / linhas
	r := Ret{X: Espaco + c*(cw+Espaco), Y: topo + Espaco + l*(lh+Espaco), W: cw, H: lh}
	if c == cols-1 {
		r.W = W - Espaco - r.X
	}
	if l == linhas-1 {
		r.H = topo + H - Espaco - r.Y
	}
	if r.W < 1 {
		r.W = 1
	}
	if r.H < 1 {
		r.H = 1
	}
	return r
}

// Lives devolve a posição de n quadros de live na área abaixo da barra (largura W, altura H, começando em topo).
// Grade quase quadrada; a última linha estica os quadros que sobram para não deixar buraco.
func Lives(W, H, topo int32, n int) []Ret {
	cols := 1
	for cols*cols < n {
		cols++
	}
	linhas := (n + cols - 1) / cols
	out := make([]Ret, 0, n)
	for k := 0; k < n; k++ {
		l := k / cols
		naLinha := cols
		if l == linhas-1 {
			naLinha = n - cols*(linhas-1)
		}
		out = append(out, Celula(W, H, topo, int32(naLinha), int32(linhas), int32(k%cols), int32(l)))
	}
	return out
}

// Contas devolve a posição de n contas visíveis: 1 = tela cheia, 2 = lado a lado,
// 3 = duas em cima e uma embaixo, 4 = grade 2×2.
func Contas(W, H, topo int32, n int) []Ret {
	linhas := 1
	if n >= 3 {
		linhas = 2
	}
	out := make([]Ret, 0, n)
	for l := 0; l < linhas; l++ {
		naLinha := n
		if linhas == 2 {
			naLinha = 2
			if l == 1 {
				naLinha = n - 2
			}
		}
		for j := 0; j < naLinha; j++ {
			out = append(out, Celula(W, H, topo, int32(naLinha), int32(linhas), int32(j), int32(l)))
		}
	}
	return out
}

// AvisosTopo devolve onde fica o painel de avisos: no canto superior direito da área útil da tela.
func AvisosTopo(area Ret, w, h int32) Ret {
	const margem = 12
	return Ret{X: area.X + area.W - margem - w, Y: area.Y + margem, W: w, H: h}
}

// Colunas devolve n telas lado a lado, numa linha só (cada conta uma coluna de altura inteira).
func Colunas(W, H, topo int32, n int) []Ret {
	out := make([]Ret, 0, n)
	for k := 0; k < n; k++ {
		out = append(out, Celula(W, H, topo, int32(n), 1, int32(k), 0))
	}
	return out
}

// Disposicao escolhe o desenho da área das contas: "colunas" põe todas lado a lado; qualquer outro
// ("grade", e "foco", que já chega com uma conta só) usa a grade de Contas.
func Disposicao(layout string, W, H, topo int32, n int) []Ret {
	if layout == "colunas" {
		return Colunas(W, H, topo, n)
	}
	return Contas(W, H, topo, n)
}

// FaixaLives põe n quadros de live numa faixa baixa no topo da área (no máximo 35% da altura e 360 px,
// quadros 16:9 centralizados) e devolve também o que sobra embaixo, para as contas: telas de live
// menores pesam menos na placa de vídeo e na CPU.
func FaixaLives(W, H, topo int32, n int) (lives []Ret, resto Ret) {
	if n <= 0 {
		return nil, Ret{X: 0, Y: topo, W: W, H: H}
	}
	h := H * 35 / 100
	if h > 360 {
		h = 360
	}
	if h < 120 {
		h = 120
	}
	if h > H {
		h = H
	}
	altura := h - 2*Espaco
	largura := (W - Espaco*int32(n+1)) / int32(n)
	if max := altura * 16 / 9; largura > max {
		largura = max
	}
	if largura < 1 {
		largura = 1
	}
	if altura < 1 {
		altura = 1
	}
	total := largura*int32(n) + Espaco*int32(n-1)
	x := (W - total) / 2
	for k := 0; k < n; k++ {
		lives = append(lives, Ret{X: x + int32(k)*(largura+Espaco), Y: topo + Espaco, W: largura, H: altura})
	}
	return lives, Ret{X: 0, Y: topo + h, W: W, H: H - h}
}
