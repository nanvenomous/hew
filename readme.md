### hew - to shape raw material

hew orchestrates local AI coding agents using Ollama and Temporal to enable real agentic coding with open source tech. Instead of relying on cloud models or proprietary tooling, hew lets you run the full loop — plan, build, validate — entirely on your own hardware.

## Installation

**1. Clone and build**

```bash
git clone https://github.com/nanvenomous/hew
cd hew
task
```

`task` builds the binary and installs it to `/usr/local/bin`.

**2. Start infrastructure**

```bash
task up
```

Starts Temporal and Postgres via Docker Compose.

**3. Run the worker**

```bash
hew worker
```

Starts the Temporal worker on the host. Because the worker runs on the host, it can reach Ollama at `localhost:11434` directly.

## Usage

**Plan** — describe what you want to build and hew generates a markdown plan, stored in the database.

```bash
# interactive: collaborate with the agent to refine the plan
hew plan

# quick: generate and save from a one-liner
hew plan -m "add user authentication with JWT"

# import an existing markdown file as a plan
hew plan import plan.md
```

**Build** — execute a plan as a Temporal workflow.

```bash
hew build <plan-id>
```

The workflow runs the agent loop against your workspace, applying changes step by step. Progress is visible in the Temporal UI (default: `http://localhost:8233`).

**Plans** — list saved plans.

```bash
hew plans
```

**Status** — check the status of a build.

```bash
hew status <build-id>
```

## Configuration

hew stores user config at `~/.config/hew/config.yaml`. The file is created automatically with defaults on first run.

```yaml
temporal: localhost:7233
provider: ollama
ollama: http://localhost:11434
model: gemma4:26b
db: postgres://hew:hew@localhost:5432/hew?sslmode=disable
ollama_token: ""
max_tokens: 4096
```

Print the active configuration (resolved from file + any flag overrides):

```bash
hew config
```

Every config key has a corresponding CLI flag (`--temporal`, `--provider`, `--ollama`, `--model`, `--db`, `--ollama-token`, `--max-tokens`) that takes precedence over the file for that invocation.

## LLM address

`--ollama` should always be the URL that the Temporal worker can reach from its own network context. With `task up` the worker runs on the host, so the default `http://localhost:11434` is correct for Ollama. If you point `hew` at an OpenAI-compatible server such as `vllm`, set `--provider openai` and use that server's base URL instead.
