# tk desktop

The Windows app for tk. It talks to `tk serve` running in WSL. Design and API decisions are in `docs/windows-app/DESIGN.md`.

## Build

    wails build -platform windows/amd64 -skipbindings   # build/bin/tk.exe

## Develop without tk serve

    go run ./devserver -now 2026-12-09T11:20            # fake server on 127.0.0.1:7878, token dev-token
    cd frontend && npm run dev                           # http://localhost:5173

`-now` pins the fake server's clock. `POST /__reset` reseeds it, and `GET /__log` lists the requests it received.

## Check

    cd frontend
    npm run check        # svelte-check and tsc
    npm test             # vitest
    npx playwright test  # screens into ../screenshots, behaviour and keyboard checks
