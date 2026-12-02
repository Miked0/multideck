using System.Linq;
using Xunit;

namespace MultiDeck.Testes
{
    public class GradeTestes
    {
        [Fact]
        public void QuatroContasFazem2x2SemBuraco()
        {
            var l = Grade.Contas(1000, 600, 44, 4);
            Assert.Equal(4, l.Count);
            Assert.Equal(Grade.Espaco, l[0].X);
            Assert.Equal(1000 - Grade.Espaco, l[1].X + l[1].W);
            Assert.Equal(44 + 600 - Grade.Espaco, l[3].Y + l[3].H);
        }

        [Fact]
        public void TresContasDuasEmCimaUmaEmbaixo()
        {
            var l = Grade.Contas(1000, 600, 0, 3);
            Assert.Equal(l[0].Y, l[1].Y);
            Assert.True(l[2].Y > l[0].Y);
            Assert.Equal(1000 - 2 * Grade.Espaco, l[2].W);
        }

        [Fact]
        public void ColunasLadoALado()
        {
            var l = Grade.Disposicao("colunas", 900, 500, 10, 3);
            Assert.All(l, r => Assert.Equal(10 + Grade.Espaco, r.Y));
            Assert.True(l[0].X < l[1].X && l[1].X < l[2].X);
        }

        [Fact]
        public void FaixaLivesPequenaECentralizada()
        {
            var l = Grade.FaixaLives(1900, 1200, 72, 3, out var resto);
            Assert.Equal(3, l.Count);
            foreach (var r in l)
            {
                Assert.Equal(360 - 2 * Grade.Espaco, r.H);
                Assert.Equal(r.H * 16 / 9, r.W);
                Assert.Equal(72 + Grade.Espaco, r.Y);
            }
            int esq = l[0].X, dir = 1900 - (l[2].X + l[2].W);
            Assert.InRange(esq - dir, -1, 1);
            Assert.Equal(new Ret(0, 72 + 360, 1900, 1200 - 360), resto);
        }

        [Fact]
        public void FaixaLivesRespeitaAAlturaMaximaDaTela()
        {
            var l = Grade.FaixaLives(3000, 2000, 0, 2, out _, maxAltura: 540);
            Assert.Equal(540 - 2 * Grade.Espaco, l[0].H);
        }

        [Fact]
        public void FaixaLivesEstreitaDivideALargura()
        {
            var l = Grade.FaixaLives(900, 1000, 0, 3, out _);
            Assert.True(l[2].X + l[2].W <= 900 - Grade.Espaco && l[0].X >= Grade.Espaco);
            Assert.True(l[0].W * 9 / 16 <= l[0].H);
        }

        [Fact]
        public void FaixaLivesSemLives()
        {
            var l = Grade.FaixaLives(900, 600, 50, 0, out var resto);
            Assert.Empty(l);
            Assert.Equal(new Ret(0, 50, 900, 600), resto);
        }

        [Fact]
        public void AvisosNoCantoSuperiorDireito()
        {
            var r = Grade.AvisosTopo(new Ret(0, 0, 1920, 1040), 342, 100);
            Assert.Equal(new Ret(1920 - 12 - 342, 12, 342, 100), r);
        }

        [Fact]
        public void NadaSaiDoTamanhoMinimo()
        {
            foreach (var r in Grade.Contas(9, 9, 44, 4).Concat(Grade.Lives(9, 9, 44, 3)))
                Assert.True(r.W >= 1 && r.H >= 1);
        }
    }
}
