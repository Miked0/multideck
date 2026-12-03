module pokeidle-multi

go 1.21

require (
	github.com/jchv/go-webview2 v0.0.0
	golang.org/x/sys v0.30.0
)

// Dependências versionadas no próprio repositório (o build não precisa baixar nada).
// go-webview2 foi modificado: carrega o WebView2Loader.dll do disco, nunca da memória (ver third_party/README.md).
replace (
	github.com/jchv/go-webview2 => ./third_party/go-webview2
	golang.org/x/sys => ./third_party/sys
)
