package main

// Quanta memória o programa usa (ele + todos os processos do WebView2 que nasceram dele), para o log
// e para a barra. A cada 10 min grava uma linha no PokeIdleMulti.log com o total e o heap de JS de cada
// conta: se o PC começar a travar depois de horas, dá para ver o que cresceu.

import (
	"fmt"
	"log"
	"os"
	"strings"
	"time"
	"unsafe"

	"pokeidle-multi/regras"
)

var (
	pSnapshot          = kernel32.NewProc("CreateToolhelp32Snapshot")
	pProcess32First    = kernel32.NewProc("Process32FirstW")
	pProcess32Next     = kernel32.NewProc("Process32NextW")
	pOpenProcess       = kernel32.NewProc("OpenProcess")
	pCloseHandle       = kernel32.NewProc("CloseHandle")
	pProcessMemoryInfo = kernel32.NewProc("K32GetProcessMemoryInfo")

	memoriaMB     int // última medição (para a barra)
	memoriaLogEm  time.Time
	memoriaMedeEm time.Time
)

type processEntry32 struct {
	Size            uint32
	Usage           uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	Threads         uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [260]uint16
}

// PROCESS_MEMORY_COUNTERS_EX2 (Windows 10 21H2+): traz a memória PRIVADA em uso, a mesma da coluna
// "Memória" do Gerenciador de Tarefas. O working set comum conta de novo, em cada processo do navegador,
// as DLLs e a memória compartilhada: somado em 20+ processos, dá um número bem maior que o real.
type processMemoryCounters struct {
	Cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
	PrivateUsage               uintptr // EX
	PrivateWorkingSetSize      uintptr // EX2
	SharedCommitUsage          uint64  // EX2
}

// memoriaPrivada de um processo em bytes: o working set privado (EX2) ou, em Windows mais antigo,
// a memória privada reservada (EX).
func memoriaPrivada(pid uint32) (uint64, bool) {
	const consulta = 0x1000 | 0x0010 // PROCESS_QUERY_LIMITED_INFORMATION | PROCESS_VM_READ
	h, _, _ := pOpenProcess.Call(consulta, 0, uintptr(pid))
	if h == 0 {
		return 0, false
	}
	defer pCloseHandle.Call(h)
	var m processMemoryCounters
	m.Cb = uint32(unsafe.Sizeof(m))
	if r, _, _ := pProcessMemoryInfo.Call(h, uintptr(unsafe.Pointer(&m)), uintptr(m.Cb)); r != 0 && m.PrivateWorkingSetSize > 0 {
		return uint64(m.PrivateWorkingSetSize), true
	}
	m = processMemoryCounters{}
	m.Cb = uint32(unsafe.Offsetof(m.PrivateWorkingSetSize)) // só até o fim do EX
	if r, _, _ := pProcessMemoryInfo.Call(h, uintptr(unsafe.Pointer(&m)), uintptr(m.Cb)); r != 0 {
		return uint64(m.PrivateUsage), true
	}
	return 0, false
}

// memoriaDoPrograma soma a memória privada do programa e dos processos filhos dele, e separa por perfil
// de navegador (cada conta tem o seu; as lives ficam no perfil da conta principal).
func memoriaDoPrograma() (mb int, processos int, porPerfil []string) {
	const th32csSnapProcess = 0x2
	snap, _, _ := pSnapshot.Call(th32csSnapProcess, 0)
	if snap == 0 || snap == ^uintptr(0) {
		return 0, 0, nil
	}
	defer pCloseHandle.Call(snap)
	pai := map[uint32]uint32{}
	var e processEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for r, _, _ := pProcess32First.Call(snap, uintptr(unsafe.Pointer(&e))); r != 0; r, _, _ = pProcess32Next.Call(snap, uintptr(unsafe.Pointer(&e))) {
		pai[e.ProcessID] = e.ParentProcessID
	}
	mem := map[uint32]uint64{}
	var total uint64
	for _, pid := range regras.Descendentes(pai, uint32(os.Getpid())) {
		if b, ok := memoriaPrivada(pid); ok {
			mem[pid] = b
			total += b
			processos++
		}
	}
	perfil := func(nome string, w interface{ BrowserProcessID() uint32 }) {
		pid := w.BrowserProcessID()
		if pid == 0 {
			return
		}
		var soma uint64
		n := 0
		for _, p := range regras.Descendentes(pai, pid) {
			soma += mem[p]
			n++
		}
		porPerfil = append(porPerfil, fmt.Sprintf("%s %d MB/%d proc.", nome, soma>>20, n))
	}
	for _, ct := range contas {
		if ct.web != nil {
			nome := cfg.Nomes[ct.i]
			if ct.i == principal() && len(quadrosAtivos()) > 0 {
				nome += " (+lives)"
			}
			perfil(nome, ct.web)
		}
	}
	if barra != nil {
		perfil("barra/avisos", barra)
	}
	return int(total >> 20), processos, porPerfil
}

// medirMemoria roda no timer de 1 s: mede a cada 30 s e grava no log a cada 10 min.
func medirMemoria() {
	if time.Since(memoriaMedeEm) < 30*time.Second {
		return
	}
	memoriaMedeEm = time.Now()
	mb, n, perfis := memoriaDoPrograma()
	memoriaMB = mb
	if time.Since(memoriaLogEm) < 10*time.Minute {
		return
	}
	memoriaLogEm = time.Now()
	var heaps []string
	for _, ct := range contas {
		if ct.rel != nil && ct.rel.HeapMB > 0 {
			heaps = append(heaps, fmt.Sprintf("%s %d MB", cfg.Nomes[ct.i], ct.rel.HeapMB))
		}
	}
	log.Printf("memória (privada): %d MB em %d processos · lives abertas: %d · por perfil: %s · JS das contas: %s",
		mb, n, len(quadrosAtivos()), strings.Join(perfis, ", "), strings.Join(heaps, ", "))
}
