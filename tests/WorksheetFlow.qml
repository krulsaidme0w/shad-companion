pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import "../tablet" as UI

ApplicationWindow {
    id: view
    width: 760
    height: 900
    visible: true

    readonly property string readyPath: "/api/native/ready?"
    readonly property string openPath: "/api/native/open-worksheet"
    readonly property string importPath: "/api/native/import"
    readonly property var previous: ({exercise_id: "first-attempt", worksheet_key: "old-sheet", correct: false})
    readonly property var existing: ({
        id: "problem", origin: "book", prompt: "Show that the function is increasing.",
        worksheet_key: "old-sheet", attempts: [previous],
        source: {title: "Practice workbook", pdf: "/api/books/sample.pdf", page: 7}
    })
    readonly property var fresh: ({
        id: "quiz", origin: "quiz", prompt: "Which input is in the domain?",
        choices: ["Zero", "One"], worksheet_key: "new-sheet"
    })

    QtObject {
        id: mock
        signal received(string path, var data)
        signal failed(string path, string message)
        signal fileSaved(string path, string filePath)
        signal mathFormatted(string source, int fontSize, int width, string html)

        property var worksheetHandoff: ({})
        property var posts: []
        property var packet: null
        property int builds: 0
        property string existingName: "Saved worksheet"
        property bool failReadiness: false

        function nativeSwitchAvailable() { return true }
        function nativeWindowKey() { return 73 }
        function latestReviewedPDF(course, topic, task) { return "" }
        function takeNativeImportStatus() { return "" }
        function formatMath(source, size, width) {}
        function setWorksheetHandoff(value) { worksheetHandoff = value }
        function saveStudyPacket(value) {
            builds++
            packet = value
            return "/test-worksheet.pdf"
        }
        function queueNativePDF(file, title, key) { return "" }

        function get(path) {
            if (!path.startsWith(view.readyPath))
                return
            if (failReadiness)
                failed(path, "Marker unavailable")
            else
                received(path, {ready: true, name: existingName})
        }

        function post(path, value) {
            if (path === view.importPath || path === view.openPath || path.endsWith("/more")) {
                posts.push({path, value})
                received(path, {})
            }
        }
    }

    property var openedPDF: null
    UI.TopicWorkPanel {
        id: panel
        anchors.fill: parent
        anchors.margins: 30
        backend: mock
        courseID: "sample"
        courseTitle: "Functions"
        path: "/api/study/courses/sample/topics/functions"
        initialTask: ""
        initialMode: ""
        topic: ({id: "functions", title: "Functions", theory: "A function assigns each input exactly one output.",
            application_id: "problem",
            theory_worksheet: "theory-sheet", intuition: "Try a one-point domain.",
            definition: "Each input has exactly one value.",
            illustration: "−2 ─┐\n    ├→ 4\n 2 ─┘",
            derivation: "Different inputs can have the same output.",
            tasks: [view.existing, view.fresh]})
        onOpenPDF: (filePath, page, title) => view.openedPDF = {filePath, page, title}
        onTaskUpdated: (task, learning) => {
            panel.topic = Object.assign({}, panel.topic, {
                tasks: panel.topic.tasks.map(item => item.id === task.id ? task : item)
            })
        }
    }

    function require(condition, message) {
        if (!condition)
            throw new Error(message)
    }

    function findButton(item, caption) {
        if (item.visible && item.text === caption && typeof item.clicked === "function")
            return item
        for (const child of item.children) {
            const found = findButton(child, caption)
            if (found)
                return found
        }
        return null
    }

    Timer {
        id: longTheoryCheck
        interval: 90
        repeat: true
        property var next
        property var back
        property var viewport
        property bool returning: false
        onTriggered: {
            try {
                if (returning) {
                    view.require(panel.stage === "theory" &&
                        viewport.contentY + viewport.height >= viewport.originY + viewport.contentHeight - 1
                        && viewport.contentY > viewport.originY, "Previous returned to the first theory page.")
                    const bottom = viewport.contentY
                    back.clicked()
                    view.require(panel.stage === "theory" && viewport.contentY < bottom, "Previous did not page up in theory.")
                    console.log("Theory, quiz, practice, header pagination, and native worksheet checks passed.")
                    Qt.quit()
                    return
                }
                view.require(viewport.contentHeight > viewport.height && next.enabled, "Long theory could not be paged.")
                let taps = 0
                while (viewport.contentY < viewport.originY + viewport.contentHeight - viewport.height - 1
                        && taps++ < 15) {
                    next.clicked()
                    view.require(panel.stage === "theory", "Next skipped the rest of the theory.")
                }
                view.require(viewport.contentY + viewport.height >= viewport.originY + viewport.contentHeight - 1,
                    "The end of the last theory paragraph was unreachable.")
                next.clicked()
                view.require(panel.practiceOverview, "The end of theory did not lead to practice.")
                back.clicked()
                returning = true
            } catch (error) {
                console.error(error.message)
                Qt.exit(1)
            }
        }
    }

    Timer {
        interval: 180
        running: true
        onTriggered: {
            try {
                const next = view.findButton(panel, "Next")
                const back = view.findButton(panel, "Previous")
                const viewport = panel.children.find(child => typeof child.cancelFlick === "function")
                view.require(viewport && !viewport.interactive, "The topic viewport still accepts touch scrolling.")
                view.require(next.iconOnly && back.iconOnly && next.width >= 44 && back.width >= 44 &&
                    next.mapToItem(panel, 0, 0).y < viewport.y,
                    "Page controls should be compact, tappable, and above the reading viewport.")
                view.require(panel.stage === "theory" && next.enabled && !back.enabled,
                    "A topic with theory did not start on the reading page.")
                view.require(!view.findButton(panel, view.existing.prompt), "A practice problem appeared on the theory page.")
                next.clicked()
                view.require(panel.practiceOverview && view.findButton(panel, view.existing.prompt),
                    "Next did not take theory straight to the separate practice page.")
                view.require(!view.findButton(panel, "Practice workbook · p. 7"),
                    "The practice list exposed a source link.")
                view.require(!next.enabled, "Next should stop at the end of the lesson.")
                back.clicked()
                view.require(panel.stage === "theory", "Previous did not return to theory.")
                next.clicked()
                const selfCheck = view.findButton(panel, "Self-check")
                view.require(!!selfCheck, "The existing self-check was not available from practice.")
                selfCheck.clicked()
                view.require(panel.lessonQuiz && panel.task.id === view.fresh.id && !next.enabled,
                    "The optional self-check did not open its quiz.")
                back.clicked()
                view.require(panel.practiceOverview, "Leaving the optional quiz did not return to practice.")
                selfCheck.clicked()
                panel.result = {correct: true}
                next.clicked()
                view.require(panel.practiceOverview && panel.practiceTasks.length === 1,
                    "A checked quiz did not lead to the practice list.")

                panel.selectTask(view.existing, "", true)
                view.require(mock.builds === 0 && mock.posts.length === 1 &&
                    mock.posts[0].path === view.openPath && mock.posts[0].value.worksheet === "old-sheet",
                    "Reopening an existing worksheet rebuilt it or used the wrong key.")
                mock.received(panel.path, {tasks: [view.existing, view.fresh]})
                view.require(!panel.result, "The handoff replayed a grade recorded before the worksheet opened.")
                const attempt = {exercise_id: "new-attempt", worksheet_key: "old-sheet",
                    correct: true, phase: "review", feedback: "Your argument covers the domain."}
                const graded = Object.assign({}, view.existing, {attempts: [view.previous, attempt]})
                mock.received(panel.path, {tasks: [graded, view.fresh]})
                view.require(panel.result?.exercise_id === attempt.exercise_id && panel.phase === "review",
                    "The worksheet grade did not return to the same topic and review phase.")

                view.require(!view.findButton(panel, "Practice workbook · p. 7"),
                    "The problem exposed a source link.")

                mock.existingName = ""
                panel.selectTask(view.fresh, "", true)
                view.require(mock.builds === 1 && mock.packet.worksheet === "quiz" &&
                    mock.packet.artifact_task === view.fresh.id && mock.posts.length === 3 &&
                    mock.posts[1].path === view.importPath && mock.posts[2].path === view.openPath &&
                    mock.posts[2].value.worksheet === "new-sheet" && mock.posts[2].value.window === 73,
                    "A new quiz worksheet did not import and open with its topic and worksheet identity.")

                mock.failReadiness = true
                panel.selectTask(view.existing, "", true)
                view.require(panel.usingKeyboard && !panel.busy && mock.posts.length === 3,
                    "Unavailable native review did not return to typed input.")
                const preview = view.findButton(panel, "Preview PDF")
                view.require(!!preview && preview.enabled, "A failed native open hid the local worksheet.")
                preview.clicked()
                view.require(view.openedPDF?.filePath === "/test-worksheet.pdf" && mock.posts.length === 3,
                    "The local preview retried native import instead of opening the worksheet.")
                panel.courseID = "shad-exam-archive"
                panel.topic = {id: "algebra", title: "Linear Algebra", theory: "Hidden from the exam archive",
                    tasks: [view.existing, {id: "second", origin: "exam", prompt: "Second exam problem"}]}
                panel.show("practice")
                view.require(panel.visiblePractice.length === 1 && !panel.hasTheory
                    && next.enabled && !back.enabled, "The exam archive did not start on one problem.")
                next.clicked()
                view.require(panel.visiblePractice[0].id === "second" && !next.enabled && back.enabled,
                    "Exams did not turn pages or stop on the final problem.")
                back.clicked()
                view.require(panel.visiblePractice[0].id === view.existing.id,
                    "Previous did not return to the first exam problem.")

                const gradedExam = Object.assign({}, view.existing, {attempts: [{
                    exercise_id: "ink-" + "a".repeat(64), correct: true, feedback: "Private review text"
                }]})
                panel.topic = Object.assign({}, panel.topic, {tasks: [gradedExam]})
                view.require(view.findButton(panel, "Open in reMarkable")
                    && !view.findButton(panel, "Open Submitted PDF") && !view.findButton(panel, "My Attempts"),
                    "Exam showed old solutions instead of the problem status.")

                panel.courseID = "sample"
                panel.topic = {id: "functions", title: "Functions", theory: "Each input has a value.",
                    theory_worksheet: "theory-sheet", intuition: "Try a one-point domain.", tasks: [view.existing],
                    extra_practice: true, practice_worksheet: "practice-note",
                    sources: [{title: "Lecture PDF", pdf: "/api/books/sample.pdf", page: 1}],
                    reading: [{title: "Book Chapter", url: "https://example.test/books"}]}
                panel.show("theory")
                const write = view.findButton(panel, "Write on Theory")
                view.require(!!write && !view.findButton(panel, "Take Notes") && !view.findButton(panel, "Ask About Theory"),
                    "Theory did not expose a single handwriting entry.")
                view.require(write.iconOnly && write.mapToItem(panel, 0, 0).x < back.mapToItem(panel, 0, 0).x &&
                    write.mapToItem(panel, 0, 0).y < viewport.y,
                    "The pencil should appear before the page controls.")
                view.require(!view.findButton(panel, "Lecture PDF · p. 1") && !view.findButton(panel, "Book Chapter"),
                    "Theory exposed source links.")
                mock.failReadiness = false
                mock.existingName = "Saved theory"
                const builds = mock.builds
                write.clicked()
                let opened = mock.posts[mock.posts.length - 1]
                view.require(mock.builds === builds && opened.value.worksheet === "theory-sheet" && opened.value.topic === "functions",
                    "Reopening theory did not reuse the annotated document.")
                mock.existingName = ""
                write.clicked()
                opened = mock.posts[mock.posts.length - 1]
                view.require(mock.builds === builds + 1 && mock.packet.worksheet === "theory"
                    && mock.packet.reflection === panel.topic.intuition && opened.value.worksheet === "theory-sheet",
                    "The first theory open did not send the handwritten worksheet.")
                panel.task = null
                panel.show("practice")
                const add = view.findButton(panel, "Add Similar Problem")
                const pencil = view.findButton(panel, "Write a Practice Note")
                view.require(add?.iconOnly && pencil?.iconOnly && pencil.enabled
                    && !view.findButton(panel, "Add Problem"),
                    "Practice did not start with two distinct icon actions.")
                mock.worksheetHandoff = {course_id: panel.courseID, topic_id: panel.topic.id,
                    task_id: view.existing.id, worksheet: "old-sheet"}
                add.clicked()
                const request = mock.posts[mock.posts.length - 1]
                view.require(request.path === panel.path + "/more" && Object.keys(request.value).length === 0,
                    "Quick add should not send any part of the last worksheet.")
                const beforeNote = mock.posts.length
                pencil.clicked()
                const openNote = mock.posts[mock.posts.length - 1]
                view.require(mock.posts.length === beforeNote + 2 && mock.posts[beforeNote].path === view.importPath
                    && openNote.path === view.openPath && openNote.value.worksheet === "practice-note"
                    && openNote.value.practice_note === true && mock.packet.worksheet === "notes"
                    && !mock.packet.homework.includes("Add Problem"),
                    "The pencil should import and open a fresh note without calling the tutor.")
                mock.existingName = "Saved practice note"
                pencil.clicked()
                view.require(mock.posts.length === beforeNote + 3 && mock.posts[beforeNote + 2].path === view.openPath,
                    "Reopening the saved practice note should not import it again.")
                view.findButton(panel, "Add Problem").clicked()
                const focused = mock.posts[mock.posts.length - 1]
                view.require(focused.path === panel.path + "/more" && focused.value.worksheet === "practice-note"
                    && !focused.value.task_id, "The ink request did not use the explicitly opened practice note.")
                panel.show("theory")
                view.width = 390
                view.height = 530
                panel.topic = Object.assign({}, panel.topic, {example: "Long worked example.\n".repeat(75)})
                longTheoryCheck.next = next
                longTheoryCheck.back = back
                longTheoryCheck.viewport = viewport
                longTheoryCheck.start()
            } catch (error) {
                console.error(error.message)
                Qt.exit(1)
            }
        }
    }
}
