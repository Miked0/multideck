# Tela do app do celular (web/celular.html), servida pelo Multi. Aqui o "PC" é simulado com page.route.
import json, pytest
from conftest import RAIZ

TOKEN = 'a' * 64
JOGO = {'tipo': 'remoto', 'hunt': 'vulcao', 'nivel': 789, 'ativo': 1, 'vip': True,
        'time': [{'id': 1, 'nome': 'Charizard', 'nivel': 700, 'sh': True, 'pot': 5}, {'id': 2, 'nome': 'Gengar', 'nivel': 650, 'sh': False, 'pot': 1}],
        'auto': {'autoBallAteCapturar': True, 'autoBallSemParar': False, 'limiteBolas': 50},
        'hunts': [{'slug': 'floresta', 'nome': 'Floresta', 'nivel': 10, 'regiao': 'Kanto'}, {'slug': 'vulcao', 'nome': 'Vulcão', 'nivel': 500, 'regiao': 'Kanto'},
                  {'slug': 'torre', 'nome': 'Torre', 'nivel': 700, 'regiao': 'Johto'}]}
ESTADO = {'app': 'PokeIdle Multi', 'principal': 0, 'radarLiberado': True, 'radarNick': 'Miike',
          'radar': {'on': True, 'compra': {'on': False, 'travado': True}},
          'contas': [{'i': 0, 'nome': 'Miike', 'ligada': True, 'jogo': JOGO,
                      'rel': {'conectado': True, 'nick': 'Miike', 'ouro': 1234567, 'xpH': 45000, 'nivel': 789,
                              'radar': {'ofertas': [{'id': 9, 'nome': 'Dragonite', 'sh': False, 'lv': 90, 'preco': 300, 'moeda': 'orb', 'veredito': 'otimo', 'pct': 0.7}],
                                        'compra': {'compras': 1, 'pausado': False}}}},
                     {'i': 1, 'nome': 'Miked0', 'ligada': False}]}


class PC:
    def __init__(self):
        self.cmds, self.estado, self.status = [], json.loads(json.dumps(ESTADO)), 200


def abrir(navegador, pc, hash_='#t=' + TOKEN):
    pg = navegador.new_page(viewport={'width': 390, 'height': 800})
    erros = []
    pg.on('pageerror', lambda e: erros.append(str(e)))
    html = (RAIZ / 'web/celular.html').read_text(encoding='utf-8')

    def rota(r):
        url = r.request.url
        if url.startswith('http://pim.test/api/'):
            if r.request.headers.get('authorization') != 'Bearer ' + TOKEN or pc.status == 401:
                return r.fulfill(status=401, content_type='application/json', body='{"erro":"pareie de novo"}')
            if pc.status != 200:
                return r.abort()
            if url.endswith('/api/cmd'):
                pc.cmds.append(json.loads(r.request.post_data))
                return r.fulfill(status=202, content_type='application/json', body='{"ok":true}')
            return r.fulfill(status=200, content_type='application/json', body=json.dumps(pc.estado))
        return r.fulfill(status=200, content_type='text/html', body=html)
    pg.route('http://pim.test/**', rota)
    pg.goto('http://pim.test/' + hash_)
    pg.erros = erros
    return pg


@pytest.fixture
def pc():
    return PC()


@pytest.fixture
def tela(navegador, pc):
    pg = abrir(navegador, pc)
    pg.wait_for_selector('#hunt')
    yield pg
    assert pg.erros == []
    pg.close()


def test_mostra_status_da_conta(tela):
    texto = tela.inner_text('main')
    assert 'Miike' in texto and '789' in texto and '1,2 mi' in texto and '45 mil' in texto


def test_abas_marcam_a_principal_e_a_desligada(tela):
    abas = tela.locator('.aba')
    assert abas.count() == 2
    assert '★' in abas.nth(0).inner_text()
    abas.nth(1).click()
    assert 'Conta desligada' in tela.inner_text('main')


def test_troca_de_hunt_agrupada_por_regiao(tela, pc):
    grupos = tela.eval_on_selector_all('#hunt optgroup', 'l => l.map(g => g.label)')
    assert grupos == ['Kanto', 'Johto']
    assert tela.eval_on_selector('#hunt', 's => s.value') == 'vulcao'
    tela.select_option('#hunt', 'torre')
    tela.click('#hunt-ok')
    tela.wait_for_function('document.querySelector("#toast").textContent.includes("Torre")')
    assert pc.cmds == [{'conta': 0, 't': 'hunt.select', 'slug': 'torre'}]


def test_troca_o_pokemon_ativo_e_ignora_o_que_ja_esta_ativo(tela, pc):
    tela.click('[data-ativo="1"]')
    tela.click('[data-ativo="2"]')
    tela.wait_for_timeout(200)
    assert pc.cmds == [{'conta': 0, 't': 'team.active', 'pokemonId': 2}]


def test_automacoes_com_nomes_amigaveis(tela, pc):
    texto = tela.inner_text('main')
    assert 'Bola até capturar' in texto and 'Bola sem parar' in texto and 'Limite Bolas' in texto
    tela.click('[data-auto="autoBallSemParar"]')
    tela.fill('[data-auto-num="limiteBolas"]', '80')
    tela.press('[data-auto-num="limiteBolas"]', 'Enter')
    tela.locator('[data-auto-num="limiteBolas"]').evaluate('e => e.dispatchEvent(new Event("change", {bubbles:true}))')
    tela.wait_for_timeout(300)
    assert {'conta': 0, 't': 'auto.set', 'campos': {'autoBallSemParar': True}} in pc.cmds
    assert {'conta': 0, 't': 'auto.set', 'campos': {'limiteBolas': 80}} in pc.cmds



def test_token_invalido_pede_pareamento(navegador, pc):
    pc.status = 401
    pg = abrir(navegador, pc)
    pg.wait_for_selector('#pareie')
    pg.close()


def test_sem_token_pede_pareamento(navegador, pc):
    pg = abrir(navegador, pc, hash_='')
    pg.wait_for_selector('#pareie')
    pg.close()


def test_token_fica_guardado_para_a_proxima_vez(navegador, pc):
    pg = abrir(navegador, pc)
    pg.wait_for_selector('#hunt')
    pg.goto('http://pim.test/')
    pg.wait_for_selector('#hunt')
    pg.close()


def test_pc_fora_do_ar_mantem_ultimo_estado(tela, pc):
    pc.status = 0
    tela.evaluate('atualizar()')
    tela.wait_for_selector('.alerta')
    assert 'Miike' in tela.inner_text('main')


def test_sem_o_radar_no_estado_nao_mostra_o_cartao_do_radar(navegador, pc):
    for k in ('radarLiberado', 'radarNick', 'radar'):
        pc.estado.pop(k)
    pg = abrir(navegador, pc)
    pg.wait_for_selector('#hunt')
    assert 'Radar' not in pg.inner_text('main')
    pg.close()
