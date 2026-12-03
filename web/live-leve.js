(() => {
  if (window.top !== window) return;
  const h = location.hostname;
  const twitch = /(^|\.)twitch\.tv$/.test(h), kick = /(^|\.)kick\.com$/.test(h);
  if (!twitch && !kick) return;
  // "sem vídeo" (Twitch): só o áudio, que não decodifica nem desenha imagem. Se os pontos pararem de
  // subir assim, o script de pontos marca 'pim-sv-off' e a live volta para 160p por 24 h.
  const SEM_VIDEO = /*SEM_VIDEO*/false;
  if (twitch) try {
    const off = Number(localStorage.getItem('pim-sv-off')) || 0;
    const audio = SEM_VIDEO && Date.now() - off > 24 * 3600000;
    localStorage.setItem('video-quality', JSON.stringify({ default: audio ? 'audio_only' : '160p30' }));
  } catch {}
  const css = document.createElement('style');
  css.textContent = twitch
    ? '[data-a-target="side-nav-bar"],[data-test-selector="side-nav"],.side-nav,.channel-root__info .tw-tower{display:none!important}'
    : '#sidebar-wrapper,[data-testid="sidebar"],aside nav{display:none!important}';
  const porCss = () => { const alvo = document.head || document.documentElement; if (alvo) alvo.appendChild(css); else setTimeout(porCss, 50); };
  porCss();
  const vezes = { qual: 0, tent: 0 };
  const passo = () => {
    // Kick: menor qualidade pelo menu do player
    if (kick && vezes.qual < 1) {
      const v = document.querySelector('video');
      if (v && v.readyState >= 2) {
        const menu = [...document.querySelectorAll('button[aria-label], button[title]')].find((b) => /qualidade|quality|configura|settings/i.test((b.getAttribute('aria-label') || '') + (b.title || '')));
        if (menu) {
          menu.click();
          setTimeout(() => {
            const opcoes = [...document.querySelectorAll('[role="menuitem"],[role="menuitemradio"],[role="option"],li,button')].filter((e) => /^\s*\d{3,4}p/.test(e.innerText || ''));
            opcoes.sort((a, z) => parseInt(a.innerText) - parseInt(z.innerText));
            if (opcoes[0]) { opcoes[0].click(); vezes.qual++; } else { menu.click(); vezes.qual = 3; }
          }, 600);
        }
      }
    }
    if (++vezes.tent < 20 && kick && vezes.qual < 1) setTimeout(passo, 3000);
  };
  setTimeout(passo, 4000);
})();