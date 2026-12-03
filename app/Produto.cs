namespace MultiDeck
{
    /// <summary>Nome e textos do produto. A edição gratuita troca estas linhas no exportador.</summary>
    internal static class Produto
    {
        public const string Nome = "SID Multideck";
        public const string Edicao = "";
        public const bool Gratis = true;

        public static string Titulo => Edicao == "" ? Nome : Nome + " " + Edicao;

        /// <summary>Pasta dos dados em %LOCALAPPDATA% (logins das contas, config).</summary>
        public const string Pasta = "SIDMultideck";
        /// <summary>Pasta da versão antiga: é renomeada para a nova na primeira vez, para não perder os logins.</summary>
        public const string PastaAntiga = "PokeIdleMulti";
        public const string UrlJogo = "https://pokeidle.io/app";
        public const int NumContas = 4;
    }
}
