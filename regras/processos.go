package regras

// Descendentes devolve o processo raiz e todos os que nasceram dele (filhos, netos…), a partir do
// mapa pid → pid do pai. Serve para somar a memória do programa e dos navegadores embutidos dele
// (os processos do WebView2 são filhos e netos do PokeIdleMulti.exe).
func Descendentes(pai map[uint32]uint32, raiz uint32) []uint32 {
	filhos := map[uint32][]uint32{}
	for p, pp := range pai {
		if p != pp {
			filhos[pp] = append(filhos[pp], p)
		}
	}
	out := []uint32{raiz}
	visto := map[uint32]bool{raiz: true}
	for k := 0; k < len(out); k++ {
		for _, f := range filhos[out[k]] {
			if !visto[f] {
				visto[f] = true
				out = append(out, f)
			}
		}
	}
	return out
}
