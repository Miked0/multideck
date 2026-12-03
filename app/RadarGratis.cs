using System.Collections.Generic;
using System.Text.Json.Nodes;

namespace MultiDeck
{
    /// <summary>
    /// Edição gratuita: do Mercado, só as etiquetas com o veredito em cada anúncio (web/etiquetas.js). O resto
    /// (valor, preços ao anunciar, avisos, painel, alertas e compra automática) é da edição Pro.
    /// </summary>
    internal static class Radar
    {
        public static void Iniciar(Janela j) { }
        public static IEnumerable<string> Scripts() =>
            new[] { Recursos.Texto("web/radar-nucleo.js"), Recursos.Texto("web/etiquetas.js") };
        public static string PaginaBarra(string html) => html;
        public static Dictionary<string, JsonNode> Estado(Janela j) => new Dictionary<string, JsonNode> { ["gratis"] = true };
        public static Dictionary<string, JsonNode> EstadoCelular(Janela j) => new Dictionary<string, JsonNode>();
        public static void DoCelular(Janela j, Remoto.Comando c) { }
        public static void Sincronizar(Janela j, Conta ct) { }
        public static bool Mensagem(Janela j, int i, string tipo, string texto) => false;
        public static bool Comando(Janela j, ComandoBarra c) => false;
    }
}
