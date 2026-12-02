# Testes da interface do PokeIdle Multi (Playwright + Chrome).
# A barra é a página web/barra.html; aqui o canal com o programa (chrome.webview.postMessage) é trocado
# por uma lista que o teste lê: window.__posts guarda cada comando que a barra mandaria ao programa.
import json, pathlib, pytest
from playwright.sync_api import sync_playwright

RAIZ = pathlib.Path(__file__).resolve().parent.parent
CHROME = '/usr/bin/google-chrome'

@pytest.fixture(scope='session')
def navegador():
    with sync_playwright() as p:
        b = p.chromium.launch(executable_path=CHROME, args=['--no-sandbox'])
        yield b
        b.close()

@pytest.fixture
def estado():
    return json.loads((RAIZ / 'testes/dados/estado.json').read_text(encoding='utf-8'))

class Barra:
    def __init__(self, pg):
        self.pg = pg
    def atualizar(self, estado):
        self.pg.evaluate('e => pimAtualizar(e)', estado)
    def comandos(self, cmd=None):
        l = self.pg.evaluate('window.__posts')
        return [c for c in l if cmd is None or c.get('cmd') == cmd]

@pytest.fixture
def barra(navegador, estado):
    html = (RAIZ / 'web/barra.html').read_text(encoding='utf-8')
    html = html.replace('window.chrome.webview.postMessage', 'window.__post').replace(
        '<script>', '<script>window.__posts=[];window.__post=(s)=>window.__posts.push(JSON.parse(s));', 1)
    pg = navegador.new_page(viewport={'width': 1366, 'height': 700})
    erros = []
    pg.on('pageerror', lambda e: erros.append(str(e)))
    pg.set_content(html)
    b = Barra(pg)
    b.atualizar(estado)
    yield b
    pg.close()
    assert not erros, f'erros de JavaScript na barra: {erros}'


# ───────── jogo simulado: a página do jogo com os scripts do Multi e um servidor WebSocket falso ─────────
PAGINA = ('<!doctype html><html><head><meta charset="utf-8"></head><body><div id="app"></div><div id="chat-msgs"></div><script>'
          'window.__ws=new WebSocket("wss://pokeidle.io/ws");'
          # o jogo abre o anúncio quando alguém clica num .m-anuncio-link dentro de #chat-msgs
          'window.__anunciosAbertos=[];document.getElementById("chat-msgs").addEventListener("click",(e)=>{const a=e.target.closest(".m-anuncio-link");if(a)window.__anunciosAbertos.push(Number(a.dataset.anuncio));});'
          '</script></body></html>')
ANALYSER = """export function efetividade(atq, d1, d2, tabela){ const l = tabela[atq] ?? {}; let v = d1 ? (l[d1] ?? 1) : 1; if (d2 && d2!==d1) v *= (l[d2] ?? 1); return v; }
export function melhorEfetividadeContra(tiposAtaque, d1, d2, tabela){ let m=0; for (const a of tiposAtaque){ const v=efetividade(a,d1,d2,tabela); if(v>m) m=v;} return m; }
export function analisarHunt(h, ctx){ return { xpTreinadorH: 1000, xpPokemonH: 1000, goldH: 100, killsH: 900 }; }"""
CRIATURAS = {"creatures": [{"pokeId": 10, "name": "Caterpie", "type1": "BUG"}, {"pokeId": 74, "name": "Geodude", "type1": "ROCK", "type2": "GROUND"},
    {"pokeId": 6, "name": "Charizard", "type1": "FIRE", "type2": "FLYING"}, {"pokeId": 94, "name": "Gengar", "type1": "GHOST", "type2": "POISON"},
    {"pokeId": 248, "name": "Tyranitar", "type1": "ROCK", "type2": "DARK"}, {"pokeId": 92, "name": "Gastly", "type1": "GHOST", "type2": "POISON"},
    {"pokeId": 16, "name": "Pidgey", "type1": "NORMAL", "type2": "FLYING"}]}
HUNTS = [{"slug": "floresta", "nome": "Floresta", "nivel": 10, "especies": [{"pokeId": 10, "pontos": 8}, {"pokeId": 16, "pontos": 2}]},
         {"slug": "pedreira", "nome": "Pedreira", "nivel": 300, "especies": [{"pokeId": 74, "pontos": 5}, {"pokeId": 16, "pontos": 5}]},
         {"slug": "torre", "nome": "Torre", "nivel": 150, "especies": [{"pokeId": 92, "pontos": 9}, {"pokeId": 10, "pontos": 1}]},
         {"slug": "vulcao", "nome": "Vulcão", "nivel": 9000, "especies": [{"pokeId": 6, "pontos": 5}]}]
TABELA = {"FIRE": {"BUG": 2, "ROCK": 0.5}, "FLYING": {"BUG": 2, "ROCK": 0.5}, "ROCK": {"FIRE": 2, "FLYING": 2, "BUG": 2},
          "DARK": {"GHOST": 2}, "GHOST": {"GHOST": 2}, "GROUND": {"FIRE": 2, "POISON": 2}}
ESTADO_JOGO = {"level": 789, "huntSlug": "vulcao", "gold": 1, "activeId": 1, "nick": "Miike", "automation": {}, "loja": {"vip": True},
    "pokedex": {"10": {"c": 3}},
    "pokemons": [{"id": 1, "pokeId": 6, "nome": "Charizard", "slot": 0}, {"id": 2, "pokeId": 94, "nome": "Gengar", "slot": 1},
                 {"id": 3, "pokeId": 248, "nome": "Tyranitar", "slot": 2}, {"id": 4, "pokeId": 16, "nome": "Pidgey", "slot": None}]}

ITENS = {"items": [{"id": 77, "name": "Fire Stone", "category": "stone"}, {"id": 78, "name": "Water Stone", "category": "stone"}]}
NOTA_MJS = 'export function notaDePokemon(f){ return f && f.notaTeste != null ? Number(f.notaTeste) : null; }'

class Jogo:
    """A página do jogo: .pg (Playwright), .enviados (o que a página mandou ao servidor), .mandar(msg) (servidor → página)."""
    def __init__(self, pg, enviados, ref):
        self.pg, self.enviados, self._ref = pg, enviados, ref
    def mandar(self, msg):
        self._ref['ws'].send(json.dumps(msg))
    def comandos(self, t):
        return [o for o in self.enviados if o.get('t') == t]
    def servidor(self, fn):
        """fn(msg) é chamada para cada mensagem que a página manda (depois do servidor básico)."""
        self._ref['servidor'] = fn
    def host(self, tipo=None):
        return [o for o in self.pg.evaluate('window.__host') if tipo is None or o.get('tipo') == tipo]

def abrir_jogo(navegador, ajustar_js=lambda nome, js: js):
    enviados, ref = [], {}
    pg = navegador.new_page(viewport={'width': 1280, 'height': 900})
    erros = []
    pg.on('pageerror', lambda e: erros.append(str(e)))
    pg.add_init_script("""Object.defineProperty(window,'__host',{value:[]});window.chrome=window.chrome||{};
      try{Object.defineProperty(window.chrome,'webview',{value:{postMessage:(s)=>window.__host.push(JSON.parse(s))}})}catch(e){}""")
    pg.route('https://pokeidle.io/app', lambda r: r.fulfill(body=PAGINA, content_type='text/html'))
    pg.route('https://pokeidle.io/hunt-analyser.mjs', lambda r: r.fulfill(body=ANALYSER, content_type='text/javascript'))
    pg.route('https://pokeidle.io/assets/creatures.json', lambda r: r.fulfill(body=json.dumps(CRIATURAS), content_type='application/json'))
    pg.route('https://pokeidle.io/assets/items.json', lambda r: r.fulfill(body=json.dumps(ITENS), content_type='application/json'))
    # módulos do jogo que o Radar importa: a nota vem pronta na ficha dos testes (campo notaTeste)
    pg.route('https://pokeidle.io/shared/nota-pokemon.mjs', lambda r: r.fulfill(body=NOTA_MJS, content_type='text/javascript'))
    pg.route('https://pokeidle.io/shared/*.mjs', lambda r: r.fulfill(status=404, body='') if not r.request.url.endswith('nota-pokemon.mjs') else r.fallback())
    pg.route('https://pokeidle.io/assets/creatures-*.json', lambda r: r.fulfill(status=404, body=''))
    def sprites(r):
        lt = r.request.url.split('lt=')[1]
        r.fulfill(body=json.dumps({"retratos": {lt: {"img": f"/assets/asset-packs/outfits/male/{lt}/x.webp", "x": 398, "y": 2, "w": 64, "h": 64, "pw": 4094, "ph": 66}}}), content_type='application/json')
    pg.route('https://pokeidle.io/tracker/api/sprites*', sprites)
    def con(ws):
        ref['ws'] = ws
        def msg(m):
            o = json.loads(m); enviados.append(o)
            # servidor simulado: aplica hunt, ativo e automação e devolve o delta
            if o.get('t') == 'hunt.select': ws.send(json.dumps({"t": "estado", "estado": {"huntSlug": o['slug']}}))
            if o.get('t') == 'team.active': ws.send(json.dumps({"t": "estado", "estado": {"activeId": o['pokemonId']}}))
            if o.get('t') == 'auto.set': ws.send(json.dumps({"t": "estado", "estado": {"automation": {k: v for k, v in o.items() if k != 't'}}}))
            if ref.get('servidor'): ref['servidor'](o)
        ws.on_message(msg)
        ws.send(json.dumps({"t": "welcome", "estado": ESTADO_JOGO, "hunts": HUNTS, "tiposBoost": [], "tabelaTipos": TABELA,
                            "catalogoBolas": [], "itensNossos": [], "mercado": {"catalogo": []}}))
    pg.route_web_socket('wss://pokeidle.io/ws', con)
    for nome in ('hook.js', 'xp.js', 'radar-nucleo.js', 'etiquetas.js', 'jogo.js', 'hunts.js'):
        js = ajustar_js(nome, (RAIZ / 'web' / nome).read_text(encoding='utf-8'))
        if js:
            pg.add_init_script(js)
    pg.goto('https://pokeidle.io/app')
    pg.wait_for_timeout(800)
    return Jogo(pg, enviados, ref), erros

@pytest.fixture
def jogo(navegador):
    j, erros = abrir_jogo(navegador)
    yield j
    j.pg.close()
    assert not erros, f'erros de JavaScript no jogo: {erros}'
