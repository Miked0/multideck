# Licenças de terceiros

O PokeIdle Multi é proprietário a partir da 1.5.0 (veja [`LICENSE`](LICENSE)). Ele inclui ou adapta os componentes abaixo,
cada um sob a própria licença gratuita, cujos textos completos estão nos caminhos indicados.

| Componente | Uso | Licença | Texto |
|---|---|---|---|
| [jchv/go-webview2](https://github.com/jchv/go-webview2) | navegador embutido (pacotes `pkg/edge`, `internal/w32`, `webviewloader`) — **modificado**: o `WebView2Loader.dll` é carregado só do disco, nunca da memória | MIT | [`third_party/go-webview2/LICENSE`](third_party/go-webview2/LICENSE) |
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) | chamadas da API do Windows (pacote `windows`) | BSD-3-Clause | [`third_party/sys/LICENSE`](third_party/sys/LICENSE), [`PATENTS`](third_party/sys/PATENTS) |
| WebView2Loader.dll (Microsoft Edge WebView2 SDK) | carregador do WebView2, distribuído ao lado do `.exe` sem alterações, assinado pela Microsoft | licença de redistribuição do SDK (estilo BSD) | [`third_party/go-webview2/webviewloader/sdk/LICENSE.txt`](third_party/go-webview2/webviewloader/sdk/LICENSE.txt) |
| [PokeIdle Deck](https://github.com/darlanhms/pokeidleDeck) | recompra, eco e "menos animações" (código adaptado em `web/`) | MIT | [`third_party/licencas/PokeIdleDeck-MIT.txt`](third_party/licencas/PokeIdleDeck-MIT.txt) |

Não fazem parte deste repositório (são usados em tempo de execução, baixados pelo próprio usuário):
- **Microsoft Edge WebView2 Runtime** — já vem no Windows 10/11.
- **Extensão /hunt (Hunt for PokeIdle)** — baixada do site oficial de complementos do Firefox
  (addons.mozilla.org) quando o usuário liga a opção; pertence aos seus autores.
- **PokeIdle** (pokeidle.io), seus nomes, imagens e dados — pertencem aos seus donos.
