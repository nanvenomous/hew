### hew - to shape raw material

hew orchestrates local AI coding agents using Ollama and Temporal to enable real agentic coding with open source tech

## Ollama from the worker container

`--ollama` should always be the URL that the Temporal worker can reach from its own network
namespace.

If Ollama is intentionally staying bound to host `localhost` on Linux, use the host-network
override for the worker instead:

```bash
task up
```

That starts the full stack with the worker on the host network, so it reaches both Temporal
and Ollama at `localhost` from inside the container. With that setup, the default
`--ollama http://localhost:11434` is correct for `hew build`.

If you want the base compose stack without the host Ollama override, use:

```bash
task up-compose
```

In that base compose mode, `localhost` inside the worker is not your host. Use a worker-visible
Ollama address instead, such as `http://host.docker.internal:11434`, and only if your host
Ollama is actually listening on an address Docker can reach.
