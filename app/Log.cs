using System;
using System.IO;
using System.Reflection;
using System.Text;

namespace MultiDeck
{
    /// <summary>Registro em SIDMultideck.log, ao lado do .exe (cai para a pasta de dados se não der para escrever lá).</summary>
    internal static class Log
    {
        static readonly object trava = new object();
        static string arquivo;

        public static void Abrir()
        {
            var dir = Path.GetDirectoryName(Assembly.GetExecutingAssembly().Location) ?? ".";
            arquivo = Path.Combine(dir, "SIDMultideck.log");
            try { File.AppendAllText(arquivo, ""); }
            catch
            {
                Directory.CreateDirectory(Cfg.PastaBase);
                arquivo = Path.Combine(Cfg.PastaBase, "SIDMultideck.log");
            }
            // não deixa o arquivo crescer sem fim: acima de 5 MB guarda só o fim
            try
            {
                var fi = new FileInfo(arquivo);
                if (fi.Exists && fi.Length > 5 << 20)
                {
                    var t = File.ReadAllText(arquivo);
                    File.WriteAllText(arquivo, t.Substring(t.Length - (1 << 20)));
                }
            }
            catch { }
            Escrever("--- iniciado (" + Produto.Titulo + " " + Assembly.GetExecutingAssembly().GetName().Version + ") ---");
        }

        public static void Escrever(string texto)
        {
            if (arquivo == null) return;
            lock (trava)
            {
                try { File.AppendAllText(arquivo, DateTime.Now.ToString("yyyy/MM/dd HH:mm:ss ") + texto + Environment.NewLine, Encoding.UTF8); }
                catch { }
            }
        }
    }

    /// <summary>Arquivos embutidos no .exe (web/, docs/, recursos/).</summary>
    internal static class Recursos
    {
        public static string Texto(string nome)
        {
            using (var s = Assembly.GetExecutingAssembly().GetManifestResourceStream(nome))
            {
                if (s == null) return "";
                using (var r = new StreamReader(s, Encoding.UTF8)) return r.ReadToEnd();
            }
        }

        public static byte[] Bytes(string nome) => Encoding.UTF8.GetBytes(Texto(nome));

        static string fontes;

        /// <summary>
        /// Troca o marcador /*FONTES-SID*/ das páginas pelas fontes da marca SID (Big Shoulders Display e Manrope,
        /// licença OFL), embutidas no .exe em base64: ~55 KB, sem baixar nada da internet.
        /// </summary>
        public static string ComFontes(string html)
        {
            if (string.IsNullOrEmpty(html) || html.IndexOf("/*FONTES-SID*/", StringComparison.Ordinal) < 0) return html;
            if (fontes == null)
            {
                var sb = new StringBuilder();
                void Fonte(string familia, int peso, string arq)
                {
                    using (var s = Assembly.GetExecutingAssembly().GetManifestResourceStream("fontes/" + arq))
                    {
                        if (s == null) return;
                        var ms = new MemoryStream();
                        s.CopyTo(ms);
                        sb.Append("@font-face{font-family:'").Append(familia).Append("';font-weight:").Append(peso)
                          .Append(";font-display:swap;src:url(data:font/woff2;base64,").Append(Convert.ToBase64String(ms.ToArray()))
                          .Append(") format('woff2');}");
                    }
                }
                Fonte("SID Display", 900, "big-shoulders-display-latin-900-normal.woff2");
                Fonte("SID Texto", 500, "manrope-latin-500-normal.woff2");
                Fonte("SID Texto", 800, "manrope-latin-800-normal.woff2");
                fontes = sb.ToString();
            }
            return html.Replace("/*FONTES-SID*/", fontes);
        }
    }
}
