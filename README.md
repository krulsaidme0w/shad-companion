# SHAD Companion

An independent math study app for reMarkable Paper Pro. Read a worked example, solve a problem by hand, and ask for feedback beside your work.

| Course map | Theory | Practice | Worksheet |
| :---: | :---: | :---: | :---: |
| <img src="docs/preview/course.png" width="235" alt="Course topic list with progress"> | <img src="docs/preview/topic.png" width="235" alt="Theory and a worked example on mathematical induction"> | <img src="docs/preview/practice.png" width="235" alt="Practice problems and extra practice controls"> | <img src="docs/preview/worksheet.png" width="235" alt="Illustrative handwriting and a math review beside it"> |

<sub>Qt Quick previews show an exercise from the bundled course. The worksheet uses illustrative handwriting and feedback.</sub>

**SHAD Math Foundations** comes with 24 topics and 48 exercises in Russian. It covers proof, functions, analysis, linear algebra, probability, and discrete math. The course and worksheets work offline. Codex or OpenAI can optionally provide hints and review solutions.

[Install on Paper Pro](docs/paper-pro.md) · [Run locally](docs/development.md) · [Study journal](solutions/)

## Try the course in a browser

```sh
RM_READER_LISTEN=127.0.0.1:28750 go run ./cmd/server
```

Open [the local reader](http://127.0.0.1:28750). It shows the bundled course and saved study progress.

[MIT](LICENSE)
