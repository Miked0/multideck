# Ranking de hunts, lado do jogo (web/hunts.js): o que vai para o programa e a troca de hunt.
import pytest
from conftest import abrir_jogo


@pytest.fixture
def jogo(navegador):
    j, erros = abrir_jogo(navegador)
    yield j
    j.pg.close()
    assert not erros, f'erros de JavaScript no jogo: {erros}'


def esperar(jogo, cond=lambda r: True, timeout=6000):
    fim = jogo.pg.evaluate('Date.now()') + timeout
    while jogo.pg.evaluate('Date.now()') < fim:
        jogo.pg.evaluate('window.__pimHunts && __pimHunts.atualizar()')
        jogo.pg.wait_for_timeout(300)
        l = [o for o in jogo.host('hunts') if cond(o)]
        if l:
            return l[-1]
    raise AssertionError(f'sem hunts: {jogo.host("hunts")[-1:]}')


def test_manda_so_as_hunts_liberadas_com_estimativa(jogo):
    r = esperar(jogo)
    assert r['atual'] == 'vulcao' and r['nivel'] == 789
    slugs = sorted(h['slug'] for h in r['lista'])
    assert slugs == ['floresta', 'pedreira', 'torre']  # a de nível 9000 não está liberada
    for h in r['lista']:
        assert h['medido'] is False and h['shinies'] == 0
        assert h['xpH'] == 1000 and h['ouroH'] == 100 and h['abatesH'] == 900  # Hunt Analyser do jogo
        assert h['segAbate'] == 4  # 3600 s / 900 abates
    # risco pelos tipos (Charizard ativo): Pedreira tem Geodude (ROCK/GROUND bate ×4 em FIRE/FLYING)
    risco = {h['slug']: (h['risco'], h['riscoFonte']) for h in r['lista']}
    assert risco['pedreira'] == ('alto', 'tipos')
    assert risco['floresta'] == ('baixo', 'tipos')


def test_conta_shiny_capturado_na_hunt_atual(jogo):
    esperar(jogo)
    jogo.mandar({'t': 'estado', 'estado': {'huntSlug': 'torre'}})
    jogo.pg.wait_for_timeout(300)
    jogo.mandar({'t': 'estado', 'estado': {'pkMud': [{'id': 99, 'pokeId': 92, 'shiny': True}]}})
    jogo.mandar({'t': 'estado', 'estado': {'pkMud': [{'id': 99, 'pokeId': 92, 'shiny': True, 'level': 5}]}})  # o mesmo, de novo
    r = esperar(jogo, lambda o: any(h['shinies'] for h in o['lista']))
    assert {h['slug']: h['shinies'] for h in r['lista']}['torre'] == 1


def test_ir_para_uma_hunt(jogo):
    esperar(jogo)
    jogo.pg.evaluate("__pimHunts.ir('floresta')")
    jogo.pg.wait_for_timeout(300)
    assert {'t': 'hunt.select', 'slug': 'floresta'} in jogo.comandos('hunt.select')
    jogo.pg.evaluate("__pimHunts.ir(123)")  # lixo não passa
    assert len(jogo.comandos('hunt.select')) == 1



def test_morte_do_ativo_conta_para_a_hunt(jogo):
    esperar(jogo)
    jogo.mandar({'t': 'estado', 'estado': {'huntSlug': 'floresta'}})
    jogo.pg.wait_for_timeout(300)
    jogo.mandar({'t': 'batalha', 'ev': [{'k': 'morte', 'quem': 'selvagem', 'xpTreinador': 10, 'ouro': 1}] * 5 + [{'k': 'morte', 'quem': 'jogador'}] * 2})
    jogo.pg.wait_for_timeout(31_000)  # o xp.js salva a cada 30 s
    d = jogo.pg.evaluate("JSON.parse(localStorage.getItem('pim-xp-hunts'))")
    assert d['floresta']['abates'] == 5 and d['floresta']['mortes'] == 2


def test_mortes_medidas_viram_risco_e_tempo_de_abate(jogo):
    jogo.pg.evaluate("""localStorage.setItem('pim-xp-hunts', JSON.stringify({ floresta: { xp: 1200, ouro: 120, abates: 120, ms: 12 * 60000, mortes: 3, em: Date.now() } }))""")
    jogo.pg.reload()
    jogo.pg.wait_for_timeout(800)
    r = esperar(jogo, lambda o: any(h['medido'] for h in o['lista']))
    f = {h['slug']: h for h in r['lista']}['floresta']
    assert f['medido'] and f['segAbate'] == 6 and f['mortesH'] == 15  # 120 abates e 3 mortes em 12 min
    assert (f['risco'], f['riscoFonte']) == ('alto', 'medido')
