pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ColumnLayout {
    id: panel
    required property var backend
    required property var topic
    required property string path
    required property string courseTitle
    required property string courseID
    required property string initialTask
    required property string initialMode
    property bool globalReview: false
    signal openPDF(string filePath, int page, string title)
    signal taskUpdated(var task, var learning)
    signal reloadTopic(string mode)
    signal nextReview()

    property string stage: archive ? "practice" : "theory"
    property int examPage: 0
    property string phase: "practice"
    property var task: null
    property string draft: ""
    property int choice: -1
    property var result: null
    property string hint: ""
    property string attemptID: ""
    property string submittedAnswer: ""
    property string pending: ""
    property string pendingText: ""
    property string savedDraft: ""
    property bool leavingAfterSave: false
    property bool savingDraft: false
    property bool usingKeyboard: false
    property string status: ""
    property bool readingTheoryEnd: false
    property string practiceNoteKey: ""
    readonly property var quizQuestions: topic.tasks.filter(item => item.origin === "quiz" && item.choices?.length > 1)
    readonly property var practiceTasks: topic.tasks.filter(item => item.origin !== "quiz")
    readonly property bool archive: courseID === "shad-exam-archive"
    readonly property var visiblePractice: archive ? practiceTasks.slice(examPage, examPage + 1) : practiceTasks
    readonly property int quizIndex: task ? quizQuestions.findIndex(item => item.id === task.id) : -1
    readonly property bool lessonQuiz: stage === "task" && quizIndex >= 0 && !globalReview
    readonly property bool hasExplanation: !!(topic.theory || topic.definition || topic.derivation
        || topic.illustration_image || topic.example)
    readonly property var recordings: (topic.reading || []).filter(item =>
        typeof item.url === "string" && item.url.startsWith("https://")
        && (/видеозапись|recording/i.test(item.title || "") || item.url.startsWith("https://player.vimeo.com/")))
    readonly property bool hasTheory: !archive && (hasExplanation || !!topic.notes?.trim() || recordings.length > 0)
    readonly property bool canAddPractice: !archive && (!!topic.extra_practice || !!topic.book_practice)
    readonly property bool hasPractice: practiceTasks.length > 0 || quizQuestions.length > 0 || canAddPractice
    readonly property bool quiz: !!task && !!task.choices && task.choices.length > 0
    readonly property bool busy: pending !== "" || documents.busy
    readonly property bool stepChanged: status === "This step has changed. Refresh the topic."
    readonly property bool draftDirty: stage === "task" && !quiz && !result && draft !== savedDraft
    readonly property bool practiceOverview: stage === "practice"
    readonly property string backText: stage === "task" ? "Practice" : "Topics"
    readonly property string taskPath: task ? path + "/tasks/" + encodeURIComponent(task.id) : ""
    readonly property var examEvidence: topic.exam_evidence || ({})
    readonly property var syllabusProblems: practiceTasks.filter(item => !item.extra)
    readonly property string completion: !archive && syllabusProblems.length > 0
        ? Math.floor(100 * syllabusProblems.filter(item => item.solved).length / syllabusProblems.length) + "% complete" : ""

    spacing: 10

    function show(section, fromPractice) {
        readingTheoryEnd = false
        stage = section
        status = ""
        body.contentY = body.originY
        readingTheoryEnd = section === "theory" && !!fromPractice
        readTheoryEnd()
    }

    function readTheoryEnd() {
        if (readingTheoryEnd)
            body.contentY = body.originY + Math.max(0, body.contentHeight - body.height)
    }

    function addPractice(worksheet) {
        status = "Finding a problem…"
        pending = path + "/more"
        backend.post(pending, worksheet ? {worksheet} : {})
    }

    function previous() {
        if (busy) {
            if (savingDraft)
                leavingAfterSave = true
            return true
        }
        if (draftDirty) {
            leavingAfterSave = true
            saveWork(false)
            return true
        }
        if (practiceOverview || stage === "theory")
            return false
        show("practice")
        return true
    }

    function openQuizQuestion(index) {
        const question = quizQuestions[index]
        selectTask(question, question.id === topic.challenge_id ? "challenge" : "", false)
        const attempts = question.attempts || []
        if (attempts.length)
            result = attempts[attempts.length - 1]
    }

    function nextSection() {
        if (stage === "theory") {
            if (hasPractice)
                show("practice")
        } else if (lessonQuiz) {
            documents.clearHandoff()
            if (quizIndex + 1 < quizQuestions.length)
                openQuizQuestion(quizIndex + 1)
            else
                show("practice")
        } else if (stage === "task" && result) {
            documents.clearHandoff()
            if (phase === "review" && globalReview)
                nextReview()
            else
                show("practice")
        } else if (practiceOverview && archive && examPage + 1 < practiceTasks.length) {
            examPage++
            show("practice")
        }
    }

    function previousSection() {
        if (practiceOverview && archive && examPage > 0) {
            examPage--
            show("practice")
        } else if (practiceOverview && hasTheory)
            show("theory", true)
        else if (lessonQuiz && quizIndex > 0)
            openQuizQuestion(quizIndex - 1)
        else
            previous()
    }

    function selectTask(item, mode, openWorksheet) {
        if (archive)
            examPage = Math.max(0, practiceTasks.findIndex(problem => problem.id === item.id))
        task = item
        phase = mode || (item.due ? "review" : "practice")
        draft = phase === "review" ? item.review_draft || "" : item.draft || ""
        savedDraft = draft
        hint = phase === "practice" ? item.hint || "" : ""
        choice = -1
        result = null
        attemptID = ""
        usingKeyboard = !documents.nativeWorksheet
        documents.resetForTask()
        if (openWorksheet && documents.nativeWorksheet) {
            stage = "task"
            documents.checkWorksheetReady(true)
            return
        }
        show("task")
        documents.resumeWorksheet()
    }

    function saveWork(check) {
        status = ""
        const data = quiz ? {choice: choice, phase: phase} : {answer: draft, phase: phase}
        if (check) {
            const answer = quiz ? String(choice) : draft
            if (!attemptID || submittedAnswer !== answer) {
                attemptID = Date.now().toString(36) + "-" + Math.random().toString(36).slice(2)
                submittedAnswer = answer
            }
            data.attempt_id = attemptID
        }
        savingDraft = !check
        pendingText = draft
        pending = taskPath
        backend.post(pending, data)
    }

    function askHint() {
        status = ""
        pendingText = draft
        pending = taskPath + "/hint"
        backend.post(pending, {answer: draft, phase: phase})
    }

    function finishSaving() {
        if (leavingAfterSave) {
            leavingAfterSave = false
            previous()
        }
    }

    function reviewLabel(value) {
        if (!value)
            return ""
        const date = new Date(value)
        const tomorrow = new Date()
        tomorrow.setDate(tomorrow.getDate() + 1)
        return Qt.formatDate(date, "yyyy-MM-dd") === Qt.formatDate(tomorrow, "yyyy-MM-dd")
            ? "Next review tomorrow" : "Next review " + Qt.formatDate(date, "MMM d")
    }

    function openInitialTask() {
        const resume = initialMode === "worksheet" && topic.tasks.find(item => item.id === initialTask)
        const review = initialMode === "review" && topic.tasks.find(item => item.id === initialTask && item.due)
        const challenge = topic.tasks.find(item => item.id === topic.challenge_id)
        if (resume)
            selectTask(resume, challenge && challenge.id === resume.id ? "challenge" : "")
        else if (initialMode === "worksheet")
            backend.setWorksheetHandoff({})
        else if (review)
            selectTask(review, "review")
        else if (initialMode === "practice" || !hasTheory)
            show("practice")
    }

    Component.onCompleted: Qt.callLater(panel.openInitialTask)

    Timer {
        id: autosave
        interval: 850
        running: !panel.busy && panel.draftDirty && panel.status === ""
        onTriggered: panel.saveWork(false)
    }

    TopicDocuments {
        id: documents
        backend: panel.backend
        topic: panel.topic
        topicPath: panel.path
        courseID: panel.courseID
        courseTitle: panel.courseTitle
        task: panel.task
        result: panel.result
        phase: panel.phase
        taskActive: panel.stage === "task"
        studyRequestPending: panel.pending !== ""
        globalReview: panel.globalReview
        onOpenPDF: (filePath, page, title) => panel.openPDF(filePath, page, title)
        onMessage: text => panel.status = text
        onPracticeNoteOpened: key => panel.practiceNoteKey = key
        onKeyboardRequired: required => panel.usingKeyboard = required
        onWorksheetResult: (task, result, phase) => {
            panel.task = task
            panel.phase = phase
            panel.result = result
            panel.taskUpdated(task, result)
        }
    }

    StudyClock {
        backend: panel.backend
        foreground: panel.visible && Application.state === Qt.ApplicationActive
        subject: ({
            course_id: panel.courseID,
            material_id: "topic-" + panel.topic.id,
            course_title: panel.courseTitle,
            lesson_title: panel.topic.title
        })
        mode: panel.stage === "task" ? "practice" : "lesson"
    }

    component Paragraph: MathLabel {
        mathBackend: panel.backend
        Layout.fillWidth: true
        Layout.minimumWidth: 0
        wrapMode: Text.Wrap
        font.pixelSize: 18
        lineHeight: 1.2
    }

    Label {
        Layout.fillWidth: true
        Layout.minimumWidth: 0
        text: panel.topic.title
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
        maximumLineCount: 2
        elide: Text.ElideRight
        font.pixelSize: panel.width < 420 ? 25 : 32
        font.weight: Font.DemiBold
    }
    RowLayout {
        Layout.fillWidth: true
        Label {
            Layout.fillWidth: true
            Layout.minimumWidth: 0
            readonly property string section: panel.stage === "theory" ? "Theory"
                : panel.practiceOverview && panel.archive && panel.practiceTasks.length
                    ? "Problem %1 of %2".arg(panel.examPage + 1).arg(panel.practiceTasks.length)
                : panel.practiceOverview ? "Practice"
                : panel.lessonQuiz ? "Quiz · %1 of %2".arg(panel.quizIndex + 1).arg(panel.quizQuestions.length)
                : panel.stage === "task" && panel.phase === "review" ? "Review"
                : panel.stage === "task" && panel.task ? panel.task.origin === "quiz" ? "Self-check"
                    : panel.task.origin === "course" ? "Course Problem" : "Practice Problem"
                    : ""
            text: [section, panel.completion].filter(Boolean).join(" · ")
            textFormat: Text.PlainText
            wrapMode: Text.Wrap
            font.pixelSize: 16
            color: "#585853"
        }
        PaperButton {
            visible: panel.stage === "theory" && !!panel.topic.theory_worksheet
            implicitHeight: 48
            Layout.minimumWidth: 48
            iconOnly: true
            glyph: panel.backend.nativeSwitchAvailable() ? "pencil" : "document"
            text: panel.backend.nativeSwitchAvailable() ? "Write on Theory" : "Theory PDF"
            ToolTip.text: text
            ToolTip.visible: hovered
            enabled: !panel.busy
            onClicked: documents.openTheory()
        }
        PaperButton {
            visible: panel.practiceOverview && panel.canAddPractice
            implicitHeight: 48
            Layout.minimumWidth: 48
            iconOnly: true
            glyph: "plus"
            text: "Add Similar Problem"
            ToolTip.text: text
            ToolTip.visible: hovered
            enabled: !panel.busy
            onClicked: panel.addPractice()
        }
        PaperButton {
            visible: panel.practiceOverview && panel.canAddPractice && !!panel.topic.practice_worksheet
                && panel.backend.nativeSwitchAvailable()
            implicitHeight: 48
            Layout.minimumWidth: 48
            iconOnly: true
            glyph: "pencil"
            text: "Write a Practice Note"
            ToolTip.text: text
            ToolTip.visible: hovered
            enabled: !panel.busy
            onClicked: documents.openPracticeNote()
        }
        PageTurns {
            viewport: body
            compact: true
            sections: true
            canGoBack: !panel.busy && (panel.stage === "task"
                || (panel.practiceOverview && (panel.archive ? panel.examPage > 0 : panel.hasTheory)))
            canGoNext: !panel.busy && ((panel.stage === "theory" && panel.hasPractice)
                || (panel.stage === "task" && !!panel.result)
                || (panel.practiceOverview && panel.archive && panel.examPage + 1 < panel.practiceTasks.length))
            onPreviousSection: panel.previousSection()
            onNextSection: panel.nextSection()
            onContentTurned: panel.readingTheoryEnd = false
        }
    }

    Flickable {
        id: body
        Layout.fillWidth: true
        Layout.fillHeight: true
        Layout.minimumWidth: 0
        Layout.minimumHeight: 0
        contentWidth: width
        contentHeight: article.implicitHeight
        onContentHeightChanged: panel.readTheoryEnd()
        onHeightChanged: panel.readTheoryEnd()
        boundsBehavior: Flickable.StopAtBounds
        clip: true
        ColumnLayout {
            id: article
            width: body.width
            spacing: 12

            Repeater {
                model: panel.stage === "theory" ? [
                    { heading: "Definition", content: panel.topic.definition, boxed: true },
                    { content: panel.topic.theory },
                    { image: panel.topic.illustration_image, caption: panel.topic.illustration },
                    { heading: "Derivation", content: panel.topic.derivation },
                    { heading: "Worked Example", content: panel.topic.example }
                ].filter(part => part.content || part.image) : []
                delegate: Control {
                    id: theoryPart
                    required property var modelData
                    Layout.fillWidth: true
                    Layout.minimumWidth: 0
                    padding: modelData.boxed ? 12 : 0
                    background: Rectangle {
                        color: "transparent"
                        border.color: "#8a8a82"
                        border.width: theoryPart.modelData.boxed ? 1 : 0
                    }
                    contentItem: ColumnLayout {
                        spacing: 5
                        Label {
                            visible: !!theoryPart.modelData.heading
                            text: theoryPart.modelData.heading || ""
                            font.pixelSize: 16
                            font.weight: Font.DemiBold
                        }
                        Paragraph {
                            visible: !!theoryPart.modelData.content
                            notation: theoryPart.modelData.content || ""
                        }
                        Image {
                            id: figure
                            visible: status === Image.Ready
                            Layout.fillWidth: true
                            Layout.maximumWidth: 680
                            Layout.preferredHeight: visible && sourceSize.width > 0
                                ? width * sourceSize.height / sourceSize.width : 0
                            fillMode: Image.PreserveAspectFit
                            source: theoryPart.modelData.image || ""
                        }
                        Label {
                            visible: figure.visible && !!theoryPart.modelData.caption
                            Layout.fillWidth: true
                            text: theoryPart.modelData.caption || ""
                            textFormat: Text.PlainText
                            font.pixelSize: 15
                            color: "#585853"
                            wrapMode: Text.Wrap
                        }
                    }
                }
            }
            Paragraph {
                visible: panel.stage === "theory" && !!panel.topic.notes?.trim()
                notation: "Your Notes\n" + (panel.topic.notes || "")
                maximumLineCount: 4
                elide: Text.ElideRight
            }
            Repeater {
                model: panel.stage === "theory" && !panel.hasExplanation ? panel.recordings : []
                delegate: PaperRow {
                    required property var modelData
                    Layout.fillWidth: true
                    text: modelData.title
                    font.pixelSize: 15
                    onClicked: {
                        if (!Qt.openUrlExternally(modelData.url))
                            panel.status = "Open this link in the desktop reader."
                    }
                }
            }
            Label {
                Layout.fillWidth: true
                visible: panel.practiceOverview && panel.examEvidence.problems > 0
                text: "SHAD exams · %1 of %2 passed independently"
                    .arg(panel.examEvidence.passed || 0).arg(panel.examEvidence.problems || 0)
                color: "#585853"
                font.pixelSize: 15
                wrapMode: Text.Wrap
            }
            Label {
                Layout.fillWidth: true
                visible: panel.practiceOverview && !panel.hasPractice
                text: "No practice problems yet"
                color: "#585853"
                wrapMode: Text.Wrap
            }
            Repeater {
                model: panel.practiceOverview ? panel.visiblePractice : []
                delegate: TopicProblemRow {
                    required property var modelData
                    Layout.fillWidth: true
                    backend: panel.backend
                    problem: modelData
                    examPage: panel.archive
                    canOpen: !panel.busy
                    onSelected: panel.selectTask(modelData, modelData.id === panel.topic.challenge_id ? "challenge" : "", true)
                }
            }
            PaperRow {
                visible: panel.practiceOverview && !panel.archive && panel.quizQuestions.length > 0
                Layout.fillWidth: true
                text: "Self-check"
                font.pixelSize: 16
                enabled: !panel.busy
                onClicked: panel.openQuizQuestion(0)
            }
            Paragraph {
                visible: panel.stage === "task" && !!panel.task && !panel.practiceOverview
                notation: panel.task ? panel.task.prompt : ""
                font.weight: Font.DemiBold
            }
            Repeater {
                model: panel.stage === "task" && panel.quiz && panel.usingKeyboard ? panel.task.choices : []
                delegate: PaperRow {
                    required property string modelData
                    required property int index
                    Layout.fillWidth: true
                    mathBackend: panel.backend
                    text: modelData
                    answerChoice: true
                    selectedAnswer: panel.choice === index
                    enabled: !panel.busy && !panel.result
                    onClicked: panel.choice = index
                }
            }
            TextArea {
                visible: panel.stage === "task" && !panel.quiz && panel.usingKeyboard
                Layout.fillWidth: true
                Layout.minimumHeight: 104
                enabled: (!panel.busy || panel.savingDraft) && !panel.result
                text: panel.draft
                wrapMode: TextEdit.Wrap
                placeholderText: "Work through your solution"
                font.pixelSize: 18
                onTextChanged: if (activeFocus) {
                    panel.draft = text
                    panel.status = ""
                    if (autosave.running)
                        autosave.restart()
                }
            }
            Label {
                visible: panel.stage === "task" && text !== ""
                Layout.fillWidth: true
                text: documents.nativeStatus
                textFormat: Text.PlainText
                wrapMode: Text.Wrap
                color: "#585853"
            }
            Paragraph {
                visible: panel.stage === "task" && panel.hint !== "" && !panel.result
                notation: "Hint\n" + panel.hint
            }
            Paragraph {
                visible: panel.stage === "task" && !!panel.result && !panel.practiceOverview
                notation: panel.result ? (panel.result.correct
                    ? panel.result.assisted ? "Solved with Help" : "Solved"
                    : "Needs Review")
                    + (panel.quiz && panel.result.feedback ? "\n" + panel.result.feedback : "") : ""
            }
            Label {
                visible: panel.stage === "task" && !!panel.result && !panel.practiceOverview && text !== ""
                text: panel.result ? panel.reviewLabel(panel.result.review_at) : ""
                color: "#585853"
                font.pixelSize: 16
            }
        }
    }
    Label {
        visible: text !== ""
        Layout.fillWidth: true
        text: panel.status
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
        color: "#585853"
    }
    PaperActions {
        PaperButton {
            visible: panel.practiceOverview && panel.practiceNoteKey !== ""
            text: "Add Problem"
            filled: true
            enabled: !panel.busy
            onClicked: panel.addPractice(panel.practiceNoteKey)
        }
        PaperButton {
            visible: (panel.stage === "task" && !panel.practiceOverview
                && (documents.nativeWorksheet || (!panel.result && !panel.quiz)))
            text: !documents.nativeWorksheet ? "Problem PDF"
                : !documents.nativeReady && documents.nativeStatus !== "" ? "Try Again" : "Open in reMarkable"
            filled: panel.stage === "task" && documents.nativeReady
            enabled: !panel.busy && !documents.checkingReadiness
            onClicked: {
                if (documents.nativeWorksheet)
                    documents.checkWorksheetReady(true)
                else
                    documents.worksheet(panel.topic.title + " · Problem", panel.task.prompt, panel.task.id)
            }
        }
        PaperButton {
            visible: panel.stage === "task" && documents.nativeWorksheet
                && !documents.nativeReady && !documents.checkingReadiness
            text: "Preview PDF"
            enabled: !panel.busy
            onClicked: documents.worksheet(panel.topic.title + " · Problem", panel.task.prompt,
                panel.task.id, "", panel.task.choices?.length ? panel.task.choices : null)
        }
        PaperButton {
            visible: panel.stage === "task" && panel.draftDirty && panel.status !== ""
            text: "Save Draft"
            enabled: !panel.busy
            onClicked: panel.saveWork(false)
        }
        PaperButton {
            visible: panel.stage === "task" && panel.usingKeyboard && panel.phase === "practice"
                && !panel.quiz && !panel.result && panel.hint === ""
            text: "Hint"
            enabled: !panel.busy
            onClicked: panel.askHint()
        }
        PaperButton {
            visible: panel.stage === "task" && panel.usingKeyboard && !panel.result && !panel.stepChanged
            text: panel.busy && !panel.savingDraft ? "Checking…" : "Check Answer"
            filled: true
            enabled: !panel.busy && (panel.quiz ? panel.choice >= 0 : panel.draft.trim() !== "")
            onClicked: panel.saveWork(true)
        }
        PaperButton {
            visible: panel.lessonQuiz && !!panel.result && !panel.result.correct
            text: "Try Again"
            enabled: !panel.busy
            onClicked: panel.selectTask(panel.task, "", false)
        }
        PaperButton {
            visible: panel.stepChanged
            text: "Refresh Topic"
            filled: true
            onClicked: panel.reloadTopic("")
        }
    }
    Connections {
        target: panel.backend
        function onReceived(path, data) {
            if (path !== panel.pending)
                return
            panel.pending = ""
            if (path.endsWith("/hint")) {
                panel.hint = data.hint
                panel.savedDraft = panel.pendingText
                panel.task = Object.assign({}, panel.task, {hint: data.hint, draft: panel.savedDraft})
                panel.taskUpdated(panel.task, null)
            } else if (path === panel.path + "/more") {
                panel.reloadTopic("practice")
            } else if (data.saved) {
                panel.savingDraft = false
                panel.savedDraft = panel.pendingText
                const field = panel.phase === "review" ? "review_draft" : "draft"
                panel.task = Object.assign({}, panel.task, {[field]: panel.savedDraft})
                panel.taskUpdated(panel.task, null)
                panel.finishSaving()
            } else {
                documents.clearHandoff()
                panel.result = data
                panel.task = Object.assign({}, panel.task, {due: false, solved: data.correct,
                    draft: "", review_draft: "", hint: "", review_at: data.review_at,
                    attempts: (panel.task.attempts || []).concat([data])})
                panel.taskUpdated(panel.task, data)
            }
        }
        function onFailed(path, message) {
            if (path !== panel.pending)
                return
            panel.pending = ""
            panel.savingDraft = false
            panel.leavingAfterSave = false
            panel.status = message
        }
    }
}
