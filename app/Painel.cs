using System;
using System.Drawing;
using System.Runtime.InteropServices;
using System.Windows.Forms;

namespace MultiDeck
{
    /// <summary>
    /// Painel de uma conta, live ou da barra. Esconder usa o Windows direto (ShowWindow), sem mexer no
    /// Visible do WinForms: assim o navegador embutido continua "visível" para o Chromium e o jogo e as lives
    /// não são desacelerados nem pausados quando ficam fora da tela.
    /// </summary>
    public class Painel : Panel
    {
        [DllImport("user32.dll")] static extern bool ShowWindow(IntPtr h, int cmd);

        bool aparece = true;

        public Painel()
        {
            BackColor = Color.FromArgb(0x0e, 0x0c, 0x13);
            SetStyle(ControlStyles.OptimizedDoubleBuffer, true);
        }

        /// <summary>Mostra ou esconde a janela do painel (o conteúdo continua rodando).</summary>
        public bool Aparece
        {
            get => aparece;
            set
            {
                if (value == aparece && IsHandleCreated) return;
                aparece = value;
                ShowWindow(Handle, value ? 5 : 0); // SW_SHOW / SW_HIDE
            }
        }
    }
}
