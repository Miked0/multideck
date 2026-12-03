using System;
using System.Runtime.InteropServices;

namespace MultiDeck
{
    internal static class Win32
    {
        [DllImport("dwmapi.dll")] public static extern int DwmSetWindowAttribute(IntPtr hwnd, int attr, ref int valor, int tam);
        [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr hwnd);
        [DllImport("user32.dll")] public static extern bool SystemParametersInfo(int acao, int p, ref RECT r, int f);

        [StructLayout(LayoutKind.Sequential)]
        public struct RECT { public int Left, Top, Right, Bottom; }

        /// <summary>Barra de título escura (Windows 10 20H1+ e 11); no 11 também a cor da legenda e da borda.</summary>
        public static void TituloEscuro(IntPtr hwnd)
        {
            try
            {
                int um = 1;
                DwmSetWindowAttribute(hwnd, 20, ref um, 4); // DWMWA_USE_IMMERSIVE_DARK_MODE
                int legenda = Cor(0x14, 0x11, 0x1b);
                DwmSetWindowAttribute(hwnd, 35, ref legenda, 4); // DWMWA_CAPTION_COLOR
                int borda = Cor(0x3a, 0x33, 0x50);
                DwmSetWindowAttribute(hwnd, 34, ref borda, 4); // DWMWA_BORDER_COLOR
            }
            catch { }
        }

        public static void CantoRedondo(IntPtr hwnd)
        {
            try { int canto = 2; DwmSetWindowAttribute(hwnd, 33, ref canto, 4); } catch { } // DWMWCP_ROUND
        }

        static int Cor(int r, int g, int b) => r | g << 8 | b << 16;

        /// <summary>A tela sem a barra de tarefas.</summary>
        public static Ret AreaUtil()
        {
            var r = new RECT();
            SystemParametersInfo(0x0030, 0, ref r, 0); // SPI_GETWORKAREA
            return new Ret(r.Left, r.Top, r.Right - r.Left, r.Bottom - r.Top);
        }

        // ── memória dos processos ──
        [DllImport("kernel32.dll", SetLastError = true)] public static extern IntPtr CreateToolhelp32Snapshot(uint flags, uint pid);
        [DllImport("kernel32.dll", CharSet = CharSet.Unicode)] public static extern bool Process32FirstW(IntPtr snap, ref PROCESSENTRY32 e);
        [DllImport("kernel32.dll", CharSet = CharSet.Unicode)] public static extern bool Process32NextW(IntPtr snap, ref PROCESSENTRY32 e);
        [DllImport("kernel32.dll")] public static extern bool CloseHandle(IntPtr h);
        [DllImport("kernel32.dll")] public static extern IntPtr OpenProcess(uint acesso, bool herdar, uint pid);
        [DllImport("kernel32.dll")] public static extern bool K32GetProcessMemoryInfo(IntPtr h, ref PROCESS_MEMORY_COUNTERS_EX2 m, uint tam);

        [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
        public struct PROCESSENTRY32
        {
            public uint dwSize, cntUsage, th32ProcessID;
            public IntPtr th32DefaultHeapID;
            public uint th32ModuleID, cntThreads, th32ParentProcessID;
            public int pcPriClassBase;
            public uint dwFlags;
            [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 260)] public string szExeFile;
        }

        /// <summary>PROCESS_MEMORY_COUNTERS_EX2 (Windows 10 21H2+): traz o working set privado.</summary>
        [StructLayout(LayoutKind.Sequential)]
        public struct PROCESS_MEMORY_COUNTERS_EX2
        {
            public uint cb, PageFaultCount;
            public UIntPtr PeakWorkingSetSize, WorkingSetSize, QuotaPeakPagedPoolUsage, QuotaPagedPoolUsage,
                QuotaPeakNonPagedPoolUsage, QuotaNonPagedPoolUsage, PagefileUsage, PeakPagefileUsage, PrivateUsage,
                PrivateWorkingSetSize;
            public ulong SharedCommitUsage;
        }
    }
}
