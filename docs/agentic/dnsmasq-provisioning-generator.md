# dnsmasq DNS-first provisioning generator

- **Date:** 2026-09-30
- **Status:** spec — not implemented
- **Evidence:** `containers/dnsmasq/`, `templates/build.mk`, `templates/definitions.mk`, `README.md`
- **Related epic:** [`/home/rschmied/Projects/simple/docs/agentic/container-service-provisioning-generators.md`](../../simple/docs/agentic/container-service-provisioning-generators.md)
- **Base:** `service-provisioner-packaging`

Implement the first real schema-to-container integration for dnsmasq. This child milestone is DNS-only: CML renders a bounded `schema.json`/`provision.json` pair, the image receives `/provision.json`, `service-provisioner` generates dnsmasq configuration, validates it with `dnsmasq --test`, and starts the daemon. DHCPv4 is a follow-up child milestone.

## Worker brief

In `cml-docker-containers`, add a tracked DNS-first dnsmasq schema, default provisioning document, node-definition mount, startup generator/validation hook, and focused tests. The schema must cover interfaces, local domain/safety/cache settings, upstream resolvers including split DNS, and local host records while excluding DHCP/PXE/TFTP and advanced raw directives. Build the image and generated node/image-definition YAML with the repository Make targets, install/copy those artifacts into the existing CML test VM using the verified project procedure, and only then perform the real integration test: CML Form edit/save/reload plus container-start rendering and daemon behavior. Never start a VM from this work; if the CML VM import/install command is not already documented or available, record it as a discovery task rather than inventing a command.

## Background and verified repository reality

The current `containers/dnsmasq/node-definition` is a generated-template source, not the final YAML. Its provisioning section currently exposes editable raw files:

- `config.json` mounts `cfg/boot.sh`, `cfg/dnsmasq.conf`, and `cfg/hosts`;
- editable `hosts` is mounted at `/etc/banner_add_hosts`;
- editable giant `dnsmasq.conf` is mounted at `/etc/dnsmasq.conf`;
- editable `boot.sh` is run as the CML day-0 command and currently only prints `READY`.

`containers/dnsmasq/Dockerfile` currently copies a static base `/etc/dnsmasq.conf` and directly runs dnsmasq with logging flags. The packaging foundation now adds a static `service-provisioner` binary through an opt-in BuildKit context in `containers/dnsmasq/vars.mk`; the runtime image contains the binary but does not yet invoke it.

The provisioner currently has a dnsmasq renderer at `tools/service-provisioner/internal/render/dnsmasq/dnsmasq.go`. It already renders interfaces, `domain-needed`, `bogus-priv`, `expand-hosts`, `domain`, `cache-size`, upstream `server` rules, and `host-record` lines. The child implementation must reconcile its exact input/output contract with the schema rather than silently widening the schema around current prototype code.

The per-container build symlink uses `templates/build.mk`. `templates/definitions.mk` extracts the built image tarball manifest, renders `templates/image-definition.tmpl`, and renders the container's `node-definition` into:

```text
BUILD/debian/<PKG>/var/lib/libvirt/images/
  virl-base-images/<name>-<tag>/<name>-<tag>.tar.gz
  node-definitions/<name>.yaml
```

`README.md` confirms that these generated files mirror the CML server image layout and that modules should be built before packaging/ISO generation. It does not document the exact procedure for installing an individual generated image tarball and node-definition YAML into the existing CML test VM. That command/path must be discovered from the VM/CML environment or existing local automation; do not fabricate it.

There is no top-level `progress.md` convention in this repository. Progress is tracked in the parent `simple` repository, so this child spec does not create one here. The parent epic remains the authoritative cross-repository progress entry.

## Goals

- Replace the schema-managed node definition's editable giant raw dnsmasq configuration with structured DNS provisioning.
- Make valid CML form data and image-side startup behavior use the same versioned contract.
- Generate deterministic, safely escaped dnsmasq configuration from `/provision.json`.
- Fail closed before serving DNS when input or generated configuration is invalid.
- Produce and exercise both required CML artifacts: the container image tarball and generated node/image-definition YAML.
- Establish an evidence-backed procedure for installing those artifacts into the existing CML test VM and testing the real CML/container seam.

## Non-goals

- DHCPv4 pools, reservations, DHCP options, leases, or DHCP smoke tests; these are a separate follow-up milestone.
- PXE, BOOTP, TFTP, DHCPv6, SLAAC, router advertisements, or lease scripts.
- DNSSEC, DBus/UBus, ipsets/nftsets, vendor/user-class/tag policy, SRV/MX/TXT/PTR records, arbitrary `conf-file` inclusion, or arbitrary raw dnsmasq directives.
- Changing the generic dynamic-schema-form package unless a concrete generic gap is proven by this schema.
- Preserving an editable advanced raw `dnsmasq.conf` overlay in the schema-managed node definition.
- Starting a VM or modifying VM lifecycle state.
- Inventing or documenting an unverified CML import/install command.

## Locked decisions

| # | Decision | Rationale |
|---|---|---|
| 1 | DNS-first only; DHCPv4 is a later child spec. | DNS validates the schema/mount/generator/startup seam without topology-dependent DHCP behavior. |
| 2 | The schema-managed node definition entirely replaces the current editable giant `dnsmasq.conf`. | A raw overlay creates ordering, duplicate-directive, escaping, and authority conflicts with generated output. |
| 3 | `provisioningVersion` is required and equals `1`. | The node-definition contract evolves independently of UI/image versions. |
| 4 | Generation runs inside the dnsmasq image at startup, then `dnsmasq --test` runs before daemon start. | Validation uses the exact daemon installed in the image and prevents serving invalid generated configuration. |
| 5 | Invalid provisioning exits non-zero; no fallback to the baked raw configuration is used. | A silent fallback would hide a saved CML configuration error and violate the form/runtime contract. |
| 6 | The CML UI consumes immutable `schema.json` plus editable `provision.json`; it does not receive dnsmasq-specific frontend code. | Service semantics belong to this repository; `simple` remains generic. |
| 7 | CML artifact installation is tested only after image and generated YAML artifacts are built. | The meaningful acceptance target is the real CML/container boundary, not a package-only mock. |
| 8 | Evaluate `github.com/santhosh-tekuri/jsonschema/v6` in a small implementation spike before adoption; do not reuse `simple`'s old `github.com/xeipuuv/gojsonschema` pseudo-version. | The provisioner must validate the same modern schema contract as CML without inheriting an older-draft dependency. |
| 9 | The canonical schema is the regular file `containers/dnsmasq/schema.json`; `tools/service-provisioner/internal/schema/dnsmasq.json` is a regular generated embed copy, kept byte-identical by `make schema-sync` / `make schema-check`. The provisioner embeds the copy, exposes `validate`, and makes `generate` validate first. | The container-owned schema is the CML/runtime contract; deterministic synchronization satisfies Go's regular-file `go:embed` requirement without reversing ownership. |

## Schema validator decision and spike

`simple` currently uses `github.com/xeipuuv/gojsonschema` at pseudo-version `v1.2.1-0.20201027075954-b076d39a02e5` in its Fabric Go code. Do not reuse that dependency here: it is old and targets older JSON Schema drafts than the modern CML contract requires.

Before adding a runtime dependency, perform a small health/adoption and compatibility spike for:

```text
github.com/santhosh-tekuri/jsonschema/v6
```

The spike must establish:

- the exact pinned module version selected after checking maintenance, adoption, license, and API suitability;
- Draft 2020-12 compilation of the canonical `containers/dnsmasq/schema.json`;
- loading/embedding behavior suitable for the static `service-provisioner` binary;
- representative valid and invalid fixture results, including useful paths/messages;
- equivalent representative outcomes from CML's `@cfworker/json-schema` validator;
- any supported-subset or error-shape difference, documented before adoption.

Do not maintain a separate Go-authored schema contract. Go structs remain renderer input after JSON Schema validation. The container-owned canonical schema is copied to the regular Go embed path with `make schema-sync`; `make schema-check` and tests reject symlinks or byte drift. The canonical schema is shared by the generated CML node definition and runtime provisioner.

The provisioner interface is:

```text
service-provisioner validate --service dnsmasq --input /provision.json
service-provisioner generate --service dnsmasq --input /provision.json --output-dir /etc/dnsmasq/generated
```

`generate` must invoke the same schema validation path before service-specific semantic validation and rendering. Invalid schema/version input must fail before any generated service configuration is written.

## Open decisions / discovery tasks

1. **CML test VM artifact installation procedure — blocking for real integration acceptance.** Identify the existing supported command/API/path for installing an individual generated image tarball, image-definition YAML, and node-definition YAML into the running test VM. Search existing VM scripts, CML host documentation, and test helpers first. Record the verified command and expected target paths in this spec before executing it. If unavailable, mark the CML integration acceptance criterion blocked; do not guess.
2. **Runtime DNS bind/listen policy.** Confirm whether the form should require at least one interface and whether `127.0.0.1` is implicitly retained by dnsmasq. The current renderer requires a non-empty configured interface list; verify this against the intended CML topology before finalizing the schema description.
3. **Local record representation.** The proposed schema uses one record with `names[]` and `addresses[]`, mapping to one `host-record` line. Confirm that the UI should instead use one name/address record per row if nested array density makes the grouped representation unclear. The generator must preserve the selected representation and reject empty names/addresses.

## DNS-first schema contract

The schema lives with the container as `containers/dnsmasq/schema.json`; the default editable document is `containers/dnsmasq/provision.json`. Both use JSON Schema compatible with the existing CML dynamic form.

Top-level shape:

```json
{
  "provisioningVersion": 1,
  "interfaces": ["eth1"],
  "dns": {
    "domain": "lab.example",
    "expandHosts": true,
    "domainNeeded": true,
    "bogusPrivate": true,
    "cacheSize": 150,
    "upstreams": [
      { "address": "1.1.1.1" },
      { "address": "192.0.2.53", "domain": "corp.example" }
    ],
    "localRecords": [
      {
        "names": ["router.lab.example", "router"],
        "addresses": ["192.0.2.1"]
      }
    ]
  }
}
```

Schema requirements:

- root `type: object`, `additionalProperties: false`;
- `provisioningVersion`: integer `const: 1`, required;
- `interfaces`: required non-empty array of non-empty interface-name strings, unique items;
- `dns`: required object, `additionalProperties: false`;
- `domain`: optional DNS domain string; reject whitespace, slash, and line breaks through schema pattern and generator validation;
- `expandHosts`, `domainNeeded`, `bogusPrivate`: optional booleans with defaults matching the safe DNS-first fixture;
- `cacheSize`: optional integer, minimum `0`, with a bounded maximum appropriate to dnsmasq; confirm the chosen maximum against daemon behavior before implementation;
- `upstreams`: array of objects with required `address` and optional `domain`, no unknown fields; addresses are IP literals, not arbitrary shell/config text; domain-qualified upstreams represent dnsmasq split DNS;
- `localRecords`: array of objects with required non-empty `names` and `addresses` arrays, unique items where semantically appropriate, and no unknown fields; names are DNS names without commas, spaces, slash, or line breaks; addresses are IP literals;
- defaults must produce a minimal valid DNS-only service and must not enable DHCP or TFTP;
- UI labels/descriptions must explain that `upstreams[].domain` routes matching DNS queries to that upstream and that local records are authoritative local answers;
- schema must not expose a free-form `dnsmasq.conf`, option string, include path, command, script, or template field.

Generator semantic checks remain authoritative in addition to schema validation: valid IP parsing with `netip`, safe delimiters/newlines, non-empty interfaces/record arrays, and deterministic ordering. Unknown typed properties must fail via strict decoding.

## Generator, image, and startup design

### Generated paths

Use a service-owned generated directory, for example:

```text
/etc/dnsmasq/generated/dnsmasq.conf
```

The startup script should invoke:

```text
service-provisioner generate \
  --service dnsmasq \
  --input /provision.json \
  --output-dir /etc/dnsmasq/generated

dnsmasq --test --conf-file=/etc/dnsmasq/generated/dnsmasq.conf
exec dnsmasq --no-daemon \
  --conf-file=/etc/dnsmasq/generated/dnsmasq.conf \
  --log-queries --log-dhcp --log-facility=-
```

DNS-first should not include `--log-dhcp` once DHCP is absent unless the installed daemon accepts it harmlessly; verify and choose the least surprising runtime flags.

The image must no longer rely on the old baked/editable raw configuration for the schema-managed path. The Dockerfile should retain only a minimal fallback/build-time file if the daemon packaging requires one, but startup must always generate and validate from `/provision.json`.

### Node-definition contract

Replace the current editable `dnsmasq.conf` and `hosts` provisioning files with:

- non-editable `schema.json` containing the schema above;
- editable `provision.json` containing the minimal valid fixture;
- non-editable `config.json` mounting `cfg/provision.json` to `/provision.json`;
- editable `boot.sh` only if the CML runtime still requires it for `READY` signaling; it must not be the source of service configuration;
- no editable raw dnsmasq configuration file in the schema-managed definition.

The exact CML `config.json` mount syntax must follow the existing node-definition conventions and be verified after rendering the generated YAML. Preserve only mounts needed by the new startup/runtime path.

`templates/definitions.mk` will continue to render the node-definition template and image-definition YAML. The child must not hand-edit generated files under `BUILD/`; build outputs are disposable artifacts.

### Failure behavior

- malformed JSON, missing/unknown provisioning version, schema-invalid values, unknown typed fields, or generator semantic failures: log a clear error and exit non-zero;
- generated config rejected by `dnsmasq --test`: log the daemon error and exit non-zero;
- no dnsmasq process listens after either failure;
- valid input: generated config exists with deterministic content, syntax check passes, and foreground dnsmasq starts.

## Ordered implementation tasks

### 1. Resolve child-spec discovery items — dependencies: none

- Verify the exact CML test VM artifact install procedure and record commands/paths.
- Confirm interface/listen and local-record representation decisions.
- Inspect current node-definition generation output and image tarball naming for the active version.
- Definition of done: open decisions are locked or explicitly marked as acceptance blockers; no invented VM command remains.

### 2. Finalize schema and default fixture — dependency: task 1; validator spike may run in parallel

- Add `containers/dnsmasq/schema.json` and `containers/dnsmasq/provision.json`.
- Validate defaults with the current CML form/schema tooling if available and with the provisioner validator spike.
- Add schema-focused fixtures for valid minimal/DNS records/split DNS and invalid version/address/name/unknown-property cases.
- Definition of done: schema is bounded, form-friendly, and its default document is a valid DNS-only service.

### 3. Adopt and integrate schema validation — dependency: task 2 and validator spike

- Pin the selected `github.com/santhosh-tekuri/jsonschema/v6` version only after the health/adoption check passes.
- Embed or load the exact canonical `containers/dnsmasq/schema.json` in `service-provisioner`; do not copy or re-author it in Go.
- Add `service-provisioner validate --service dnsmasq --input /provision.json`.
- Make `generate` invoke `validate` internally before semantic checks, output generation, or file writes.
- Compare representative valid/invalid outcomes against CML `@cfworker/json-schema`; document any supported-subset or diagnostic difference in this child spec.
- Definition of done: runtime validation, CML validation, and fixture evidence agree for the selected representative cases; malformed/unknown/version-invalid input fails before generated configuration is written.

### 4. Complete dnsmasq renderer — dependency: tasks 2–3

- Align Go structs and renderer output exactly with schema names/defaults.
- Add deterministic golden tests for interfaces, flags, upstreams, split DNS, and local records.
- Add semantic negative tests for every generator rejection path.
- Keep generated output free of user-controlled directive names or unescaped line breaks.
- Definition of done: `go test`, `go vet`, `golangci-lint`, and renderer tests pass.

### 5. Add startup integration — dependency: task 4

- Add `containers/dnsmasq/start.sh` with strict error handling.
- Update Dockerfile to copy/start the script and ensure the provisioner is present.
- Run generation and `dnsmasq --test` before `exec`.
- Ensure old raw config is not silently used by schema-managed startup.
- Definition of done: valid fixture starts; invalid fixture exits before dnsmasq serves.

### 6. Replace node-definition files — dependency: task 5

- Replace the current editable raw configuration files with schema/provision files and the `/provision.json` mount.
- Render image and node-definition YAML through `make -C containers/dnsmasq docker BUILD_NETWORK=host` (or the verified equivalent).
- Inspect generated YAML and tarball manifest; do not modify generated BUILD output by hand.
- Definition of done: generated artifacts contain the expected image/node IDs, digest, mount, schema, and provision document.

### 7. Test the image locally — dependency: tasks 5–6

- Run a container with a mounted representative provision document.
- Assert generation, generated-file content, `dnsmasq --test`, and no Go runtime in the final image.
- Exercise malformed/unknown-version input and assert no daemon process remains.
- Exercise a valid local DNS record using `dig` where the test network/interface setup permits; otherwise retain syntax/content evidence and record the environment limitation.
- Definition of done: image-level evidence is captured before CML installation.

### 8. Install artifacts into CML test VM — dependency: task 1 and task 7

- Use only the verified project/CML procedure discovered in task 1 to copy/install the image tarball and generated YAML files into the existing test VM.
- Never start a VM as part of this task.
- Record artifact paths, target paths, image/node-definition identifiers, and cleanup/rollback instructions.
- Definition of done: CML server recognizes the node/image definition, or this task is explicitly blocked with command/environment evidence.

### 9. Real CML/container seam acceptance — dependency: task 8

- Create a dnsmasq node from the installed node definition in the CML test lab.
- Open Config and confirm CML renders the immutable schema/editable provision pair as a form; verify Raw JSON remains available.
- Change a local record/upstream, save, reload, and confirm persisted `provision.json` matches the edited form.
- Start/restart the node and inspect container logs/generated config to prove image-side generation consumed the saved document.
- Verify valid daemon startup and DNS response where topology permits.
- Test invalid Raw JSON/schema-invalid values: CML blocks save where generic validation catches them; image startup rejects any remaining semantic/daemon-invalid document.
- Definition of done: form save/reload and runtime materialization are both observed in the actual CML environment.

### 10. Update evidence and parent progress — dependency: task 9

- Link this child spec and evidence from the parent epic in `simple` if needed.
- Do not create a second progress convention in this repository; update the parent `simple/progress.md` only through the parent workflow.
- Record blocked VM procedures or environment limitations explicitly.

## Test plan

### Static/schema/provisioner tests

From `cml-docker-containers`:

```bash
golangci-lint fmt --diff ./tools/service-provisioner/...
golangci-lint run --max-same-issues=0 ./tools/service-provisioner/...
cd tools/service-provisioner && go test ./...
cd tools/service-provisioner && go vet ./...
make format-check
make lint
make test
```

Add tests for schema/default parsing, validator compilation/loading, and renderer output. Use golden output for deterministic config and explicit rejection tests for unknown fields/version, invalid IPs, empty interfaces/records, and delimiter injection. Compare a representative valid fixture and representative invalid fixtures through both the Go validator and CML's `@cfworker/json-schema`; record any diagnostic or supported-subset difference in this spec.

### Image/build tests

```bash
make -C containers/dnsmasq docker BUILD_NETWORK=host
```

Inspect generated outputs under:

```text
BUILD/debian/<PKG>/var/lib/libvirt/images/virl-base-images/
BUILD/debian/<PKG>/var/lib/libvirt/images/node-definitions/
```

Run a final-image test that mounts representative `/provision.json`, invokes startup/generation, runs `dnsmasq --test`, checks generated content, and asserts `/usr/local/go/bin/go` is absent. Add an invalid-input test that asserts startup exits before dnsmasq serves.

### CML integration tests

The exact artifact installation command is intentionally not stated until discovered and verified. Once known, record and run it against the existing CML test VM. Do not start a VM from this repository worker. Evidence must include:

- installed node-definition and image-definition IDs/paths;
- CML Form rendering of `schema.json`;
- saved/reloaded `provision.json`;
- container log showing generation and daemon syntax validation;
- generated dnsmasq configuration and DNS query result where topology allows.

## Acceptance criteria

- [ ] `containers/dnsmasq/schema.json` is the regular canonical file defining a bounded DNS-only contract with required integer version, interfaces, safety/cache settings, IPv4/IPv6 upstream/split DNS, and local records; the regular embed copy is byte-identical and verified by `make schema-check`; no DHCP/PXE/TFTP/raw config fields.
- [ ] A health/adoption spike selects and pins a maintained `github.com/santhosh-tekuri/jsonschema/v6` version; `simple`'s old `github.com/xeipuuv/gojsonschema` pseudo-version is not reused.
- [ ] The provisioner compiles/embeds or loads the canonical `containers/dnsmasq/schema.json` as Draft 2020-12 and exposes `validate --service dnsmasq`.
- [ ] `generate --service dnsmasq` invokes the same schema validation first; invalid schema/version input writes no generated configuration.
- [ ] Representative valid/invalid fixtures produce agreed outcomes in the Go validator and CML `@cfworker/json-schema`; any supported-subset or diagnostic difference is documented here.
- [ ] `containers/dnsmasq/provision.json` is a minimal valid default document that CML can render and the image can consume.
- [ ] The schema-managed node definition entirely replaces editable giant `dnsmasq.conf`/`hosts` with immutable schema, editable provision data, and a `/provision.json` mount.
- [ ] `service-provisioner` renders deterministic dnsmasq configuration matching the schema and rejects malformed/unknown/version-invalid/semantically unsafe input.
- [ ] Startup generates configuration, runs `dnsmasq --test`, and starts dnsmasq only after successful validation; failures exit non-zero before serving.
- [ ] Image build produces a tarball and generated node-definition/image-definition YAML through existing Make/definitions templates; no generated BUILD file is hand-edited.
- [ ] The image-level tests pass for valid and invalid provisioning, including no Go runtime in the final image.
- [ ] A verified procedure installs/copies the image and both YAML artifacts into the existing CML test VM; if unavailable, the criterion is explicitly blocked with evidence rather than guessed steps.
- [ ] In the actual CML test environment, Form editing, save, reload, and Raw JSON validation are observed for the installed dnsmasq node definition.
- [ ] In the same environment, container startup consumes saved `provision.json`, generates the expected config, passes daemon syntax validation, and serves the configured DNS behavior where topology permits.
- [ ] DHCPv4 remains unimplemented and is tracked as a follow-up child spec.

## Risks and unknowns

- The CML test VM import/install procedure is not present in the inspected containers repository; integration cannot be accepted until it is discovered from the environment or existing CML automation.
- CML node-definition schema/provision file discovery and editable flags must be verified against the current `simple` implementation and generated YAML, not inferred solely from the existing raw-file node definition.
- Container startup may run before the intended CML interface is configured; requiring configured interface names must be tested against the actual topology.
- dnsmasq's `host-record` semantics for multiple names/addresses need a focused daemon smoke test.
- Existing generated artifact paths and image tags depend on the Debian package version discovered by `vars.mk`; acceptance must capture the actual generated names rather than hard-code the current version.
- The local `radius.yaml` fixture in the separate `simple` repository is not a dnsmasq fixture and must not be copied into this repository.
- Do not touch unrelated untracked `AGENTS.md`, `bla.sh`, or `containers/ipfixcol2/`.
