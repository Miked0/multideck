package regras

import (
	"sort"
	"testing"
)

func TestDescendentesPegaFilhosENetos(t *testing.T) {
	pai := map[uint32]uint32{
		100: 1,   // PokeIdleMulti.exe
		200: 100, // WebView2 (navegador)
		201: 200, // renderizadores
		202: 200,
		300: 1,   // outro programa
		301: 300, // filho do outro programa
		400: 400, // processo que se diz pai de si mesmo
	}
	got := Descendentes(pai, 100)
	sort.Slice(got, func(a, b int) bool { return got[a] < got[b] })
	want := []uint32{100, 200, 201, 202}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for k := range want {
		if got[k] != want[k] {
			t.Fatalf("%v", got)
		}
	}
}

func TestDescendentesSemFilhos(t *testing.T) {
	if got := Descendentes(map[uint32]uint32{5: 1}, 9); len(got) != 1 || got[0] != 9 {
		t.Fatalf("%v", got)
	}
}
