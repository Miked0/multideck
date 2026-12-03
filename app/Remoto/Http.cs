using System;
using System.Collections.Generic;
using System.IO;
using System.Net;
using System.Net.Sockets;
using System.Text;
using System.Threading;
using System.Threading.Tasks;

namespace MultiDeck.Remoto
{
    /// <summary>
    /// Servidor HTTP/1.1 mínimo para o app do celular (TcpListener: o HttpListener do Windows exigiria
    /// permissão de administrador para escutar fora do localhost). Uma requisição por conexão.
    /// </summary>
    public sealed class Http : IDisposable
    {
        readonly Servidor srv;
        readonly TcpListener ouvinte;
        readonly CancellationTokenSource fim = new CancellationTokenSource();

        public Http(Servidor srv, int porta)
        {
            this.srv = srv;
            ouvinte = new TcpListener(IPAddress.IPv6Any, porta);
            ouvinte.Server.DualMode = true; // IPv4 e IPv6 (o Tailscale usa os dois)
        }

        public void Iniciar()
        {
            ouvinte.Start();
            Task.Run(Aceitar);
        }

        async Task Aceitar()
        {
            while (!fim.IsCancellationRequested)
            {
                TcpClient c;
                try { c = await ouvinte.AcceptTcpClientAsync().ConfigureAwait(false); }
                catch { if (fim.IsCancellationRequested) return; continue; }
                _ = Task.Run(() => Atender(c));
            }
        }

        async Task Atender(TcpClient c)
        {
            using (c)
            {
                try
                {
                    c.ReceiveTimeout = c.SendTimeout = 20000;
                    var origem = (c.Client.RemoteEndPoint as IPEndPoint)?.Address;
                    var s = c.GetStream();
                    var cts = new CancellationTokenSource(TimeSpan.FromSeconds(20));
                    var (metodo, caminho, cab, corpo) = await Ler(s, cts.Token).ConfigureAwait(false);
                    if (metodo == null) return;
                    var r = srv.Tratar(metodo, caminho, cab, corpo, origem);
                    await Escrever(s, r).ConfigureAwait(false);
                }
                catch (Exception e) { srv.Registrar?.Invoke("celular: " + e.Message); }
            }
        }

        static async Task<(string, string, Dictionary<string, string>, byte[])> Ler(Stream s, CancellationToken tk)
        {
            var buf = new byte[16 << 10];
            int n = 0, fimCab = -1;
            while (fimCab < 0)
            {
                if (n == buf.Length) return (null, null, null, null); // cabeçalho grande demais
                int r = await s.ReadAsync(buf, n, buf.Length - n, tk).ConfigureAwait(false);
                if (r <= 0) return (null, null, null, null);
                n += r;
                for (int i = 3; i < n; i++)
                    if (buf[i - 3] == '\r' && buf[i - 2] == '\n' && buf[i - 1] == '\r' && buf[i] == '\n') { fimCab = i + 1; break; }
            }
            var linhas = Encoding.ASCII.GetString(buf, 0, fimCab).Split(new[] { "\r\n" }, StringSplitOptions.RemoveEmptyEntries);
            var p = linhas[0].Split(' ');
            if (p.Length < 2) return (null, null, null, null);
            var cab = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
            for (int i = 1; i < linhas.Length; i++)
            {
                int k = linhas[i].IndexOf(':');
                if (k > 0) cab[linhas[i].Substring(0, k).Trim().ToLowerInvariant()] = linhas[i].Substring(k + 1).Trim();
            }
            int tam = 0;
            if (cab.TryGetValue("content-length", out var cl) && (!int.TryParse(cl, out tam) || tam < 0 || tam > 64 << 10))
                return (null, null, null, null);
            var corpo = new byte[tam];
            int ja = Math.Min(tam, n - fimCab);
            Array.Copy(buf, fimCab, corpo, 0, ja);
            while (ja < tam)
            {
                int r = await s.ReadAsync(corpo, ja, tam - ja, tk).ConfigureAwait(false);
                if (r <= 0) return (null, null, null, null);
                ja += r;
            }
            return (p[0].ToUpperInvariant(), p[1], cab, corpo);
        }

        static readonly Dictionary<int, string> frases = new Dictionary<int, string>
        {
            [200] = "OK", [202] = "Accepted", [204] = "No Content", [400] = "Bad Request", [401] = "Unauthorized",
            [403] = "Forbidden", [404] = "Not Found", [405] = "Method Not Allowed", [429] = "Too Many Requests",
        };

        static async Task Escrever(Stream s, Resposta r)
        {
            frases.TryGetValue(r.Status, out var frase);
            var cab = $"HTTP/1.1 {r.Status} {frase ?? "OK"}\r\n" +
                      $"Content-Type: {r.Tipo}\r\nContent-Length: {r.Corpo.Length}\r\nCache-Control: no-store\r\n" +
                      // a tela de pareamento do app roda de dentro do APK (origem "null")
                      "Access-Control-Allow-Origin: *\r\nAccess-Control-Allow-Headers: Authorization, Content-Type\r\n" +
                      "Access-Control-Allow-Methods: GET, POST, OPTIONS\r\nConnection: close\r\n\r\n";
            var b = Encoding.ASCII.GetBytes(cab);
            await s.WriteAsync(b, 0, b.Length).ConfigureAwait(false);
            if (r.Corpo.Length > 0) await s.WriteAsync(r.Corpo, 0, r.Corpo.Length).ConfigureAwait(false);
        }

        public void Dispose()
        {
            fim.Cancel();
            try { ouvinte.Stop(); } catch { }
        }
    }
}
