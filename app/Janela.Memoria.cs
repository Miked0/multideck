using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Linq;
using System.Runtime.InteropServices;
using MultiDeck.Regras;

namespace MultiDeck
{
    /// <summary>
    /// Quanta memória o programa usa (ele + todos os processos do WebView2 que nasceram dele): a privada, como a
    /// coluna "Memória" do Gerenciador de Tarefas. Mede a cada 30 s (a barra mostra) e registra a cada 10 min,
    /// separada por perfil (cada conta; a principal junto com as lives).
    /// </summary>
    public partial class Janela
    {
        int memoriaMB;
        DateTime memoriaEm, memoriaLogEm;

        void MedirMemoria()
        {
            if (DateTime.Now - memoriaEm < TimeSpan.FromSeconds(30)) return;
            memoriaEm = DateTime.Now;
            var (mb, n, perfis) = MemoriaDoPrograma();
            memoriaMB = mb;
            if (DateTime.Now - memoriaLogEm < TimeSpan.FromMinutes(10)) return;
            memoriaLogEm = DateTime.Now;
            var heaps = contas.Where(c => c.Rel != null).Select(c => $"{Cfg.C.Nomes[c.I]} {c.Rel.HeapMB} MB");
            Log.Escrever($"memória (privada): {mb} MB em {n} processos · lives abertas: {QuadrosAtivos().Count(q => q.Web != null)} · por perfil: {string.Join(", ", perfis)} · JS das contas: {string.Join(", ", heaps)}");
        }

        static ulong MemoriaPrivada(uint pid)
        {
            var h = Win32.OpenProcess(0x1000 | 0x0010, false, pid); // QUERY_LIMITED_INFORMATION | VM_READ
            if (h == IntPtr.Zero) return 0;
            try
            {
                var m = new Win32.PROCESS_MEMORY_COUNTERS_EX2();
                m.cb = (uint)Marshal.SizeOf(m);
                if (Win32.K32GetProcessMemoryInfo(h, ref m, m.cb) && m.PrivateWorkingSetSize.ToUInt64() > 0) return m.PrivateWorkingSetSize.ToUInt64();
                m = new Win32.PROCESS_MEMORY_COUNTERS_EX2();
                m.cb = (uint)Marshal.OffsetOf(typeof(Win32.PROCESS_MEMORY_COUNTERS_EX2), "PrivateWorkingSetSize");
                return Win32.K32GetProcessMemoryInfo(h, ref m, m.cb) ? m.PrivateUsage.ToUInt64() : 0;
            }
            finally { Win32.CloseHandle(h); }
        }

        (int mb, int n, List<string> perfis) MemoriaDoPrograma()
        {
            var pai = new Dictionary<uint, uint>();
            var snap = Win32.CreateToolhelp32Snapshot(0x2, 0);
            if (snap == IntPtr.Zero || snap == new IntPtr(-1)) return (0, 0, new List<string>());
            try
            {
                var e = new Win32.PROCESSENTRY32 { dwSize = (uint)Marshal.SizeOf(typeof(Win32.PROCESSENTRY32)) };
                for (bool ok = Win32.Process32FirstW(snap, ref e); ok; ok = Win32.Process32NextW(snap, ref e))
                    pai[e.th32ProcessID] = e.th32ParentProcessID;
            }
            finally { Win32.CloseHandle(snap); }
            var mem = new Dictionary<uint, ulong>();
            ulong total = 0;
            foreach (var pid in Processos.Descendentes(pai, (uint)Process.GetCurrentProcess().Id))
            {
                var b = MemoriaPrivada(pid);
                if (b == 0) continue;
                mem[pid] = b;
                total += b;
            }
            var perfis = new List<string>();
            void Perfil(string nome, uint pid)
            {
                if (pid == 0) return;
                ulong soma = 0;
                var l = Processos.Descendentes(pai, pid);
                foreach (var p in l) if (mem.TryGetValue(p, out var x)) soma += x;
                perfis.Add($"{nome} {soma >> 20} MB/{l.Count} proc.");
            }
            foreach (var ct in contas)
                if (ct.Web != null)
                    Perfil(Cfg.C.Nomes[ct.I] + (ct.I == Cfg.Principal() && QuadrosAtivos().Count > 0 ? " (+lives)" : ""), Navegador.Processo(ct.Web));
            Perfil("barra", Navegador.Processo(barra));
            return ((int)(total >> 20), mem.Count, perfis);
        }
    }
}
