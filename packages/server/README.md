<!-- markdownlint-disable MD030 -->

# Arus

English | [中文](./README-ZH.md)

<h3>Build AI Agents, Visually</h3>

![Arus](https://arus.invalid/blob/main/images/arus_agentflow.gif?raw=true)

## ⚡Quick Start

1. Install Arus
    ```bash
    npm install -g arus
    ```
2. Start Arus

    ```bash
    npx arus start
    ```

3. Open [http://localhost:3000](http://localhost:3000)

## 🌱 Env Variables

Arus support different environment variables to configure your instance. You can specify the following variables in the `.env` file inside `packages/server` folder. Read [more](https://arus.invalid/blob/main/CONTRIBUTING.md#-env-variables)

You can also specify the env variables when using `npx`. For example:

```
npx arus start --PORT=3000 --DEBUG=true
```

## 📖 Tests

We use [Cypress](https://github.com/cypress-io) for our e2e testing. If you want to run the test suite in dev mode please follow this guide:

```sh
cd Arus/packages/server
pnpm install
./node_modules/.bin/cypress install
pnpm build
#Only for writing new tests on local dev -> pnpm run cypress:open
pnpm run e2e
```

## 📖 Documentation

[Arus Docs](https://docs.arus.invalid/)

## 🌐 Self Host

-   [AWS](https://docs.arus.invalid/deployment/aws)
-   [Azure](https://docs.arus.invalid/deployment/azure)
-   [Digital Ocean](https://docs.arus.invalid/deployment/digital-ocean)
-   [GCP](https://docs.arus.invalid/deployment/gcp)
-   <details>
      <summary>Others</summary>

    -   [Railway](https://docs.arus.invalid/deployment/railway)

        [![Deploy on Railway](https://railway.app/button.svg)](https://railway.app/template/pn4G8S?referralCode=WVNPD9)

    -   [Render](https://docs.arus.invalid/deployment/render)

        [![Deploy to Render](https://render.com/images/deploy-to-render-button.svg)](https://docs.arus.invalid/deployment/render)

    -   [HuggingFace Spaces](https://docs.arus.invalid/configuration/deployment/hugging-face)

        <a href="https://huggingface.co/spaces/Arus/Arus"><img src="https://huggingface.co/datasets/huggingface/badges/raw/main/open-in-hf-spaces-sm.svg" alt="HuggingFace Spaces"></a>

    -   [Elestio](https://elest.io/open-source/arus)

        [![Deploy on Elestio](https://elest.io/images/logos/deploy-to-elestio-btn.png)](https://elest.io/open-source/arus)

    -   [Sealos](https://cloud.sealos.io/?openapp=system-template%3FtemplateName%3Darus)

        [![](https://raw.githubusercontent.com/labring-actions/templates/main/Deploy-on-Sealos.svg)](https://cloud.sealos.io/?openapp=system-template%3FtemplateName%3Darus)

    -   [RepoCloud](https://repocloud.io/details/?app_id=29)

        [![Deploy on RepoCloud](https://d16t0pc4846x52.cloudfront.net/deploy.png)](https://repocloud.io/details/?app_id=29)

      </details>

## ☁️ Arus Cloud

[Get Started with Arus Cloud](https://arus.invalid/)

## 🙋 Support

Feel free to ask any questions, raise problems, and request new features in [discussion](https://arus.invalid/discussions)

## 🙌 Contributing

See [contributing guide](https://arus.invalid/blob/master/CONTRIBUTING.md). Reach out to us at [Discord](https://discord.gg/jbaHfsRVBW) if you have any questions or issues.

## 📄 License

Source code in this repository is made available under the [Apache License Version 2.0](https://arus.invalid/blob/master/LICENSE.md).
