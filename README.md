<!-- markdownlint-disable MD030 -->

<p align="center">
<img src="./images/arus_white.svg#gh-light-mode-only" width="200">
<img src="./images/arus_dark.svg#gh-dark-mode-only" width="200">
</p>

<h2 align="center">Arus</h2>

<h3 align="center">Build AI Agents and RAG Pipelines, Visually</h3>

Arus is a visual builder for AI agents, chatflows and retrieval-augmented
generation (RAG) pipelines. It ships as a single self-hostable application:
a React frontend, a Node.js backend, and a large library of integration
nodes for models, vector stores, tools and document loaders.

## 📚 Table of Contents

-   [⚡ Quick Start](#-quick-start)
-   [🐳 Docker](#-docker)
-   [👨‍💻 Developers](#-developers)
-   [🌱 Env Variables](#-env-variables)
-   [🗺️ Roadmap](#️-roadmap)
-   [🙋 Support](#-support)
-   [📄 License & Attribution](#-license--attribution)

## ⚡ Quick Start

Install [NodeJS](https://nodejs.org/en/download) >= 24 and [PNPM](https://pnpm.io/installation).

1. Install dependencies

    ```bash
    pnpm install
    ```

2. Build all packages

    ```bash
    pnpm build
    ```

3. Start Arus

    ```bash
    pnpm start
    ```

4. Open [http://localhost:3000](http://localhost:3000)

## 🐳 Docker

1. Go to the `docker` folder at the root of the project
2. Copy `.env.example` to `.env` and adjust it
3. `docker compose up -d`
4. Open [http://localhost:3000](http://localhost:3000)

## 👨‍💻 Developers

Arus is a monorepo with the following modules:

-   `server`: Node backend that serves the API
-   `ui`: React frontend
-   `components`: third-party node integrations
-   `agentflow`: embeddable agent workflow canvas
-   `observe`: observability and evaluation components
-   `api-documentation`: auto-generated Swagger API docs
-   `services`: native services written in Go and Rust (see [Roadmap](./docs/ROADMAP.md))

Development build:

-   Create `.env` files in `packages/ui` (set `VITE_PORT`) and `packages/server` (set `PORT`)
-   Run:

    ```bash
    pnpm dev
    ```

    The app reloads automatically on [http://localhost:8080](http://localhost:8080).

## 🌱 Env Variables

Arus reads its configuration from a `.env` file inside `packages/server`.
All variables use the `ARUS_` prefix (for example `ARUS_PORT`,
`ARUS_DATABASE_PATH`, `ARUS_APIKEY_PATH`).

## 🗺️ Roadmap

The migration plan (Rust/Go acceleration, feature work, cleanup) lives in
[docs/ROADMAP.md](./docs/ROADMAP.md).

## 🙋 Support

Open an issue or discussion in this repository's issue tracker.

## 📄 License & Attribution

Arus is a derivative work of [Flowise](https://github.com/FlowiseAI/Flowise),
which was published under the Apache License 2.0. Arus keeps the original
copyright notices and license text in [LICENSE.md](./LICENSE.md); see that
file for the full terms, including the commercial license that applies to the
`enterprise` subdirectory.

-   Apache License 2.0 for the open source core
-   Commercial license for `packages/server/src/enterprise`
