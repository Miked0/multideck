package main

// Telas da barra (Radar, opções, celular…) abrem como uma janela flutuante por cima das contas: o painel
// da barra cresce para a janela toda, mas recortado (SetWindowRgn) só na faixa de cima e no retângulo
// da caixa da tela. Fora dela as contas continuam aparecendo e recebendo cliques.

var (
	pCreateRectRgn = gdi32.NewProc("CreateRectRgn")
	pCombineRgn    = gdi32.NewProc("CombineRgn")
	pDeleteObject  = gdi32.NewProc("DeleteObject")
	pSetWindowRgn  = user32.NewProc("SetWindowRgn")
	pSetWindowPos  = user32.NewProc("SetWindowPos")

	// caixa da tela aberta, em pixels da janela (a barra manda a cada mudança); W == 0 = ainda não chegou
	caixaModal struct{ X, Y, W, H int32 }
)

func recortarBarra(W int32) {
	// a barra sempre por cima das contas e das lives (quadros de live são criados depois dela)
	pSetWindowPos.Call(barraPn, 0 /* HWND_TOP */, 0, 0, 0, 0, 0x0001|0x0002|0x0010 /* NOSIZE|NOMOVE|NOACTIVATE */)
	if !modal {
		pSetWindowRgn.Call(barraPn, 0, 1) // sem recorte
		return
	}
	const rgnOr = 2
	rgn, _, _ := pCreateRectRgn.Call(0, 0, uintptr(W), uintptr(alturaBarra))
	if c := caixaModal; c.W > 0 && c.H > 0 {
		cx, _, _ := pCreateRectRgn.Call(uintptr(c.X), uintptr(c.Y), uintptr(c.X+c.W), uintptr(c.Y+c.H))
		pCombineRgn.Call(rgn, rgn, cx, rgnOr)
		pDeleteObject.Call(cx)
	}
	// o sistema passa a ser dono da região: não apagar depois
	pSetWindowRgn.Call(barraPn, rgn, 1)
}
