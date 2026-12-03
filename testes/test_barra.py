from conftest import RAIZ
import copy

def test_clique_que_atravessa_uma_atualizacao_ainda_executa(barra, estado):
    # o programa manda o estado várias vezes por segundo; um clique (aperta → solta) que atravessa
    # uma dessas atualizações tem que chegar ao programa
    pg = barra.pg
    bt = pg.locator('.card[data-i="1"] [data-acao="alternar"]')
    pg.hover('.card[data-i="1"]')
    caixa = bt.bounding_box()
    pg.mouse.move(caixa['x'] + caixa['width'] / 2, caixa['y'] + caixa['height'] / 2)
    pg.mouse.down()
    novo = copy.deepcopy(estado)
    novo['contas'][0]['rel']['ouro'] += 1
    barra.atualizar(novo)
    pg.mouse.up()
    assert barra.comandos('alternar') == [{'cmd': 'alternar', 'i': 1}]


def test_clique_no_ouro_que_muda_no_meio_ainda_seleciona_a_conta(barra, estado):
    # o ouro é redesenhado a cada atualização; clicar em cima dele tem que selecionar a conta
    pg = barra.pg
    caixa = pg.locator('.card[data-i="0"] .chip.ouro').bounding_box()
    pg.mouse.move(caixa['x'] + caixa['width'] / 2, caixa['y'] + caixa['height'] / 2)
    pg.mouse.down()
    novo = copy.deepcopy(estado)
    novo['contas'][0]['rel']['ouro'] += 1
    barra.atualizar(novo)
    pg.mouse.up()
    assert barra.comandos('selecionar') == [{'cmd': 'selecionar', 'i': 0}]


def test_atualizacao_sem_mudanca_nao_redesenha_nada(barra, estado):
    # o programa manda o retrato inteiro várias vezes por segundo; se nada mudou, a tela não mexe
    pg = barra.pg
    pg.evaluate("""() => { window.__mut = 0;
      new MutationObserver((l) => { window.__mut += l.length; }).observe(document.getElementById('barra'),
        { subtree: true, childList: true, attributes: true, characterData: true }); }""")
    barra.atualizar(copy.deepcopy(estado))
    pg.wait_for_timeout(50)
    assert pg.evaluate('window.__mut') == 0


def ordem_na_tela(pg):
    return pg.evaluate("[...document.querySelectorAll('#contas > .card')].map(c => Number(c.dataset.i))")


def test_cartoes_seguem_a_ordem_escolhida(barra, estado):
    novo = copy.deepcopy(estado)
    for c, pos in zip(novo['contas'], [2, 0, 3, 1]):
        c['ordem'] = pos
    barra.atualizar(novo)
    assert ordem_na_tela(barra.pg) == [1, 3, 0, 2]


def test_aba_selecionada_e_foco_acompanham_o_estado(barra, estado):
    novo = copy.deepcopy(estado)
    novo['sel'] = 2
    barra.atualizar(novo)
    sel = barra.pg.evaluate("[...document.querySelectorAll('#contas > .card.sel')].map(c => Number(c.dataset.i))")
    assert sel == [2]
    assert barra.pg.locator('.card[data-i="2"]').get_attribute('class').count('escondida') == 1  # aberta: false


def test_duplo_clique_na_aba_poe_foco_nela(barra):
    barra.pg.dblclick('.card[data-i="1"] .nome')
    assert {'cmd': 'foco', 'i': 1} in barra.comandos('foco')


def test_layouts(barra, estado):
    for nome in ('colunas', 'foco', 'grade'):
        barra.pg.click(f'[data-layout="{nome}"]')
    assert [c['nome'] for c in barra.comandos('layout')] == ['colunas', 'foco', 'grade']
    novo = copy.deepcopy(estado)
    novo['layout'] = 'colunas'
    barra.atualizar(novo)
    assert 'on' in barra.pg.get_attribute('[data-layout="colunas"]', 'class')
    assert 'on' not in barra.pg.get_attribute('[data-layout="grade"]', 'class')


def test_zoom(barra, estado):
    novo = copy.deepcopy(estado)
    novo['zoom'] = 90
    barra.atualizar(novo)
    assert barra.pg.inner_text('#zoom-v') == '90%'
    barra.pg.click('[data-zoom="10"]')
    barra.pg.click('[data-zoom="-10"]')
    assert [c['valor'] for c in barra.comandos('zoom')] == [100, 80]


def test_linha_de_status_da_conta_selecionada(barra, estado):
    novo = copy.deepcopy(estado)
    novo['sel'] = 0
    barra.atualizar(novo)
    txt = barra.pg.inner_text('#status')
    assert 'Miike' in txt and '29.817' in txt and 'recompra ✓' in txt and 'pedrofasi' in txt
    novo['sel'] = 1
    barra.atualizar(novo)
    assert 'faça login' in barra.pg.inner_text('#status')


def test_dica_da_aba_acompanha_o_estado(barra, estado):
    novo = copy.deepcopy(estado)
    novo['contas'][0]['aberta'] = False
    barra.atualizar(novo)
    assert 'escondida' in barra.pg.get_attribute('.card[data-i="0"] .corpo', 'title')



def test_memoria_na_linha_de_status(barra, estado):
    novo = copy.deepcopy(estado)
    novo['memoriaMB'] = 4300
    barra.atualizar(novo)
    assert '🧠 4,2 GB' in barra.pg.inner_text('#status')
    novo['memoriaMB'] = 9000
    barra.atualizar(novo)
    assert 'alerta' in barra.pg.locator('#status .pilula', has_text='🧠').get_attribute('class')


def test_tela_do_celular(barra, estado):
    barra.pg.click('#bt-config')
    barra.pg.click('[data-m="celular"]')
    assert 'nenhuma porta aberta' in barra.pg.inner_text('#cel-corpo')
    barra.pg.click('#cel-ligar')
    assert barra.comandos('celular') == [{'cmd': 'celular', 'acao': 'ligar', 'on': True}]
    novo = copy.deepcopy(estado)
    novo['celular'] = {'ligado': True, 'porta': 8787, 'lan': False, 'pin': '042137', 'pinAte': 4102444800000,
                       'tailscale': ['http://100.70.1.2:8787/'], 'rede': ['http://192.168.0.5:8787/'], 'aparelhos': [{'nome': 'Moto G', 'desde': '02/12/2026 10:00'}]}
    barra.atualizar(novo)
    txt = barra.pg.inner_text('#cel-corpo')
    assert '042137' in txt and '100.70.1.2' in txt and 'Moto G' in txt
    assert '192.168.0.5' not in txt  # rede local só aparece se liberada
    barra.pg.click('[data-cel="pin"]')
    barra.pg.click('[data-cel="revogar"]')
    barra.pg.fill('#cel-porta', '9000')
    barra.pg.click('[data-cel="porta"]')
    barra.pg.click('#cel-lan')
    acoes = [c['acao'] for c in barra.comandos('celular')]
    assert acoes == ['ligar', 'pin', 'revogar', 'porta', 'lan']
    assert barra.comandos('celular')[3]['valor'] == 9000
    novo['celular'].update(tailscale=[], lan=False)
    barra.atualizar(novo)
    assert 'Tailscale não encontrado' in barra.pg.inner_text('#cel-corpo')


def test_tela_avisa_onde_a_caixa_esta_para_o_recorte(barra):
    barra.pg.click('#bt-config')
    barra.pg.wait_for_timeout(150)
    l = barra.comandos('modalCaixa')
    assert l, 'a barra não mandou o retângulo da caixa'
    x, y, w, h = l[-1]['ordem']
    assert y >= 72 and w > 100 and h > 50
    caixa = barra.pg.eval_on_selector('#modal .caixa', 'c => c.getBoundingClientRect().toJSON()')
    assert abs(x - caixa['x']) <= 1 and abs(h - caixa['height']) <= 1
    barra.pg.click('[data-m="ordem"]')  # outra tela, outro tamanho
    barra.pg.wait_for_timeout(150)
    assert barra.comandos('modalCaixa')[-1]['ordem'] != [x, y, w, h]
    assert barra.pg.evaluate("getComputedStyle(document.querySelector('#modal')).backgroundColor") == 'rgba(0, 0, 0, 0)'


def test_tela_de_hunts(barra, estado):
    novo = copy.deepcopy(estado)
    h = lambda slug, nome, xp, ouro, ab, **k: {'slug': slug, 'nome': nome, 'nivel': 10, 'regiao': 'Kanto', 'xpH': xp, 'ouroH': ouro, 'abatesH': ab, 'medido': False, 'minutos': 0, 'shinies': 0, **k}
    novo['hunts'] = [{'i': c['i'], 'atual': 'a', 'ativo': 'Gengar', 'nivel': 50, 'objetivo': '', 'auto': False, 'tem': c['i'] == 0,
                      'atualInfo': h('a', 'Floresta', 100, 5, 50),
                      'top': {'xp': [h('b', 'Vulcão', 900, 10, 40, medido=True, minutos=12, segAbate=7.5, risco='alto', riscoFonte='medido', mortesH=2.5), h('a', 'Floresta', 100, 5, 50, segAbate=95, risco='baixo', riscoFonte='tipos')],
                              'ouro': [h('b', 'Vulcão', 900, 10, 40)], 'shiny': [h('a', 'Floresta', 100, 5, 50)]}} for c in novo['contas']]
    barra.atualizar(novo)
    barra.pg.click('#bt-hunt')
    txt = barra.pg.inner_text('#hu-corpo')
    assert 'Vulcão' in txt and 'medido 12 min' in txt and 'Floresta' in txt and 'Gengar' in txt
    assert '7,5 s' in txt and '1m35' in txt and 'alto' in txt and 'baixo' in txt
    assert '2,5 mortes/h' in barra.pg.get_attribute('#hu-corpo tr:nth-child(2) .pilula', 'title')
    assert barra.pg.is_disabled('#hu-auto')  # sem objetivo não liga o automático
    barra.pg.click('[data-hu-ir="b"]')
    barra.pg.select_option('#hu-obj', 'ouro')
    barra.pg.click('[data-hu-ver="shiny"]')
    assert barra.pg.locator('#hu-corpo tr.atual').count() == 1
    cmds = [c for c in barra.comandos() if c['cmd'].startswith('hunts')]
    assert {'cmd': 'huntsIr', 'i': 0, 'canal': 'b'} in cmds
    assert {'cmd': 'huntsObjetivo', 'i': 0, 'nome': 'ouro'} in cmds


def test_mercado_na_edicao_gratuita_mostra_o_pro(barra, estado):
    assert not barra.pg.is_visible('#bt-pro')  # na Pro o botão é o do Radar
    novo = copy.deepcopy(estado)
    novo['gratis'] = True
    barra.atualizar(novo)
    barra.pg.click('#bt-pro')
    txt = barra.pg.inner_text('#modal')
    assert 'ÓTIMO' in txt and 'SID Multideck Pro' in txt and 'Compra automática' in txt and '.mikedev' in txt
