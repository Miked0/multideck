# Ícone original do PokeIdle Multi: emblema redondo roxo com aro dourado e 4 quadradinhos (as 4 contas).
from PIL import Image, ImageDraw, ImageFilter
S = 1024
def emblema(S):
    img = Image.new('RGBA', (S, S), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    m = int(S * 0.04)
    # sombra suave
    sombra = Image.new('RGBA', (S, S), (0, 0, 0, 0))
    ImageDraw.Draw(sombra).ellipse([m, m + S*0.02, S - m, S - m + S*0.02], fill=(0, 0, 0, 110))
    img.alpha_composite(sombra.filter(ImageFilter.GaussianBlur(S * 0.02)))
    # aro dourado
    d.ellipse([m, m, S - m, S - m], fill=(255, 196, 64, 255))
    # disco roxo em degradê radial (mais claro em cima)
    a = int(S * 0.095)
    disco = Image.new('RGBA', (S, S), (0, 0, 0, 0))
    dd = ImageDraw.Draw(disco)
    passos = 120
    for k in range(passos):
        t = k / (passos - 1)
        r = (S / 2 - a) * (1 - t * 0.98)
        cor = (int(70 + 80 * t), int(26 + 40 * t), int(110 + 110 * t), 255)
        cx, cy = S / 2, S / 2 - S * 0.06 * t
        dd.ellipse([cx - r, cy - r, cx + r, cy + r], fill=cor)
    mask = Image.new('L', (S, S), 0)
    ImageDraw.Draw(mask).ellipse([a, a, S - a, S - a], fill=255)
    img.paste(disco, (0, 0), mask)
    # 4 quadradinhos arredondados (as contas), um destacado
    lado = S * 0.19
    vao = S * 0.055
    tot = 2 * lado + vao
    x0, y0 = (S - tot) / 2, (S - tot) / 2
    cores = [(255, 214, 102, 255), (243, 230, 234, 255), (243, 230, 234, 255), (243, 230, 234, 255)]
    for i in range(4):
        x = x0 + (i % 2) * (lado + vao)
        y = y0 + (i // 2) * (lado + vao)
        d.rounded_rectangle([x, y, x + lado, y + lado], radius=lado * 0.24, fill=cores[i])
    # brilho no alto do disco
    brilho = Image.new('RGBA', (S, S), (0, 0, 0, 0))
    ImageDraw.Draw(brilho).ellipse([S*0.24, S*0.13, S*0.76, S*0.42], fill=(255, 255, 255, 46))
    brilho = brilho.filter(ImageFilter.GaussianBlur(S * 0.03))
    img.alpha_composite(Image.composite(brilho, Image.new('RGBA', (S, S)), mask))
    return img
grande = emblema(S)
grande.save('icone-1024.png')
tamanhos = [256, 128, 64, 48, 32, 24, 16]
grande.save('PokeIdleMulti.ico', sizes=[(t, t) for t in tamanhos])
for t in (256, 48, 32, 16):
    grande.resize((t, t), Image.LANCZOS).save(f'icone-{t}.png')
# prévia: os tamanhos lado a lado em fundo de barra de tarefas escura e clara
prev = Image.new('RGBA', (700, 300), (32, 32, 32, 255))
ImageDraw.Draw(prev).rectangle([0, 150, 700, 300], fill=(238, 238, 238, 255))
x = 20
for t in (256, 48, 32, 24, 16):
    im = grande.resize((t, t), Image.LANCZOS) if t != 256 else grande.resize((128, 128), Image.LANCZOS)
    for y0 in (10, 160):
        prev.alpha_composite(im, (x, y0 + (130 - im.size[1]) // 2))
    x += im.size[0] + 30
prev.save('previa.png')
print('ok')
