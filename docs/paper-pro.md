# Install on reMarkable Paper Pro

You need Developer Mode, a USB data cable, and the `ferrari` SDK for your tablet software version. Enabling Developer Mode resets the tablet, so sync your notes first. Run `./scripts/paper-pro doctor` to check the OS version. [Developer Mode](https://support.remarkable.com/articles/Knowledge/Developer-mode) · [SDK downloads](https://developer.remarkable.com/links#reMarkable-Software-Development-Kits)

## Build and launch

Copy `.env.example` to `.env`. Set `RM_IP` and `RM_PASSWORD` if needed for SSH. The `configure` command writes app settings to the tablet with permissions `0600`. The computer uses the SSH password. [Environment settings](../.env.example)

```sh
./scripts/paper-pro doctor
./scripts/paper-pro build /path/to/paper-pro-sdk.sh
./scripts/paper-pro prepare-pdf
./scripts/paper-pro install
./scripts/paper-pro configure
./scripts/paper-pro run
```

On Mac, the build uses Docker. On Linux, you can run `build` without an installer path after loading the SDK environment. If you downloaded the GitHub Actions archive for software 3.29.1.0, extract it to `build/paper-pro/` and start at `prepare-pdf`.

The `run` command temporarily pauses the tablet’s main interface. The close button in the upper-right corner restores it. To switch between lessons and handwritten worksheets, open Companion from AppLoad. Refresh the app list after installation. If AppLoad uses `qt-resource-rebuilder`, rebuild the resource table for your firmware. [AppLoad package format](https://github.com/MaximeRivest/remagic/blob/main/docs/APP-SPEC.md) · [Resource table](https://github.com/asivery/rm-xovi-extensions/tree/master/qt-resource-rebuilder#rebuilding-hashtable)

`prepare-pdf` builds a local Poppler bundle that requires glibc 2.38+. Topic preparation and search use `pdftotext` even when the viewer uses Qt PDF. If your firmware lacks the `linuxfb` plugin, run `./scripts/paper-pro build-linuxfb /path/to/qtbase-6.10.3` in the loaded SDK environment, then rerun `install`. [Qt Quick on reMarkable](https://developer.remarkable.com/documentation/qt_epaper)

## Course materials and tutor

The server runs on the tablet and stores study progress there. The bundled Foundations course is ready to read and practice on first launch. If your local study profile is in `data/curriculum.json`, `configure` copies it to the tablet.

For Codex, set `RM_ASSISTANT=codex`, run `configure`, then run `./scripts/paper-pro codex-login`. The login command installs the official ARM64 CLI if needed and uses `zstd` on your computer. Open the link and confirm your device code. Check login with `./scripts/paper-pro codex-status`. If you set `OPENAI_PROXY_URL`, the proxy must be reachable from the tablet’s network. [Codex authentication](https://developers.openai.com/codex/auth)

## Handwritten practice

1. Create a **SHAD Companion** folder in **My Files**. Under **Settings → Storage**, enable **USB web interface**.
2. On software 3.29.1.0 with XOVI and AppLoad, run `./scripts/paper-pro install-review`. This applies to the current Xochitl session. After a restart, rerun it and check the USB web interface.
3. Open Companion from AppLoad and select a problem under **Practice**. **Hint** suggests a next step and **Check Solution** reviews your work. Select a line with the lasso to place the feedback beside it.
4. The bottom-right arrow saves the worksheet and returns to the topic. The result appears next to the problem and helps schedule the next review.

[Importing and exporting files on reMarkable](https://support.remarkable.com/articles/Knowledge/Importing-and-exporting-files)

## Read from your computer

With the updated Companion running on the tablet, start the SSH tunnel from the repository:

```sh
./scripts/paper-pro reader
```

Open [the reader](http://127.0.0.1:28750) while the tunnel is running. It serves course topics, notes, and progress directly from the tablet. The reader uses a separate localhost port. The same SSH target and credentials work over USB or Wi-Fi.

## Back up study records

With Python 3.10+ and the tablet connected, create a study repository outside this project.

```sh
./scripts/study-backup "$HOME/Documents/SHAD Study" init
./scripts/study-backup "$HOME/Documents/SHAD Study" pull
```

A snapshot saves notes, attempts, progress, and worksheets. To add a worksheet manually, run `./scripts/study-backup "$HOME/Documents/SHAD Study" attach COURSE_ID TOPIC_ID solution.pdf`. To sync with GitHub, set a private repository as `origin` and run `./scripts/study-backup "$HOME/Documents/SHAD Study" push`. The command uses an authenticated GitHub CLI to verify that the repository is private.
