package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Ferhatmedtahar/pip/internal/app"
	"github.com/Ferhatmedtahar/pip/internal/docker"
	"github.com/Ferhatmedtahar/pip/internal/scene"
)

var version = "dev"

func main() {
	demo := flag.Bool("demo", false, "play a short story with fake containers, no docker needed")
	project := flag.String("project", "", "only watch one docker compose project")
	crew := flag.String("crew", "octopus", "who rides the ship: octopus, seal or pelican")
	nap := flag.Duration("nap", 3*time.Minute, "how long without activity before pip naps")
	showVersion := flag.Bool("version", false, "print the version")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "pipdock: a little octopus that keeps an eye on your docker containers\n\nusage: pipdock [flags]\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *showVersion {
		fmt.Println("pipdock", version)
		return
	}

	if !slices.Contains(scene.Crew, *crew) {
		fmt.Fprintf(os.Stderr, "pipdock: unknown crew %q, pick one of: %s\n", *crew, strings.Join(scene.Crew, ", "))
		os.Exit(2)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var src app.Source
	if *demo {
		src = docker.NewDemo()
	} else {
		c, err := docker.NewClient(*project)
		if err != nil {
			fmt.Fprintln(os.Stderr, "pipdock:", err)
			os.Exit(1)
		}
		src = c
	}

	m := app.New(ctx, src, app.Options{Demo: *demo, Project: *project, Crew: *crew, NapAfter: *nap})
	if _, err := tea.NewProgram(m).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "pipdock:", err)
		os.Exit(1)
	}
}
