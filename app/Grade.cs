using System.Collections.Generic;

namespace MultiDeck
{
    /// <summary>Retângulo em pixels, relativo ao canto da área do cliente da janela.</summary>
    public struct Ret
    {
        public int X, Y, W, H;
        public Ret(int x, int y, int w, int h) { X = x; Y = y; W = w; H = h; }
        public override string ToString() => $"{{{X} {Y} {W} {H}}}";
    }

    /// <summary>
    /// Onde cada tela (conta ou live) fica dentro da janela: posições e tamanhos em pixels, com um vão fino
    /// entre as telas. Não depende do Windows, então é testada sozinha.
    /// </summary>
    public static class Grade
    {
        /// <summary>Vão entre as telas (e em volta delas): o fundo da janela aparece ali como uma borda fina.</summary>
        public const int Espaco = 4;

        /// <summary>Posição da célula (c, l) numa grade de cols × linhas na área W × H que começa em topo.</summary>
        public static Ret Celula(int W, int H, int topo, int cols, int linhas, int c, int l)
        {
            int cw = (W - Espaco * (cols + 1)) / cols;
            int lh = (H - Espaco * (linhas + 1)) / linhas;
            var r = new Ret(Espaco + c * (cw + Espaco), topo + Espaco + l * (lh + Espaco), cw, lh);
            if (c == cols - 1) r.W = W - Espaco - r.X;
            if (l == linhas - 1) r.H = topo + H - Espaco - r.Y;
            if (r.W < 1) r.W = 1;
            if (r.H < 1) r.H = 1;
            return r;
        }

        /// <summary>n contas: 1 = tela cheia, 2 = lado a lado, 3 = duas em cima e uma embaixo, 4 = 2×2.</summary>
        public static List<Ret> Contas(int W, int H, int topo, int n)
        {
            int linhas = n >= 3 ? 2 : 1;
            var out_ = new List<Ret>(n);
            for (int l = 0; l < linhas; l++)
            {
                int naLinha = n;
                if (linhas == 2) naLinha = l == 1 ? n - 2 : 2;
                for (int j = 0; j < naLinha; j++) out_.Add(Celula(W, H, topo, naLinha, linhas, j, l));
            }
            return out_;
        }

        /// <summary>n telas lado a lado, numa linha só.</summary>
        public static List<Ret> Colunas(int W, int H, int topo, int n)
        {
            var out_ = new List<Ret>(n);
            for (int k = 0; k < n; k++) out_.Add(Celula(W, H, topo, n, 1, k, 0));
            return out_;
        }

        /// <summary>"colunas" põe todas lado a lado; qualquer outro ("grade", "foco") usa a grade de Contas.</summary>
        public static List<Ret> Disposicao(string layout, int W, int H, int topo, int n) =>
            layout == "colunas" ? Colunas(W, H, topo, n) : Contas(W, H, topo, n);

        /// <summary>Grade quase quadrada de n quadros; a última linha estica os que sobram.</summary>
        public static List<Ret> Lives(int W, int H, int topo, int n)
        {
            int cols = 1;
            while (cols * cols < n) cols++;
            int linhas = (n + cols - 1) / cols;
            var out_ = new List<Ret>(n);
            for (int k = 0; k < n; k++)
            {
                int l = k / cols;
                int naLinha = l == linhas - 1 ? n - cols * (linhas - 1) : cols;
                out_.Add(Celula(W, H, topo, naLinha, linhas, k % cols, l));
            }
            return out_;
        }

        /// <summary>Painel de avisos no canto superior direito da área útil da tela.</summary>
        public static Ret AvisosTopo(Ret area, int w, int h)
        {
            const int margem = 12;
            return new Ret(area.X + area.W - margem - w, area.Y + margem, w, h);
        }

        /// <summary>
        /// n quadros de live numa faixa baixa no topo da área (no máximo 35% da altura e maxAltura px, quadros
        /// 16:9 centralizados) e o que sobra embaixo, para as contas: telas de live menores pesam menos.
        /// </summary>
        public static List<Ret> FaixaLives(int W, int H, int topo, int n, out Ret resto, int maxAltura = 360)
        {
            if (n <= 0)
            {
                resto = new Ret(0, topo, W, H);
                return new List<Ret>();
            }
            int h = H * 35 / 100;
            if (h > maxAltura) h = maxAltura;
            if (h < 120) h = 120;
            if (h > H) h = H;
            int altura = h - 2 * Espaco;
            int largura = (W - Espaco * (n + 1)) / n;
            int max = altura * 16 / 9;
            if (largura > max) largura = max;
            if (largura < 1) largura = 1;
            if (altura < 1) altura = 1;
            int total = largura * n + Espaco * (n - 1);
            int x = (W - total) / 2;
            var lives = new List<Ret>(n);
            for (int k = 0; k < n; k++) lives.Add(new Ret(x + k * (largura + Espaco), topo + Espaco, largura, altura));
            resto = new Ret(0, topo + h, W, H - h);
            return lives;
        }
    }
}
