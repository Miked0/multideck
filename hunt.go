//go:build windows

// A extensão "/hunt for PokeIdle" (mostra, acima do pokémon em campo, as melhores hunts). Ela é só scripts
// e CSS na página do jogo, sem API de navegador, então o programa faz o papel do navegador: baixa a versão
// publicada na loja do Firefox (a mesma 1.0.x da Chrome Web Store), guarda na pasta de dados e injeta nas
// contas. O código dela não vem com o programa (a licença é "todos os direitos reservados"): quem liga é
// que instala, como num navegador. Método igual ao do PokeIdle Deck (src-tauri/src/hunt.rs, licença MIT).
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var (
	huntAddonAPI    = "https://addons.mozilla.org/api/v5/addons/addon/hunt-for-pokeidle/"
	huntPrefixoLoja = "https://addons.mozilla.org/"
)

// A lista pública da Shiny WishList que a extensão mostra; a ponte dela roda fora da página (a CSP do jogo barraria).
var huntWishlistURLs = []string{"https://pokeidleguide.io/api/wishlist", "https://pokeidle-gg.pages.dev/api/wishlist"}

// Liga/desliga sem recarregar o programa: os scripts só rodam se a página tiver a marca 'pim-hunt' = '1'.
const huntGuarda = `(function(){try{return window.top===window&&localStorage.getItem('pim-hunt')==='1'}catch(e){return false}})()`

// A ponte da lista: a página pede por postMessage e o programa busca.
const huntPonte = `if (` + huntGuarda + `) {
  addEventListener('message', (ev) => {
    if (ev.source !== window || !ev.data || ev.data.tipo !== 'pih:wishlist:pedir') return;
    try { window.chrome.webview.postMessage(JSON.stringify({ tipo: 'huntWishlist', id: String(ev.data.id ?? '') })); } catch (e) {}
  });
}`

type huntPacote struct {
	versao  string
	scripts []string
}

var (
	huntAtual     *huntPacote
	huntBaixando  bool
	huntUltimoErr string
)

func huntPasta() string { return filepath.Join(pastaBase(), "extensoes", "hunt-for-pokeidle") }

func compararVersoes(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// Lê a versão instalada mais nova (chamado ao abrir o programa).
func huntCarregar() {
	entradas, _ := os.ReadDir(huntPasta())
	var melhor *huntPacote
	for _, e := range entradas {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		p, err := huntLerPacote(filepath.Join(huntPasta(), e.Name()))
		if err != nil {
			log.Printf("/hunt: ignorando %s: %v", e.Name(), err)
			continue
		}
		if melhor == nil || compararVersoes(p.versao, melhor.versao) > 0 {
			melhor = p
		}
	}
	huntAtual = melhor
}

func huntLerPacote(pasta string) (*huntPacote, error) {
	var man struct {
		Name           string `json:"name"`
		Version        string `json:"version"`
		ContentScripts []struct {
			Matches []string `json:"matches"`
			JS      []string `json:"js"`
			CSS     []string `json:"css"`
			World   string   `json:"world"`
		} `json:"content_scripts"`
	}
	dados, err := os.ReadFile(filepath.Join(pasta, "manifest.json"))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(dados, &man); err != nil {
		return nil, err
	}
	if !strings.Contains(strings.ToLower(man.Name), "hunt") {
		return nil, fmt.Errorf("não é a /hunt: %s", man.Name)
	}
	ler := func(arq string) (string, error) {
		p := filepath.Join(pasta, filepath.FromSlash(arq))
		if rel, err := filepath.Rel(pasta, p); err != nil || strings.HasPrefix(rel, "..") {
			return "", fmt.Errorf("caminho inválido: %s", arq)
		}
		b, err := os.ReadFile(p)
		return string(b), err
	}
	var scripts []string
	for _, cs := range man.ContentScripts {
		doJogo := false
		for _, m := range cs.Matches {
			if strings.Contains(m, "pokeidle.io") {
				doJogo = true
			}
		}
		if !doJogo {
			continue
		}
		for _, arq := range cs.CSS {
			css, err := ler(arq)
			if err != nil {
				return nil, err
			}
			lit, _ := json.Marshal(css)
			// o script de início roda antes de existir o <html>: espera ele aparecer
			scripts = append(scripts, `if (`+huntGuarda+`) { (() => { const s = document.createElement('style'); s.dataset.pim = 'hunt'; s.textContent = `+string(lit)+`;
  const add = () => (document.head || document.documentElement).appendChild(s);
  if (document.documentElement) return add();
  new MutationObserver((_, o) => { if (document.documentElement) { o.disconnect(); add(); } }).observe(document, { childList: true }); })(); }`)
		}
		// o que roda no "mundo isolado" é a ponte da lista, que o programa substitui pela dele
		if cs.World == "MAIN" {
			for _, arq := range cs.JS {
				js, err := ler(arq)
				if err != nil {
					return nil, err
				}
				// os arquivos dela são IIFEs: o bloco não muda o escopo, e não roda nos iframes (Cloudflare, anúncios)
				scripts = append(scripts, "if ("+huntGuarda+") {\n"+js+"\n}")
			}
		}
	}
	if len(scripts) == 0 {
		return nil, fmt.Errorf("a extensão não tem scripts para o jogo")
	}
	scripts = append(scripts, huntPonte)
	return &huntPacote{versao: man.Version, scripts: scripts}, nil
}

// Baixa a versão publicada se for mais nova que a instalada (roda fora da linha da janela).
func huntInstalar() (string, error) {
	cli := &http.Client{Timeout: 45 * time.Second}
	resp, err := cli.Get(huntAddonAPI)
	if err != nil {
		return "", err
	}
	var info struct {
		CurrentVersion struct {
			Version string `json:"version"`
			File    struct {
				URL string `json:"url"`
			} `json:"file"`
		} `json:"current_version"`
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&info)
	resp.Body.Close()
	if err != nil {
		return "", fmt.Errorf("resposta da loja inesperada: %v", err)
	}
	versao, url := info.CurrentVersion.Version, info.CurrentVersion.File.URL
	if versao == "" || !strings.HasPrefix(url, huntPrefixoLoja) {
		return "", fmt.Errorf("a loja não deu a versão/arquivo (%q)", url)
	}
	if huntAtual != nil && compararVersoes(huntAtual.versao, versao) >= 0 {
		return huntAtual.versao, nil
	}
	resp, err = cli.Get(url)
	if err != nil {
		return "", err
	}
	dados, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	resp.Body.Close()
	if err != nil {
		return "", err
	}
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("download HTTP %d", resp.StatusCode)
	}
	destino := filepath.Join(huntPasta(), versao)
	temp := filepath.Join(huntPasta(), "."+versao+"-baixando")
	os.RemoveAll(temp)
	if err := descompactar(dados, temp); err != nil {
		return "", err
	}
	if _, err := huntLerPacote(temp); err != nil {
		os.RemoveAll(temp)
		return "", err
	}
	os.RemoveAll(destino)
	if err := os.Rename(temp, destino); err != nil {
		return "", err
	}
	// apaga as versões antigas
	entradas, _ := os.ReadDir(huntPasta())
	for _, e := range entradas {
		if e.Name() != versao {
			os.RemoveAll(filepath.Join(huntPasta(), e.Name()))
		}
	}
	return versao, nil
}

func descompactar(dados []byte, para string) error {
	z, err := zip.NewReader(bytes.NewReader(dados), int64(len(dados)))
	if err != nil {
		return err
	}
	for _, f := range z.File {
		alvo := filepath.Join(para, filepath.FromSlash(f.Name))
		if rel, err := filepath.Rel(para, alvo); err != nil || strings.HasPrefix(rel, "..") {
			continue // nome perigoso no zip: ignora
		}
		if f.FileInfo().IsDir() {
			os.MkdirAll(alvo, 0o755)
			continue
		}
		os.MkdirAll(filepath.Dir(alvo), 0o755)
		r, err := f.Open()
		if err != nil {
			return err
		}
		b, err := io.ReadAll(io.LimitReader(r, 20<<20))
		r.Close()
		if err != nil {
			return err
		}
		if err := os.WriteFile(alvo, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Põe os scripts da /hunt numa conta (uma vez por navegador; valem a partir da próxima carga da página).
func huntInjetar(ct *conta) bool {
	if huntAtual == nil || ct.web == nil || ct.huntVersao == huntAtual.versao {
		return false
	}
	for _, s := range huntAtual.scripts {
		ct.web.Init(s)
	}
	ct.huntVersao = huntAtual.versao
	return true
}

// Marca ligada/desligada na página e recarrega para valer.
func huntAplicar(ct *conta, recarregar bool) {
	if ct.web == nil {
		return
	}
	v := "0"
	if cfg.Hunt {
		v = "1"
	}
	js := "try{localStorage.setItem('pim-hunt','" + v + "')}catch(e){}"
	if recarregar {
		js += ";location.reload()"
	}
	ct.web.Eval(js)
}

// Liga/desliga pela barra. Ligar pela primeira vez baixa a extensão.
func huntAlternar(on bool) {
	cfg.Hunt = on
	salvarConfig()
	if !on {
		for _, ct := range contas {
			huntAplicar(ct, true)
		}
		return
	}
	if huntAtual != nil {
		for _, ct := range contas {
			huntInjetar(ct)
			huntAplicar(ct, true)
		}
		return
	}
	huntBaixarAsync(true)
}

func huntBaixarAsync(aplicarDepois bool) {
	if huntBaixando {
		return
	}
	huntBaixando = true
	huntUltimoErr = ""
	go func() {
		versao, err := huntInstalar()
		res := map[string]any{"versao": versao, "aplicar": aplicarDepois}
		if err != nil {
			res["erro"] = err.Error()
		}
		dados, _ := json.Marshal(res)
		filaMu.Lock()
		fila = append(fila, mensagem{origem: -3, texto: string(dados)})
		filaMu.Unlock()
		pPostMessage.Call(janela, wmApp, 0, 0)
	}()
}

// Fim do download (na linha da janela).
func huntDownloadTerminou(texto string) {
	huntBaixando = false
	var r struct {
		Versao  string `json:"versao"`
		Erro    string `json:"erro"`
		Aplicar bool   `json:"aplicar"`
	}
	json.Unmarshal([]byte(texto), &r)
	if r.Erro != "" {
		huntUltimoErr = r.Erro
		log.Printf("/hunt: falha ao baixar: %s", r.Erro)
		avisarBarra("Não consegui baixar a /hunt: " + r.Erro)
		if huntAtual == nil {
			cfg.Hunt = false
			salvarConfig()
		}
		return
	}
	antes := ""
	if huntAtual != nil {
		antes = huntAtual.versao
	}
	if antes != r.Versao {
		huntCarregar()
	}
	if huntAtual == nil {
		avisarBarra("A /hunt baixou, mas não consegui ler os arquivos dela.")
		return
	}
	log.Printf("/hunt %s instalada", huntAtual.versao)
	if r.Aplicar {
		avisarBarra("/hunt " + huntAtual.versao + " instalada: recarregando as contas.")
		for _, ct := range contas {
			huntInjetar(ct)
			huntAplicar(ct, true)
		}
	} else if antes != "" && antes != huntAtual.versao {
		avisarBarra("/hunt atualizada para " + huntAtual.versao + ": vale nas contas abertas depois de recarregar.")
	}
}

// A lista de desejos (Shiny WishList) que a extensão pede: o programa busca e devolve à página.
func huntWishlist(i int, id string) {
	if len(id) > 64 {
		return
	}
	go func() {
		cli := &http.Client{Timeout: 20 * time.Second}
		var corpo json.RawMessage
		erro := "não consegui buscar a lista"
		for _, u := range huntWishlistURLs {
			resp, err := cli.Get(u)
			if err != nil {
				continue
			}
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
			resp.Body.Close()
			if resp.StatusCode == 200 && json.Valid(b) {
				corpo, erro = b, ""
				break
			}
		}
		res := map[string]any{"conta": i, "id": id}
		if erro != "" {
			res["erro"] = erro
		} else {
			res["dados"] = corpo
		}
		dados, _ := json.Marshal(res)
		filaMu.Lock()
		fila = append(fila, mensagem{origem: -4, texto: string(dados)})
		filaMu.Unlock()
		pPostMessage.Call(janela, wmApp, 0, 0)
	}()
}

func huntWishlistEntregar(texto string) {
	var r struct {
		Conta int `json:"conta"`
	}
	if json.Unmarshal([]byte(texto), &r) != nil || r.Conta < 0 || r.Conta >= numContas || contas[r.Conta].web == nil {
		return
	}
	// a resposta inteira (id + dados ou erro) vai como o objeto da mensagem 'pih:wishlist:lista'
	contas[r.Conta].web.Eval("(() => { const r = " + texto + "; delete r.conta; postMessage({ tipo: 'pih:wishlist:lista', ...r }, location.origin); })()")
}
