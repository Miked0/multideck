using System;
using System.Threading;
using System.Windows.Forms;
using Microsoft.Web.WebView2.Core;

namespace MultiDeck
{
    internal static class Program
    {
        [STAThread]
        static void Main()
        {
            // duas cópias abertas brigariam pelos mesmos perfis (logins) das contas
            using (var unico = new Mutex(true, @"Local\SIDMultideck", out bool primeiro))
            {
                if (!primeiro)
                {
                    MessageBox.Show(Produto.Titulo + " já está aberto.", Produto.Titulo, MessageBoxButtons.OK, MessageBoxIcon.Information);
                    return;
                }
                Log.Abrir();
                Application.ThreadException += (s, e) => Log.Escrever("ERRO: " + e.Exception);
                AppDomain.CurrentDomain.UnhandledException += (s, e) => Log.Escrever("ERRO fatal: " + e.ExceptionObject);
                Application.SetUnhandledExceptionMode(UnhandledExceptionMode.CatchException);
                try { CoreWebView2Environment.GetAvailableBrowserVersionString(); }
                catch
                {
                    MessageBox.Show("O Microsoft Edge WebView2 Runtime não está instalado.\n\nBaixe em: https://developer.microsoft.com/microsoft-edge/webview2/\n(normalmente já vem no Windows 10/11)",
                        Produto.Titulo, MessageBoxButtons.OK, MessageBoxIcon.Error);
                    return;
                }
                Cfg.Carregar();
                Application.EnableVisualStyles();
                Application.SetCompatibleTextRenderingDefault(false);
                Application.Run(new Janela());
            }
        }
    }
}
