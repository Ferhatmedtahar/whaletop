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

	"github.com/Ferhatmedtahar/whaletop/internal/app"
	"github.com/Ferhatmedtahar/whaletop/internal/config"
	"github.com/Ferhatmedtahar/whaletop/internal/docker"
	"github.com/Ferhatmedtahar/whaletop/internal/scene"
)

var version = "dev"

var views = []string{"ship", "networks", "volumes", "images", "history"}

func main() {
	demo := flag.Bool("demo", false, "play a short story with fake containers, no docker needed")
	project := flag.String("project", "", "only watch one docker compose project")
	crew := flag.String("crew", "octopus", "who rides the ship: octopus, seal or whale")
	view := flag.String("view", "ship", "view to open first: ship, networks, volumes, images or history")
	nap := flag.Duration("nap", 3*time.Minute, "how long without activity before whaletop naps")
	notify := flag.Bool("notify", false, "show a desktop notification when a container crashes")
	showVersion := flag.Bool("version", false, "print the version")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "whaletop: a little sailor that keeps an eye on your docker containers\n\nusage: whaletop [flags]\n\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nsettings file: %s\n", config.Path())
	}
	flag.Parse()
	if *showVersion {
		fmt.Println("whaletop", version)
		return
	}

	cfg, err := config.Load(config.Path())
	if err != nil {
		fmt.Fprintln(os.Stderr, "whaletop:", err)
		os.Exit(2)
	}
	set := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { set[f.Name] = true })
	pick := func(flagVal *string, name, fromFile string) {
		if !set[name] && fromFile != "" {
			*flagVal = fromFile
		}
	}
	pick(crew, "crew", cfg.Crew)
	pick(view, "view", cfg.View)
	pick(project, "project", cfg.Project)
	if !set["nap"] && cfg.Nap > 0 {
		*nap = cfg.Nap
	}
	if !set["notify"] && cfg.Notify {
		*notify = true
	}

	if !slices.Contains(scene.Crew, *crew) {
		fmt.Fprintf(os.Stderr, "whaletop: unknown crew %q, pick one of: %s\n", *crew, strings.Join(scene.Crew, ", "))
		os.Exit(2)
	}
	start := slices.Index(views, *view)
	if start < 0 {
		fmt.Fprintf(os.Stderr, "whaletop: unknown view %q, pick one of: %s\n", *view, strings.Join(views, ", "))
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
			fmt.Fprintln(os.Stderr, "whaletop:", err)
			os.Exit(1)
		}
		src = c
	}

	m := app.New(ctx, src, app.Options{Demo: *demo, Project: *project, Crew: *crew, View: start, Notify: *notify, NapAfter: *nap})
	if _, err := tea.NewProgram(m).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "whaletop:", err)
		os.Exit(1)
	}
}
