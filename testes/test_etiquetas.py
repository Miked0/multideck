# Etiquetas do Mercado da edição gratuita (web/etiquetas.js): só o veredito, sem o Radar completo.
import time
import pytest
from conftest import abrir_jogo

DIA = 86_400_000
CARDS = """<div id="cm-lista">
  <div class="cm-card poke"><div class="cm-info"><div class="cm-sub">Nível 100</div></div></div>
  <div class="cm-card poke"><div class="cm-info"><div class="cm-sub">Nível 100</div></div></div>
</div>"""


def ficha():
    return {'speciesId': 6, 'level': 100, 'potencia': 3, 'shiny': False, 'notaTeste': 5.0, 'ivs': {'hp': 20}}


@pytest.fixture
def jogo(navegador):
    # como na edição gratuita: sem o radar.js
    j, erros = abrir_jogo(navegador, lambda nome, js: '' if nome == 'radar.js' else js)
    j.pg.evaluate('localStorage.clear()')
    agora = j.pg.evaluate('Date.now()')
    vendas = [{'tipo': 'pokemon', 'moeda': 'orb', 'bruto': 1000, 'em': agora - DIA, 'ficha': ficha()} for _ in range(6)]

    def responder(o):
        if o.get('t') == 'market.historicoGlobal':
            j.mandar({'t': 'market', 'aba': 'historicoGlobal', 'seq': o['seq'], 'pagina': o['pagina'], 'temMais': False, 'linhas': vendas})
    j.servidor(responder)
    yield j
    j.pg.close()
    assert not erros, f'erros de JavaScript no jogo: {erros}'


def esperar(jogo, cond, timeout=8000):
    fim = time.time() + timeout / 1000
    while time.time() < fim:
        if cond():
            return True
        jogo.pg.wait_for_timeout(150)
    return cond()


def test_veredito_em_cada_card_sem_o_valor(jogo):
    assert jogo.pg.evaluate('!!window.__pimEtiquetas && !window.__pimMercadoPro')
    jogo.pg.evaluate('h => document.body.insertAdjacentHTML("beforeend", h)', CARDS)
    a = {'id': 1, 'tipo': 'pokemon', 'preco': 600, 'moeda': 'orb', 'qtd': 1, 'ficha': ficha()}
    b = {'id': 2, 'tipo': 'pokemon', 'preco': 1150, 'moeda': 'orb', 'qtd': 1, 'ficha': ficha()}
    jogo.mandar({'t': 'market', 'aba': 'vitrine', 'linhas': [a, b]})
    assert esperar(jogo, lambda: jogo.pg.locator('.pim-et').all_inner_texts() == ['EXCEPCIONAL', 'CARO'])
    dica = jogo.pg.get_attribute('.pim-et >> nth=0', 'title')
    assert '6 venda(s) parecida(s)' in dica and 'Pro' in dica
    assert 'vale' not in dica  # o valor estimado é da Pro
    h = jogo.comandos('market.historicoGlobal')
    assert len(h) == 1 and h[0]['busca'] == 'Charizard' and h[0]['tipo'] == 'pokemon'


