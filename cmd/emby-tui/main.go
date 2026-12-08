package main

import (
	"log"

	"emby-tui-scrobbler/internal/config"
	"emby-tui-scrobbler/internal/emby"
	"emby-tui-scrobbler/internal/player"
	"emby-tui-scrobbler/internal/ui"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {

	cfg, err := config.Load("config.json")
	if err != nil {
		log.Fatal(err)
	}

	embyClient := emby.New(
		cfg.EmbyURL,
		cfg.EmbyAPIKey,
		cfg.UserID,
	)

	p := player.New(embyClient)

	model := ui.NewModel(embyClient, p)

	program := tea.NewProgram(model, tea.WithAltScreen())

	model.SetProgram(program)

	if err := program.Start(); err != nil {
		log.Fatal(err)
	}
}
