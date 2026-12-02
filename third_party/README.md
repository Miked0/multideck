# third_party

Dependências versionadas aqui para o build funcionar sem baixar nada (`go.mod` aponta para estas pastas com `replace`).

- `go-webview2/` — só os pacotes usados de [jchv/go-webview2](https://github.com/jchv/go-webview2).
  **Modificação:** `webviewloader/module.go` foi reescrito para carregar o `WebView2Loader.dll` da pasta do
  programa. O original embutia a DLL no `.exe` e a carregava direto da memória (via go-winloader), técnica
  que antivírus tratam como suspeita. Só a DLL x64 foi mantida (`webviewloader/sdk/x64/`).
- `sys/` — só o pacote `windows` de golang.org/x/sys.
- `licencas/` — licenças de código adaptado (PokeIdle Deck).

Detalhes e licenças: [`../THIRD_PARTY_NOTICES.md`](../THIRD_PARTY_NOTICES.md).
