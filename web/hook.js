// SID Multideck — escuta do socket do jogo, compartilhada pelos outros scripts.
// Pega o WebSocket que o jogo abre para o próprio site e repassa as mensagens que interessam
// (welcome, estado, market, erro e as batalhas que trazem compra ou XP). Um Proxy mantém a classe original
// (prototype, instanceof) para quem vier depois, como a extensão oficial do jogo.
(() => {
  if (window.top !== window || window.__pimBus) return;
  const ouvintes = new Set();
  const QUERO = new Set(['welcome', 'estado', 'market', 'erro', 'batalha', 'economia', 'orbs']);
  const bus = {
    socket: null,
    on(fn) { ouvintes.add(fn); },
    send(obj) {
      if (bus.socket && bus.socket.readyState === 1) { bus.socket.send(JSON.stringify(obj)); return true; }
      return false;
    },
    conectado: () => !!bus.socket && bus.socket.readyState === 1,
  };
  Object.defineProperty(window, '__pimBus', { value: bus });

  const avisar = (m) => { for (const f of ouvintes) { try { f(m); } catch { } } };
  const Nativo = window.WebSocket;
  if (typeof Nativo !== 'function') return;
  window.WebSocket = new Proxy(Nativo, {
    construct(alvo, args, novo) {
      const ws = Reflect.construct(alvo, args, novo);
      try {
        if (new URL(String(args[0]), location.href).host === location.host) {
          bus.socket = ws;
          avisar({ t: '__novoSocket' });
          ws.addEventListener('message', (e) => {
            if (ws !== bus.socket || typeof e.data !== 'string') return;
            // a batalha chega o tempo todo: só interessam as que trazem compra, pokémon derrotado (XP)
            // ou o resultado de uma compra no Mercado (sorteio)
            const cab = /^\{"t":"([^"]*)"/.exec(e.data);
            if (cab && (!QUERO.has(cab[1]) || (cab[1] === 'batalha' && !/"k":"(compra|morte|mktSorteio|marketComprado)/.test(e.data)))) return;
            let m;
            try { m = JSON.parse(e.data); } catch { return; }
            avisar(m);
          });
        }
      } catch { }
      return ws;
    },
  });
})();
