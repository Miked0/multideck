package main

// Edição gratuita (MultiDeck): sem o Radar de Mercado. As funções abaixo ficam vazias; o Radar é de
// outra edição e não faz parte deste código.

import (
	"github.com/jchv/go-webview2/pkg/edge"

	"pokeidle-multi/remoto"
)

func radarScripts(*edge.Chromium)            {}
func radarPaginaBarra(html string) string    { return html }
func radarEstado() map[string]any            { return nil }
func radarCelularEstado() map[string]any     { return nil }
func radarDoCelular(remoto.Comando)          {}
func radarSincronizar(*conta)                {}
func radarMensagem(int, string, string) bool { return false }
func radarComando(comandoBarra) bool         { return false }
func iniciarAvisos()                         {}
func mensagemDosAvisos(string)               {}
