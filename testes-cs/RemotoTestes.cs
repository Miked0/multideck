using System;
using System.Collections.Generic;
using System.Net;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;
using MultiDeck.Remoto;
using Xunit;

namespace MultiDeck.Testes
{
    public class RemotoTestes
    {
        static readonly IPAddress TS = IPAddress.Parse("100.101.1.2");

        static Resposta Pedido(Servidor s, string metodo, string caminho, string corpo, IPAddress ip, string token = null)
        {
            var cab = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
            if (token != null) cab["authorization"] = "Bearer " + token;
            return s.Tratar(metodo, caminho, cab, Encoding.UTF8.GetBytes(corpo ?? ""), ip);
        }

        static string Parear(Servidor s)
        {
            var pin = s.NovoPIN();
            var r = Pedido(s, "POST", "/api/parear", "{\"pin\":\"" + pin + "\",\"nome\":\"Moto\"}", TS);
            Assert.Equal(200, r.Status);
            var tok = JsonNode.Parse(r.Corpo)["token"].GetValue<string>();
            Assert.Equal(64, tok.Length);
            return tok;
        }

        [Theory]
        [InlineData("127.0.0.1", false, true)]
        [InlineData("::1", false, true)]
        [InlineData("100.64.0.1", false, true)]
        [InlineData("100.127.255.254", false, true)]
        [InlineData("100.128.0.1", false, false)]
        [InlineData("fd7a:115c:a1e0::5", false, true)]
        [InlineData("192.168.0.10", false, false)]
        [InlineData("192.168.0.10", true, true)]
        [InlineData("8.8.8.8", true, false)]
        [InlineData("::ffff:100.70.1.2", false, true)]
        public void OrigemPermitida(string ip, bool lan, bool ok) =>
            Assert.Equal(ok, Servidor.OrigemPermitida(IPAddress.Parse(ip), lan));

        [Fact]
        public void ForaDaRedeRecusa() =>
            Assert.Equal(403, Pedido(new Servidor(), "GET", "/api/ping", "", IPAddress.Parse("8.8.8.8")).Status);

        [Fact]
        public void PareamentoETokenGuardadoSoComoHash()
        {
            List<Aparelho> mudou = null;
            var s = new Servidor { AoMudar = l => mudou = l };
            var tok = Parear(s);
            Assert.Single(mudou);
            Assert.Equal("Moto", mudou[0].Nome);
            Assert.Equal(Servidor.HashToken(tok), mudou[0].Hash);
            Assert.Equal("", s.PIN().pin); // um código, um pareamento
            Assert.Equal(200, Pedido(s, "GET", "/api/estado", "", TS, tok).Status);
            Assert.Equal(401, Pedido(s, "GET", "/api/estado", "", TS, new string('a', 64)).Status);
            Assert.Equal(401, Pedido(s, "GET", "/api/estado", "", TS).Status);
        }

        [Fact]
        public void PINErradoEsgotaTentativas()
        {
            var s = new Servidor();
            var pin = s.NovoPIN();
            var errado = pin == "000000" ? "111111" : "000000";
            for (int i = 0; i < Servidor.MaxTentativas; i++)
                Assert.Equal(403, Pedido(s, "POST", "/api/parear", "{\"pin\":\"" + errado + "\"}", IPAddress.Loopback).Status);
            Assert.Equal(403, Pedido(s, "POST", "/api/parear", "{\"pin\":\"" + pin + "\"}", IPAddress.Loopback).Status);
        }

        [Fact]
        public void PINVence()
        {
            var agora = DateTime.Now;
            var s = new Servidor { Agora = () => agora };
            var pin = s.NovoPIN();
            agora = agora + Servidor.ValidadePIN + TimeSpan.FromSeconds(1);
            Assert.Equal(403, Pedido(s, "POST", "/api/parear", "{\"pin\":\"" + pin + "\"}", IPAddress.Loopback).Status);
        }

        [Fact]
        public void ComandosVaoParaAFila()
        {
            var s = new Servidor();
            var tok = Parear(s);
            var bons = new[]
            {
                "{\"conta\":0,\"t\":\"hunt.select\",\"slug\":\"vulcao\"}",
                "{\"conta\":2,\"t\":\"team.active\",\"pokemonId\":7}",
                "{\"conta\":1,\"t\":\"auto.set\",\"campos\":{\"autoBallSemParar\":true}}",
                "{\"conta\":0,\"t\":\"radar\",\"radar\":{\"on\":false}}",
            };
            foreach (var b in bons) Assert.Equal(202, Pedido(s, "POST", "/api/cmd", b, TS, tok).Status);
            var ruins = new[]
            {
                "{\"conta\":9,\"t\":\"hunt.select\",\"slug\":\"x\"}", "{\"conta\":0,\"t\":\"hunt.select\"}",
                "{\"conta\":0,\"t\":\"market.comprar\"}", "{\"conta\":0,\"t\":\"auto.set\",\"campos\":{}}",
                "{\"conta\":0,\"t\":\"radar\"}", "lixo",
            };
            foreach (var b in ruins) Assert.Equal(400, Pedido(s, "POST", "/api/cmd", b, TS, tok).Status);
            Assert.Equal(401, Pedido(s, "POST", "/api/cmd", bons[0], TS).Status);
            var l = s.Comandos();
            Assert.Equal(4, l.Count);
            Assert.Equal("vulcao", l[0].Slug);
            Assert.Equal(7, l[1].PokemonId);
            Assert.False(l[3].Radar.On.Value);
            Assert.Empty(s.Comandos());
        }

        [Fact]
        public void EstadoDevolveOUltimoRetrato()
        {
            var s = new Servidor();
            var tok = Parear(s);
            s.DefinirEstado(Encoding.UTF8.GetBytes("{\"contas\":[{\"nick\":\"Miike\"}]}"));
            Assert.Contains("Miike", Encoding.UTF8.GetString(Pedido(s, "GET", "/api/estado", "", IPAddress.Loopback, tok).Corpo));
        }

        [Fact]
        public void AparelhosDoConfigContinuamValendoERevogarDerruba()
        {
            var s = new Servidor();
            var tok = Parear(s);
            var s2 = new Servidor();
            s2.DefinirAparelhos(s.Aparelhos());
            Assert.Equal(200, Pedido(s2, "GET", "/api/estado", "", IPAddress.Loopback, tok).Status);
            s2.DefinirAparelhos(null);
            Assert.Equal(401, Pedido(s2, "GET", "/api/estado", "", IPAddress.Loopback, tok).Status);
        }

        [Fact]
        public void AjustarRadarMexeSoNosBotoes()
        {
            var antes = JsonNode.Parse("{\"on\":false,\"avisar\":\"bom\",\"alertas\":[{\"especie\":6}],\"compra\":{\"on\":false,\"travado\":true,\"comprasDia\":3}}");
            var d = Servidor.AjustarRadar(antes, new BotoesRadar { On = true, CompraOn = true, Travado = false });
            Assert.True(d["on"].GetValue<bool>());
            Assert.True(d["compra"]["on"].GetValue<bool>());
            Assert.False(d["compra"]["travado"].GetValue<bool>());
            Assert.Equal("bom", d["avisar"].GetValue<string>());
            Assert.Equal(3, d["compra"]["comprasDia"].GetValue<int>());
            Assert.False(antes["on"].GetValue<bool>()); // não mexe no original
            Assert.Equal("{\"on\":true}", Servidor.AjustarRadar(null, new BotoesRadar { On = true }).ToJsonString());
        }
    }
}
