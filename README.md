# whaletop

A little cargo ship that lives in a corner of your terminal and keeps an eye on your Docker containers, with a pixel sailor on deck.

Every running container is a shipping container on the ship. When something crashes, your sailor turns red and rushes over to it. When a new container starts, it drops onto the deck by parachute. When nothing happens for a while, your sailor falls asleep.

whaletop is open source under the MIT license: use it, change it and build on it however you like.

![whaletop's cargo ship: a container crashes, then the networks, volumes, images and history views, and the seal and whale](docs/demo.gif)

## What's on the ship

| On screen | In Docker |
| --- | --- |
| Shipping containers on deck | Your containers, one each |
| The light on top of a container | Its state: green running, amber restarting or unhealthy, red crashed, off when stopped |
| The stripe under a container | The color of its first network |
| Flags on the line between funnel and mast | Networks in use |
| Barrels on the back deck | Named volumes in use |
| The ship you're on | One docker compose project |
| Small ships on the horizon | Your other compose projects, with a red light if something crashed there |
| Your sailor | The mood of the whole ship |

## Five views

Press `1` to `5` (or click the names at the top) to switch views.

| View | What you see |
| --- | --- |
| `1` ship | The ship, your sailor and the container list for one compose project |
| `2` networks | Every container as a row and every network as a line, with a dot where they meet, plus each container's address and open ports. Pick one network on the left to see it as a box with arrows down to each container on it, its subnet, gateway and whether containers can find each other by name |
| `3` volumes | Each container, the path inside it, the volume or host folder behind it, and where that lives on your machine. Unused volumes are listed too |
| `4` images | Every image with its size, age and the containers that use it, with dangling images marked, and how much disk images, volumes and the build cache take |
| `5` history | What crashed, restarted, stopped, started or got pulled, newest first. Whaletop reads the last 24 hours back from Docker when it starts, so you see what happened while it wasn't running |

Press `l` on a container to follow its logs inside Whaletop. Errors show in red and warnings in amber. Scroll up to pause, press `f` to follow again, and `/` to keep only the lines that match.

Press `/` in any view to filter it: containers, networks, volumes, images, history or log lines. `enter` keeps the filter, `esc` clears it.

Open a container's details on the ship to see its base system (read from `/etc/os-release` inside it), platform, process ID, command, every network address, ports and mounts.

## The crew

Your sailor can be one of three. Pick one with `--crew`, or press `c` while Whaletop runs to swap.

![The octopus, the seal and the whale with the ship](docs/crew.png)

| Crew | Look |
| --- | --- |
| `octopus` (default) | Coral octopus in a sailor cap |
| `seal` | Grey seal lounging on the deck |
| `whale` | Slate-blue humpback that swims beside the ship and blows a spout |

Whoever is on board has the same moods:

- **Calm**: everything is running.
- **Worried** (turns red): a container exited with an error. Your sailor rushes over to it and stays there until it's back. The octopus squirts ink too, and the whale swims under it.
- **Busy** (turns orange): something is restarting or unhealthy.
- **Happy**: a container started, an image was pulled, or you clicked your sailor.
- **Asleep** (turns purple): no Docker activity for a few minutes.

## Install

whaletop is a single Go binary with no other dependencies.

**With Go** (1.26 or newer):

```sh
go install github.com/Ferhatmedtahar/whaletop/cmd/whaletop@latest
```

The binary lands in `$(go env GOPATH)/bin`, so make sure that folder is on your `PATH`.

**Prebuilt binaries and Linux packages**: download them from the [Releases](https://github.com/Ferhatmedtahar/whaletop/releases) page. There are archives for Linux, macOS and Windows on amd64 and arm64, plus `.deb`, `.rpm` and `.apk` packages:

```sh
sudo dpkg -i whaletop_*_linux_amd64.deb   # Debian, Ubuntu
sudo rpm -i whaletop_*_linux_amd64.rpm    # Fedora, RHEL
```

**From source**:

```sh
git clone https://github.com/Ferhatmedtahar/whaletop
cd whaletop
go build -o whaletop ./cmd/whaletop
```

## Compose projects

Each docker compose project gets its own ship. Containers that aren't part of a compose project sail together on a ship called `other`.

- The tabs at the top list your projects. A green dot means something is running, a red dot means something crashed.
- Press `tab` (or `[` and `]`) to sail to the next ship, or click a tab or a ship on the horizon.
- When a container crashes on another ship, you still get a message at the bottom and that ship's light turns red.
- `U`, `D` and `R` run `docker compose up -d`, `down` and `restart` for the whole project. Each one asks `y / n` first. `down` removes the project's containers and networks but keeps its volumes.

Whaletop remembers a project after you take it down, so you can bring it back with `U` without leaving Whaletop. It finds the compose file from the labels Compose puts on every container, so it works from any folder.

## Use it

```sh
whaletop                       # watch every container
whaletop --project shopfront   # only one docker compose project
whaletop --demo                # a short story with fake containers, no Docker needed
whaletop --crew seal           # the seal rides the ship
whaletop --nap 10m             # stay awake longer before napping
```

Whaletop is happiest in its own small pane next to your work:

```sh
# tmux: a side pane 80 columns wide
tmux split-window -h -l 80 whaletop

# zellij
zellij run --floating -- whaletop
```

Whaletop needs a terminal at least 80 columns wide and 31 rows tall. In a smaller one it shows your current size next to the size it needs, and comes back as soon as you make the window bigger.

### Keys and mouse

| Key | What it does |
| --- | --- |
| `1` to `5` | Ship, networks, volumes, images, history |
| `↑` `↓` or `j` `k` | Pick a container, network, volume or image |
| `tab` `[` `]` | Switch to another compose project |
| `enter` | Open details for the picked container |
| `r` | Restart (or start, if it's stopped) |
| `s` | Stop or start |
| `l` | Follow the logs inside Whaletop (`↑` `↓` scroll, `f` follow, `esc` back) |
| `/` | Search and filter the view you're on |
| `x` | Open a shell inside the container |
| `del` | Remove the picked container, network, volume or image |
| `P` | Prune: stopped containers, unused networks, unused volumes or dangling images, for the view you're on |
| `U` | `docker compose up -d` for this project |
| `D` | `docker compose down` for this project |
| `R` | `docker compose restart` for this project |
| `c` | Swap the crew: octopus, seal, whale |
| `esc` | Close details |
| `q` | Quit |

With the mouse you can hover over a container, flag, barrel or your sailor to see what it is, click a container to open its details, and click your sailor to say hi.

Every action that changes something asks `y / n` first: restart, stop, start, remove, prune and the three project actions. Whaletop won't offer to remove a network, volume or image that a container still uses, and it never deletes a folder from your machine. Removing or pruning volumes deletes their data for good, so that question is shown in red.

## Settings

Whaletop reads an optional settings file at `~/.config/whaletop/config.toml` on Linux, or `~/Library/Application Support/whaletop/config.toml` on macOS. `whaletop -h` prints the exact path. Flags win over the file.

```toml
crew = "whale"        # octopus, seal or whale
view = "networks"     # ship, networks, volumes, images or history
nap = "10m"           # how long before your sailor naps
notify = true         # desktop notification when a container crashes
project = "shopfront" # only watch one compose project
```

Notifications are off unless you turn them on with `notify = true` or `--notify`. They use `notify-send` on Linux and macOS's own notifications, and arrive at most once a minute per container.

## Requirements

- A terminal with 24-bit color. Most modern ones have it: iTerm2, WezTerm, kitty, Alacritty, Ghostty, Windows Terminal, GNOME Terminal and Konsole.
- Access to the Docker Engine or Podman. Whaletop checks `DOCKER_HOST` and `CONTAINER_HOST` first, then `/var/run/docker.sock`, Docker Desktop's `~/.docker/run/docker.sock`, rootless Docker, Colima and Podman's sockets.
- The `docker` CLI with the Compose plugin, or `podman` with a compose provider, only for the shell key and the project actions.
- `notify-send` on Linux, only if you turn on notifications.

If Whaletop says it can't reach Docker, check that `docker ps` works for your user.

### Podman

Turn on Podman's API socket once, then run whaletop as usual:

```sh
systemctl --user enable --now podman.socket
whaletop
```

On macOS, `podman machine start` is enough. Compose actions need `podman compose` to work on your machine, which uses `docker-compose` or `podman-compose` under the hood.

## How it works

- **No Docker SDK.** Whaletop talks to the Docker Engine API directly over the socket with Go's `net/http`. It lists containers, images, volumes and networks, reads stats and recent logs, and listens to the `/events` stream so it reacts the moment something starts, dies or restarts.
- **Pixels from text.** The scene is drawn into a small pixel buffer. Each terminal cell shows two pixels stacked on top of each other with the `▀` character: the top pixel is the text color and the bottom one is the background color.
- **Bubble Tea** runs the screen at 15 frames a second and handles keys and mouse.
- **Compose without parsing YAML.** Projects are grouped by the `com.docker.compose.project` label. The working folder and compose files come from the other Compose labels and are handed to `docker compose -p <project>`.
- **Base system.** Whaletop reads `/etc/os-release` from the container through the Engine API's archive endpoint, the same way `docker cp` does. When that file isn't there it guesses from the image tag, such as `-alpine`.
- **Crashes vs. stops.** A container that exits with code 0 or 143, or that you stopped yourself, counts as stopped. Any other exit code counts as a crash, shown with a short meaning, like `137: killed, often out of memory` or `139: segfault`. When Docker reports that the container really ran out of memory, whaletop says so.

```
cmd/whaletop        the command and its flags
cmd/web         the same demo compiled to WebAssembly for the website
internal/config    the optional settings file
internal/docker    Engine API client and the demo source
internal/scene     the ship, the octopus and their animations
internal/pixel     pixel buffer and half-block drawing
internal/grid      terminal cells and ANSI output
internal/app       the Bubble Tea model, layout and input
site               the project website (Astro)
```

## Development

```sh
make demo    # run with fake containers
make test    # vet and tests
make build   # build ./whaletop
```

To look at frames without a terminal, the app tests can write rendered screens to a folder:

```sh
WHALETOP_SNAPSHOT=/tmp/whaletop go test ./internal/app -run TestSnapshots
```

The website lives in `site`. Its live demo is Whaletop itself compiled to WebAssembly, and its mood pictures and favicon are drawn from the real sprites:

```sh
make web     # rebuild site/public/whaletop.wasm and wasm_exec.js
make art     # redraw the mood pictures and favicon
```

Then run the site:

```sh
cd site
pnpm install
pnpm dev
```

Releases are built by GoReleaser when a tag like `v0.1.0` is pushed.

## Ideas for later

- A Homebrew tap
- Show Compose health checks on the containers
- Live CPU and memory graphs over time
- Custom colors and a light theme

## Contributing

Ideas, bug reports and pull requests are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md) to get started, and [SECURITY.md](SECURITY.md) to report a security problem privately.

## License

MIT
