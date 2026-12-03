using System;
using System.Collections.Generic;
using MultiDeck.Regras;
using Xunit;

namespace MultiDeck.Testes
{
    public class RegrasTestes
    {
        static Situacao NoAr(params string[] canais)
        {
            var s = new Situacao();
            foreach (var c in canais) s.NoAr.Add(new Oficial { Canal = c, Nome = c });
            return s;
        }

        [Fact]
        public void VagaVaziaPegaOPreferidoNoAr()
        {
            var e = new Escolhedor { Preferidos = new List<string> { "biscoitao" } };
            var (c, m) = e.Decidir("0/twitch", "", new string[0], NoAr("fulano", "Biscoitao_TV"), DateTime.Now);
            Assert.Equal(("Biscoitao_TV", "vaga vazia"), (c, m));
        }

        [Fact]
        public void OficialForaDoArSoTrocaDepoisDaTolerancia()
        {
            var e = new Escolhedor { Tolerancia = TimeSpan.FromSeconds(60) };
            var x = NoAr("outro");
            x.Fora.Add("caiu");
            var t0 = new DateTime(2026, 1, 1, 10, 0, 0);
            Assert.Equal("", e.Decidir("v", "caiu", new string[0], x, t0).canal);
            Assert.Equal("", e.Decidir("v", "caiu", new string[0], x, t0.AddSeconds(30)).canal);
            Assert.Equal(("outro", "saiu do ar"), e.Decidir("v", "caiu", new string[0], x, t0.AddSeconds(61)));
        }

        [Fact]
        public void CanalQueNaoEOficialNaoMexe()
        {
            var e = new Escolhedor();
            Assert.Equal("", e.Decidir("v", "meucanal", new string[0], NoAr("outro"), DateTime.Now).canal);
        }

        [Fact]
        public void SobeParaPreferidoMelhorEEvitaAOutraVaga()
        {
            var e = new Escolhedor { Preferidos = new List<string> { "yoda", "keenzy" } };
            Assert.Equal(("yoda", "preferido no ar"), e.Decidir("v", "keenzy", new string[0], NoAr("keenzy", "yoda"), DateTime.Now));
            Assert.Equal("", e.Decidir("v", "keenzy", new[] { "yoda" }, NoAr("keenzy", "yoda"), DateTime.Now).canal);
        }

        [Fact]
        public void NormalizarTiraAcento()
        {
            Assert.Equal("biscoitao", Texto.Normalizar("Biscoitão!"));
            Assert.True(Escolhedor.CanalValido("abc_1-2"));
            Assert.False(Escolhedor.CanalValido("a b"));
        }

        [Fact]
        public void PrincipalEAPrimeiraDaOrdem()
        {
            Assert.Equal(2, Contas.Principal(new[] { 1, 3, 0, 2 }));
        }

        [Fact]
        public void DescendentesDoProcesso()
        {
            var pai = new Dictionary<uint, uint> { [10] = 1, [11] = 10, [12] = 11, [20] = 1, [13] = 13 };
            Assert.Equal(new uint[] { 10, 11, 12 }, Processos.Descendentes(pai, 10));
        }
    }

    public class RankingHuntsTestes
    {
        static List<HuntInfo> Lista() => new List<HuntInfo>
        {
            new HuntInfo { Slug = "a", Nome = "A", XpH = 1000, OuroH = 50, AbatesH = 300 },
            new HuntInfo { Slug = "b", Nome = "B", XpH = 1050, OuroH = 90, AbatesH = 200 },
            new HuntInfo { Slug = "c", Nome = "C", XpH = 1500, OuroH = 10, AbatesH = 100, Shinies = 2 },
            new HuntInfo { Slug = "z", Nome = "Z", XpH = 0 },
        };

        [Fact]
        public void OrdenaPorObjetivo()
        {
            Assert.Equal("c", RankingHunts.Ordenar(Lista(), "xp")[0].Slug);
            Assert.Equal("b", RankingHunts.Ordenar(Lista(), "ouro")[0].Slug);
            Assert.Equal("a", RankingHunts.Ordenar(Lista(), "shiny")[0].Slug);
            Assert.DoesNotContain(RankingHunts.Ordenar(Lista(), "xp"), h => h.Slug == "z");
        }

        [Fact]
        public void SoTrocaComGanhoDeVerdade()
        {
            Assert.Equal("c", RankingHunts.Trocar(Lista(), "xp", "a").Slug);   // +50%
            Assert.Null(RankingHunts.Trocar(Lista(), "xp", "c"));              // já está na melhor
            var l = Lista();
            l.RemoveAt(2);
            Assert.Null(RankingHunts.Trocar(l, "xp", "a"));                    // B é só 5% melhor
            Assert.Equal("b", RankingHunts.Trocar(l, "xp", "sumiu").Slug);     // atual fora da lista
            Assert.Null(RankingHunts.Trocar(l, "", "a"));                      // sem objetivo
        }

        [Fact]
        public void NuncaTrocaSozinhoParaHuntDeRiscoAlto()
        {
            var l = Lista();
            l[2].Risco = "alto";                                               // C rende mais, mas mata
            Assert.Null(RankingHunts.Trocar(l, "xp", "a"));                    // B só 5% melhor: fica
            l[1].XpH = 1200;
            Assert.Equal("b", RankingHunts.Trocar(l, "xp", "a").Slug);         // a melhor segura
            Assert.Equal("c", RankingHunts.Ordenar(l, "xp")[0].Slug);          // a lista continua mostrando C
            Assert.Equal("b", RankingHunts.Trocar(l, "xp", "c").Slug);         // estando numa de risco alto, sai
        }
    }
}
