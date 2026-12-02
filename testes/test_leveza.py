# O programa não pode ficar trabalhando à toa: sem mudança no jogo, a conta quase não manda nada.

def relatorios(j):
    return [h for h in j.pg.evaluate('window.__host') if h.get('tipo') == 'relatorio']

def test_sem_mudanca_a_conta_nao_fica_mandando_relatorio(jogo):
    jogo.pg.wait_for_timeout(1500)
    antes = len(relatorios(jogo))
    jogo.pg.wait_for_timeout(5000)  # nada muda no jogo
    assert len(relatorios(jogo)) - antes <= 1

def test_mudanca_no_jogo_chega_logo(jogo):
    jogo.pg.wait_for_timeout(1500)
    jogo.mandar({"t": "estado", "estado": {"gold": 777}})
    jogo.pg.wait_for_timeout(2500)
    assert relatorios(jogo)[-1]['ouro'] == 777
