package main

// Lives automáticas da conta principal: cada vaga (Twitch, Kick, Kick 2) fica num streamer oficial ao vivo.
// A decisão (vaga vazia, saiu do ar, preferido no ar) está em regras.Escolhedor; aqui só ligamos ao programa.

import (
	"fmt"
	"log"
	"time"

	"pokeidle-multi/regras"
)

type livesDoJogo = regras.Situacao

var preferidosPadrao = []string{"yoda", "biscoitao", "keenzy", "axt"}

var escolhedor = &regras.Escolhedor{Tolerancia: 60 * time.Second}

func preferidos() []string {
	if len(cfg.LivesPreferidos) > 0 {
		return cfg.LivesPreferidos
	}
	return preferidosPadrao
}

func autoLive(i int, r *relatorio) {
	if cfg.AutoLivesDesligado || !r.Conectado {
		return
	}
	escolhedor.Preferidos = preferidos()
	for _, plat := range plats {
		if !vagaLiberada(i, plat) {
			continue
		}
		x := r.Lives.Twitch
		if sitePlat(plat) == "kick" {
			x = r.Lives.Kick
		}
		var evitar []string
		for _, v := range plats {
			if v != plat && sitePlat(v) == sitePlat(plat) {
				evitar = append(evitar, canalDe(i, v))
			}
		}
		canal := canalDe(i, plat)
		novo, motivo := escolhedor.Decidir(fmt.Sprintf("%d/%s", i, plat), canal, evitar, x, time.Now())
		if novo == "" {
			continue
		}
		log.Printf("conta %d: %s %q → %s (%s)", i+1, nomePlat(plat), canal, novo, motivo)
		definirLive(i, plat, novo)
		switch motivo {
		case "saiu do ar":
			avisarBarra(cfg.Nomes[i] + ": " + canal + " saiu do ar na " + nomePlat(plat) + ". Troquei para " + novo + ".")
		case "preferido no ar":
			avisarBarra(cfg.Nomes[i] + ": " + novo + " entrou no ar na " + nomePlat(plat) + ". Troquei para ele.")
		}
	}
}
