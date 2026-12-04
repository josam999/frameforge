# Contributing to FrameForge

Thanks for looking. Bug reports, fixes, docs and translations are all welcome. This file is short on purpose.

## Before you open an issue

- Read the [FAQ](docs/FAQ.md) and the troubleshooting table in the [README](README.md). Several "it does nothing" reports are a missing ffmpeg build or an empty key field.
- Open the project page in the dashboard and copy the **project log**. It names the failing service (for example the Gemini model that returned an error, or an ElevenLabs plan limit). A report with the log is worth ten without it.
- Say what you ran on: OS, Go version, `ffmpeg -version` first line, and whether it was a computer or Termux on a phone.

## Building and testing

```bash
git clone https://github.com/josam999/frameforge
cd frameforge
go build -o frameforge ./cmd/frameforge
go vet ./... && go test ./...
```

There are no external Go modules, so the build works offline once the repository is cloned. ffmpeg and ffprobe must be on your `PATH` to render; the tests do not need them.

## What a good pull request looks like

- One topic per pull request. A fix and a redesign in the same branch is hard to review and hard to revert.
- Match the surrounding code: plain Go, no framework, no new dependency unless it is unavoidable. The project deliberately has no external modules.
- Add or extend a test when you change behaviour that can be tested without ffmpeg.
- If it changes the dashboard, include a screenshot, and check it at phone width (390 px) as well as desktop.
- Keep Arabic support intact: captions are shaped through libass and timed word by word. If your change touches captions, say what you checked on an Arabic script.
- Update the README or the FAQ if you add a switch people need to know about.

## Please do not

- Commit API keys, tokens, `data/`, rendered videos, or anything from a personal machine. `.gitignore` covers the usual ones, but check `git status` before you push.
- Paste a key into an issue or a pull request, even a revoked one.
- Rewrite history of `main`, or force-push a branch someone is reviewing.

## Reporting a security problem

Do not open a public issue for it. Use GitHub's private vulnerability reporting on the repository (Security > Report a vulnerability), or contact the maintainer directly.

## License

By contributing you agree that your contribution is licensed under the MIT license, the same as the rest of the project.
