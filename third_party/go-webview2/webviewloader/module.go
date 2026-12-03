package webviewloader

// PokeIdle Multi: carrega o WebView2Loader.dll (assinado pela Microsoft) do disco, da pasta do programa.
// A versão original também sabia carregar uma cópia embutida direto da memória — técnica que antivírus
// tratam como suspeita —, então aqui isso foi removido.

import (
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

func caminhoDLL() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "WebView2Loader.dll")
	}
	return "WebView2Loader.dll"
}

var (
	nativeModule                                       = windows.NewLazyDLL(caminhoDLL())
	nativeCreate                                       = nativeModule.NewProc("CreateCoreWebView2EnvironmentWithOptions")
	nativeCompareBrowserVersions                       = nativeModule.NewProc("CompareBrowserVersions")
	nativeGetAvailableCoreWebView2BrowserVersionString = nativeModule.NewProc("GetAvailableCoreWebView2BrowserVersionString")
)

func carregar(p *windows.LazyProc) error {
	if err := nativeModule.Load(); err != nil {
		return fmt.Errorf("Não encontrei o WebView2Loader.dll na pasta do programa (%s): %w", nativeModule.Name, err)
	}
	return p.Find()
}

// CompareBrowserVersions compara duas versões: -1 (v1 < v2), 0 (iguais) ou 1 (v1 > v2).
func CompareBrowserVersions(v1 string, v2 string) (int, error) {
	_v1, err := windows.UTF16PtrFromString(v1)
	if err != nil {
		return 0, err
	}
	_v2, err := windows.UTF16PtrFromString(v2)
	if err != nil {
		return 0, err
	}
	if err := carregar(nativeCompareBrowserVersions); err != nil {
		return 0, err
	}
	var result int
	_, _, err = nativeCompareBrowserVersions.Call(uintptr(unsafe.Pointer(_v1)), uintptr(unsafe.Pointer(_v2)), uintptr(unsafe.Pointer(&result)))
	if err != windows.ERROR_SUCCESS {
		return result, err
	}
	return result, nil
}

// GetInstalledVersion devolve a versão do runtime do WebView2 instalada ("" se não houver).
func GetInstalledVersion() (string, error) {
	if err := carregar(nativeGetAvailableCoreWebView2BrowserVersionString); err != nil {
		return "", err
	}
	var result *uint16
	hr, _, _ := nativeGetAvailableCoreWebView2BrowserVersionString.Call(uintptr(unsafe.Pointer(nil)), uintptr(unsafe.Pointer(&result)))
	defer windows.CoTaskMemFree(unsafe.Pointer(result))
	if hr != uintptr(windows.S_OK) {
		if hr&0xFFFF == uintptr(windows.ERROR_FILE_NOT_FOUND) {
			return "", nil
		}
		return "", fmt.Errorf("GetAvailableCoreWebView2BrowserVersionString returned HRESULT 0x%X", hr)
	}
	return windows.UTF16PtrToString(result), nil
}

// CreateCoreWebView2EnvironmentWithOptions chama a função de mesmo nome do WebView2Loader.dll.
func CreateCoreWebView2EnvironmentWithOptions(browserExecutableFolder, userDataFolder *uint16, environmentOptions uintptr, environmentCompletedHandle uintptr) (uintptr, error) {
	if err := carregar(nativeCreate); err != nil {
		return 0, err
	}
	res, _, _ := nativeCreate.Call(uintptr(unsafe.Pointer(browserExecutableFolder)), uintptr(unsafe.Pointer(userDataFolder)), environmentOptions, environmentCompletedHandle)
	return res, nil
}
