pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ColumnLayout {
    id: session
    required property var backend
    required property var lesson
    signal openPDF(string filePath, int page, string title)
    signal ask(string question)
    signal checkKnowledge()

    readonly property string lessonPath: "/api/study/courses/" + encodeURIComponent(lesson.course_id)
        + "/lessons/" + encodeURIComponent(lesson.id)
    readonly property string api: lessonPath + "/session"
    property string stage: "theory"
    property var content: null
    readonly property var questions: content ? content.quiz || [] : []
    readonly property var homework: content && content.homework
        ? content.homework : lesson.homework ? {id: lesson.id, text: lesson.homework, files: []} : null
    readonly property var practiceTasks: content && content.tasks && (!homework || homework.files.length === 0)
        ? content.tasks : []
    property int index: 0
    readonly property var question: questions[index]
    property int selected: -1
    property var verdict: null
    property int answered: 0
    property int correct: 0
    property string weakArea: ""
    property bool chooseDifficulty: false
    property var extra: null
    property var seen: []
    property string pending: ""
    property var pendingSource: null
    property string errorText: ""
    readonly property bool busy: pending !== "" || !!pendingSource
    readonly property string backText: stage === "theory" ? "Lesson"
        : stage === "practice" && (chooseDifficulty || extra) ? "Practice" : "Theory"
    spacing: 12

    function request(path, data) {
        if (busy)
            return
        errorText = ""
        pending = path
        if (data === undefined)
            backend.get(path)
        else
            backend.post(path, data)
    }

    function show(stageName) {
        stage = stageName
        chooseDifficulty = false
        errorText = ""
        if (body)
            body.contentY = body.originY
    }

    function previous() {
        if (stage === "practice" && chooseDifficulty) {
            chooseDifficulty = false
            return true
        }
        if (stage === "practice" && extra) {
            extra = null
            return true
        }
        if (stage !== "theory") {
            show("theory")
            return true
        }
        return false
    }

    function advance() {
        if (index + 1 >= questions.length) {
            show("practice")
        } else {
            index++
            selected = -1
            verdict = null
        }
    }

    function openSource(source) {
        errorText = ""
        const local = backend.savedPDF(source.pdf)
        if (local) {
            openPDF(local, source.page, source.title)
        } else {
            pendingSource = source
            backend.savePDF(source.pdf)
        }
    }

    function openWorksheet(data, title) {
        const local = backend.saveStudyPacket(data)
        if (local)
            openPDF(local, 1, title)
        else
            errorText = "No homework is available for this lesson."
    }

    function more(level) {
        chooseDifficulty = false
        request(api + "/more", {level: level, focus: level === "focus" ? weakArea : "", exclude: seen})
    }

    Component.onCompleted: request(api)

    component BodyLabel: MathLabel {
        mathBackend: session.backend
        Layout.fillWidth: true
        Layout.minimumWidth: 0
        wrapMode: Text.Wrap
        font.pixelSize: 18
        lineHeight: 1.28
    }

    component SourceRow: PaperRow {
        required property var source
        Layout.fillWidth: true
        text: source.title + " · p. " + source.page
            + (source.last_page > source.page ? "–" + source.last_page : "")
        font.pixelSize: 16
        enabled: !session.busy
        onClicked: session.openSource(source)
    }

    Label {
        Layout.fillWidth: true
        Layout.minimumWidth: 0
        text: session.lesson.title
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
        maximumLineCount: 2
        elide: Text.ElideRight
        font.pixelSize: session.width < 420 ? 25 : 32
        font.weight: Font.DemiBold
    }
    Label {
        Layout.fillWidth: true
        text: session.stage === "quiz" ? "Quick Quiz · " + (session.index + 1) + " of " + session.questions.length
            : session.stage === "practice" ? "Practice" : "Theory"
        font.pixelSize: 16
        color: "#585853"
    }

    Flickable {
        id: body
        Layout.fillWidth: true
        Layout.fillHeight: true
        Layout.minimumWidth: 0
        Layout.minimumHeight: 0
        contentWidth: width
        contentHeight: sessionContent.implicitHeight
        boundsBehavior: Flickable.StopAtBounds
        clip: true

        ColumnLayout {
            id: sessionContent
            width: body.width
            spacing: 12

            BodyLabel {
                visible: session.stage === "theory"
                notation: session.content ? session.content.theory
                    || (session.content.references && session.content.references.length
                        ? "Start with the notes." : "Open the lesson materials.")
                    : session.busy ? "Loading lesson…" : session.lesson.text || ""
            }
            Repeater {
                model: session.stage === "theory" && session.content ? session.content.references || [] : []
                delegate: SourceRow {
                    required property var modelData
                    source: modelData
                }
            }
            Label {
                visible: session.stage === "theory" && !!session.content && session.questions.length === 0
                Layout.fillWidth: true
                text: "This topic has no quiz yet."
                wrapMode: Text.Wrap
                color: "#585853"
                font.pixelSize: 15
            }
            BodyLabel {
                visible: session.stage === "quiz" && !!session.question
                notation: session.question ? session.question.prompt : ""
                font.weight: Font.DemiBold
            }
            Repeater {
                model: session.stage === "quiz" && session.question ? session.question.choices : []
                delegate: PaperRow {
                    required property string modelData
                    required property int index
                    Layout.fillWidth: true
                    mathBackend: session.backend
                    text: modelData
                    answerChoice: true
                    selectedAnswer: session.selected === index
                    status: session.verdict && session.verdict.correct_choice === index ? "Correct Answer" : ""
                    enabled: !session.busy && !session.verdict
                    onClicked: session.selected = index
                }
            }
            BodyLabel {
                visible: session.stage === "quiz" && !!session.verdict
                notation: session.verdict ? (session.verdict.correct ? "Correct" : "Needs Review")
                    + "\n" + session.verdict.feedback : ""
            }
            BodyLabel {
                visible: session.stage === "practice" && session.answered > 0 && !session.extra
                notation: "Quick Quiz · " + session.correct + " of " + session.answered
            }
            BodyLabel {
                visible: session.stage === "practice" && !session.extra && !session.chooseDifficulty
                    && session.practiceTasks.length === 0 && !!session.homework && !!session.homework.text
                notation: session.homework ? session.homework.text || "" : ""
                maximumLineCount: 6
                elide: Text.ElideRight
            }
            Repeater {
                model: session.stage === "practice" && !session.extra && !session.chooseDifficulty
                    ? session.practiceTasks : []
                delegate: BodyLabel {
                    required property string modelData
                    notation: modelData
                }
            }
            Repeater {
                model: session.stage === "practice" && session.homework && !session.extra && !session.chooseDifficulty
                    && session.homework.files.length > 1 ? session.homework.files : []
                delegate: SourceRow {
                    required property var modelData
                    source: modelData
                }
            }
            ColumnLayout {
                visible: session.stage === "practice" && session.chooseDifficulty
                Layout.fillWidth: true
                spacing: 0
                PaperRow {
                    Layout.fillWidth: true
                    text: "Same Level"
                    onClicked: session.more("same")
                }
                PaperRow {
                    Layout.fillWidth: true
                    text: "Harder"
                    onClicked: session.more("harder")
                }
                PaperRow {
                    Layout.fillWidth: true
                    visible: session.weakArea !== ""
                    text: "Target My Weak Spot"
                    onClicked: session.more("focus")
                }
            }
            BodyLabel {
                visible: session.stage === "practice" && !!session.extra && !session.chooseDifficulty
                notation: session.extra
                    ? (session.extra.origin === "source" ? "Course Problem" : "Generated Problem")
                        + "\n\n" + session.extra.task
                    : ""
            }
            SourceRow {
                visible: session.stage === "practice" && !!(session.extra && session.extra.reference) && !session.chooseDifficulty
                source: session.extra && session.extra.reference ? session.extra.reference : {title: "", page: 1}
            }
        }
    }

    Label {
        visible: text !== ""
        Layout.fillWidth: true
        text: session.errorText
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
        color: "#812d27"
    }

    PaperActions {
        PaperButton {
            visible: session.stage === "theory" && session.questions.length > 0
            text: "Quick Quiz"
            filled: true
            enabled: !session.busy
            onClicked: session.show("quiz")
        }
        PaperButton {
            visible: session.stage === "theory" || (session.stage === "quiz" && !session.verdict)
            text: "Problems"
            filled: session.stage === "theory" && session.questions.length === 0
            enabled: !session.busy
            onClicked: session.show("practice")
        }
        PaperButton {
            visible: session.stage === "quiz"
            text: !session.verdict ? "Check" : session.index + 1 < session.questions.length ? "Next" : "Problems"
            filled: true
            enabled: !session.busy && (!!session.verdict || session.selected >= 0)
            onClicked: {
                if (session.verdict)
                    session.advance()
                else
                    session.request(session.api + "/quiz", {id: session.question.id, choice: session.selected})
            }
        }
        PaperButton {
            visible: session.stage === "practice" && !session.extra && !session.chooseDifficulty
                && !!session.homework && session.homework.files.length < 2
            text: session.pending.endsWith("/packet") ? "Building PDF…" : "Open Homework"
            filled: session.practiceTasks.length === 0
            glyph: "document"
            enabled: !session.busy
            onClicked: {
                if (session.homework.files.length === 1) {
                    session.openSource(session.homework.files[0])
                } else {
                    const path = "/api/study/courses/" + encodeURIComponent(session.lesson.course_id)
                        + "/lessons/" + encodeURIComponent(session.homework.id) + "/packet"
                    session.request(path)
                }
            }
        }
        PaperButton {
            visible: session.stage === "practice" && !session.extra && !session.chooseDifficulty
                && session.practiceTasks.length > 0
            text: "Solve"
            filled: true
            glyph: "document"
            onClicked: session.openWorksheet({
                title: "Practice",
                course: session.lesson.title,
                homework: session.practiceTasks.join("\n\n"),
                worksheet: "exercise"
            }, "SHAD · " + session.lesson.title)
        }
        PaperButton {
            visible: session.stage === "practice"
            text: session.pending === session.api + "/more" ? "Finding a problem…" : "More Practice"
            enabled: !session.busy
            onClicked: session.chooseDifficulty = !session.chooseDifficulty
        }
        PaperButton {
            visible: session.stage === "practice" && !session.extra && !session.chooseDifficulty
            text: "Knowledge Check"
            enabled: !session.busy
            onClicked: session.checkKnowledge()
        }
        PaperButton {
            visible: session.stage === "practice" && !!session.extra && !session.chooseDifficulty
            filled: true
            text: "Solve"
            enabled: !session.busy
            onClicked: session.openWorksheet({
                title: "Extra Problem",
                course: session.lesson.title,
                homework: session.extra.task,
                origin: session.extra.origin === "source" ? "Course Problem" : "Generated Problem",
                references: session.extra.reference
                    ? [{title: session.extra.reference.title, page: session.extra.reference.page}] : [],
                worksheet: "exercise"
            }, "SHAD · Extra Problem")
        }
        PaperButton {
            visible: session.stage === "practice" && !!session.extra && !session.chooseDifficulty
            text: "Hint"
            enabled: !session.busy
            onClicked: session.ask("Give one next step for this problem. " + session.extra.task.slice(0, 825))
        }
    }

    PageTurns { viewport: body }

    Connections {
        target: session.backend
        function onReceived(path, data) {
            if (path !== session.pending)
                return
            session.pending = ""
            if (path === session.api) {
                session.content = data
                session.weakArea = data.weak_area || ""
            } else if (path.endsWith("/quiz")) {
                session.answered++
                if (data.correct)
                    session.correct++
                else
                    session.weakArea = data.weak_area || session.question.prompt
                session.verdict = data
            } else if (path.endsWith("/more")) {
                session.extra = data
                session.seen = session.seen.concat([data.id]).slice(-32)
            } else if (path.endsWith("/packet")) {
                if (data.homework || (data.attachments && data.attachments.length > 0))
                    session.openWorksheet(Object.assign({}, data, {tasks: [], worksheet: "homework"}), "SHAD · " + session.lesson.title)
                else
                    session.errorText = "No homework is available for this lesson."
            }
        }
        function onFailed(path, message) {
            if (path === session.pending) {
                session.pending = ""
                session.errorText = message
            } else if (session.pendingSource && path === session.pendingSource.pdf) {
                session.pendingSource = null
                session.errorText = message
            }
        }
        function onFileSaved(path, file) {
            if (session.pendingSource && path === session.pendingSource.pdf) {
                const source = session.pendingSource
                session.pendingSource = null
                session.openPDF(file, source.page, source.title)
            }
        }
    }
}
