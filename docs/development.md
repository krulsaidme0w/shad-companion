# Local setup and development

You need Go 1.26.4+, CMake, and Qt 6.5+ with Quick, Quick Controls, and Network. Install Qt PDF for the built-in viewer. For PDF indexing, put Poppler’s `pdftotext` on your PATH.

Start the server from the repository root.

```sh
go run ./cmd/server
```

Build and run the client in a second terminal. If you installed Qt with Homebrew, add `-DCMAKE_PREFIX_PATH="$(brew --prefix qt)"` to the first command.

```sh
cmake -S tablet -B build/tablet
cmake --build build/tablet --parallel
./build/tablet/shad-companion
```

The client opens **SHAD Math Foundations** on first launch. To browse without Qt, run the server with `RM_READER_LISTEN=127.0.0.1:28750` and open [the local reader](http://127.0.0.1:28750). Copy `.env.example` to `.env` only when you want to configure a tutor or change the defaults. [Environment settings](../.env.example)

## Course and local data

[The bundled course](../internal/catalog/courses/shad-foundations.json) contains 24 topics and 48 exercises and is installed into the local study directory on first launch. You can place additional prepared course plans in `data/plans/`. The backend optionally reads `curriculum.json` beside `RM_STUDY_FILE` for personal lesson overrides and hidden courses.

Your study records stay in the local study directory. When configured, the tutor receives the context for the requests you make, including worksheet images for handwriting feedback. The [study journal](../solutions/) is for selected work you choose to share.

## Project layout

| Directory | Responsibility |
| --- | --- |
| [cmd/server](../cmd/server) | HTTP routes and coordination of lessons and assessment. |
| [internal](../internal) | Codex and reMarkable integrations, study rules, and formula rendering. |
| [tablet](../tablet) | Qt Quick screens, the network client, and PDF generation for the tablet. |
| [packaging/paper-pro](../packaging/paper-pro) | AppLoad launcher, page review, and package settings. |
| [scripts](../scripts) | Build, install, backup, and preview commands. |

## Checks and builds

```sh
go test -race -count=1 ./...
go vet ./...
./scripts/preview
./scripts/paper-pro build-server
```

The preview command renders sample data with Qt Quick and writes to `build/preview/`. Put `qml` on your PATH or set `QML` to its path. The course map and topic use the app components. A separate component simulates worksheet feedback.

CI tests Go, builds the Linux ARM64 server and Linux Qt client, and renders all three screens. Run **Paper Pro package** manually from Actions to build the client and server for software 3.29.1.0 using the official SDK. The archive includes the AppLoad launcher and package metadata. PDF tools, Codex, and Xochitl review are installed separately. [CI](../.github/workflows/ci.yml) · [Paper Pro package](../.github/workflows/paper-pro.yml) · [Installation](paper-pro.md)

Local settings, study records, textbooks, and builds live in ignored paths such as `.env`, `data/`, and `build/`. Use sample materials in examples and screenshots.

## Textbook practice

Put PDF textbooks with a text layer in `data/books/` beside your study files. On Paper Pro, use `./scripts/paper-pro add-book path/to/textbook.pdf`. Where a verified edition has exercises mapped to the topic, the app offers one in **Practice**. **More Practice** adds another exercise to the current topic. Other books are searched for explicitly marked exercises with readable text.

- Series and telescoping sums. [OpenStax Calculus Volume 2 PDF](https://assets.openstax.org/oscms-prodcms/media/documents/calculus-volume-2_-_WEB.pdf)
- Determinants and geometry. [Linear Algebra by Jim Hefferon](https://jheffero.w3.uvm.edu/linearalgebra/index.html)
- Conditional probability, independence, expectation, and variance. [Introduction to Probability by Grinstead and Snell](https://chance.dartmouth.edu/teaching_aids/books_articles/probability_book/pdf.html)
- Real numbers, sequences, and continuity. [Basic Analysis I by Jiří Lebl](https://jirka.org/ra/)
