# App do celular, lado do jogo (web/jogo.js): o resumo que vai para o programa e os comandos aceitos.
import pytest
from conftest import abrir_jogo


@pytest.fixture
def jogo(navegador):
    j, erros = abrir_jogo(navegador)
    yield j
    j.pg.close()
    assert not erros, f'erros de JavaScript no jogo: {erros}'


def esperar_remoto(jogo, cond=lambda r: True, timeout=6000):
    fim = jogo.pg.evaluate('Date.now()') + timeout
    while jogo.pg.evaluate('Date.now()') < fim:
        l = [o for o in jogo.host('remoto') if cond(o)]
        if l:
            return l[-1]
        jogo.pg.wait_for_timeout(200)
    raise AssertionError(f'sem resumo remoto: {jogo.host("remoto")[-1:]}')


def test_resumo_da_conta_para_o_celular(jogo):
    r = esperar_remoto(jogo)
    assert r['hunt'] == 'vulcao' and r['nivel'] == 789 and r['ativo'] == 1 and r['vip'] is True
    assert [p['nome'] for p in r['time']] == ['Charizard', 'Gengar', 'Tyranitar']  # Pidgey não está no time
    assert r['time'][0] == {'id': 1, 'nome': 'Charizard', 'nivel': None, 'sh': False, 'pot': 1}
    assert [h['slug'] for h in r['hunts']] == ['floresta', 'pedreira', 'torre']  # a de nível 9000 não está liberada
    assert r['auto'] == {}


def test_resumo_so_vai_de_novo_quando_muda(jogo):
    esperar_remoto(jogo)
    jogo.pg.wait_for_timeout(2500)
    n = len(jogo.host('remoto'))
    jogo.mandar({'t': 'estado', 'estado': {'huntSlug': 'torre', 'automation': {'autoBallSemParar': True, 'pocaoAbaixo': 50, 'lista': [1]}}})
    r = esperar_remoto(jogo, lambda o: o['hunt'] == 'torre')
    assert len(jogo.host('remoto')) == n + 1
    assert r['auto'] == {'autoBallSemParar': True, 'pocaoAbaixo': 50}  # só valores simples


def test_comandos_aceitos(jogo):
    esperar_remoto(jogo)
    ok = jogo.pg.evaluate("""() => [
      window.__pim.remoto({t: 'hunt.select', slug: 'caverna'}),
      window.__pim.remoto({t: 'team.active', pokemonId: '2'}),
      window.__pim.remoto({t: 'auto.set', campos: {autoBallAteCapturar: true, pocaoAbaixo: 40, 'x-y': true, texto: 'a'}}),
    ]""")
    assert ok == [True, True, True]
    jogo.pg.wait_for_timeout(300)
    assert jogo.comandos('hunt.select')[-1] == {'t': 'hunt.select', 'slug': 'caverna'}
    assert jogo.comandos('team.active')[-1] == {'t': 'team.active', 'pokemonId': 2}
    assert jogo.comandos('auto.set')[-1] == {'t': 'auto.set', 'autoBallAteCapturar': True, 'pocaoAbaixo': 40}


@pytest.mark.parametrize('cmd', [
    {'t': 'market.comprar', 'id': 1},          # nada fora da lista
    {'t': 'hunt.select', 'slug': ''},
    {'t': 'team.active', 'pokemonId': 'x'},
    {'t': 'auto.set', 'campos': {'a-b': True}},
    {'t': 'auto.set'},
    None,
])
def test_comandos_recusados(jogo, cmd):
    esperar_remoto(jogo)
    antes = len(jogo.enviados)
    assert jogo.pg.evaluate('c => window.__pim.remoto(c)', cmd) is False
    jogo.pg.wait_for_timeout(200)
    assert len(jogo.enviados) == antes
