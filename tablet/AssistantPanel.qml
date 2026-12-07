pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ColumnLayout {
    id: helper
    required property var backend
    required property var material
    required property string courseTitle
    property string initialQuestion: "Give me a small hint."
    signal openPDF(string filePath, int page)
    property bool practice: false
    property string requestPath: ""
    readonly property bool waiting: requestPath !== ""
    property string answer: ""
    property string answerSource: ""
    property var pages: []
    property var exercise: null
    property var result: null
    property string errorText: ""

    spacing: 10

    function request(path, data) {
        requestPath = path
        errorText = ""
        backend.post(path, Object.assign({
            material_id: material.id,
            course_id: material.course_id || "",
            course_title: courseTitle,
            lesson_title: material.title
        }, data))
    }

    Label {
        Layout.fillWidth: true
        text: helper.material.title
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
        maximumLineCount: 3
        elide: Text.ElideRight
        font.pixelSize: 27
        font.weight: Font.DemiBold
    }

    ScrollView {
        id: feedbackScroll
        Layout.fillWidth: true
        Layout.fillHeight: true
        contentWidth: availableWidth
        clip: true

        ColumnLayout {
            width: feedbackScroll.availableWidth
            spacing: 12

            Label {
                Layout.fillWidth: true
                visible: !helper.practice && helper.answerSource !== ""
                text: helper.answerSource === "demo" ? "Sample Hint"
                      : helper.answerSource === "codex" ? "Codex" : "OpenAI"
                font.pixelSize: 15
                color: "#585853"
            }
            MathLabel {
                mathBackend: helper.backend
                Layout.fillWidth: true
                visible: !helper.practice && helper.answer !== ""
                notation: helper.answer
                wrapMode: Text.Wrap
                font.pixelSize: 18
                lineHeight: 1.22
            }
            Repeater {
                model: helper.practice ? [] : helper.pages
                delegate: PaperRow {
                    required property var modelData
                    Layout.fillWidth: true
                    topPadding: 12
                    bottomPadding: 12
                    font.pixelSize: 17
                    text: modelData.title + " · p. " + modelData.page
                    detail: modelData.snippet
                    onClicked: {
                        const file = helper.backend.savedPDF(modelData.pdf)
                        if (file)
                            helper.openPDF(file, modelData.page)
                        else
                            helper.errorText = "Download the PDF again."
                    }
                }
            }
            Label {
                Layout.fillWidth: true
                visible: helper.practice
                text: helper.exercise ? "Level " + helper.exercise.level + "/5"
                      : helper.result ? "Level " + helper.result.level + "/5"
                      : "Solve one problem and get feedback on your next step."
                font.pixelSize: 16
                color: "#585853"
                wrapMode: Text.Wrap
            }
            MathLabel {
                mathBackend: helper.backend
                Layout.fillWidth: true
                visible: helper.practice && !!helper.exercise
                notation: helper.exercise ? helper.exercise.task : ""
                wrapMode: Text.Wrap
                font.pixelSize: 20
            }
            MathLabel {
                mathBackend: helper.backend
                Layout.fillWidth: true
                visible: helper.practice && !!helper.result
                notation: helper.result ? (helper.result.correct ? "Correct" : "Needs Work")
                      + "\n" + helper.result.feedback : ""
                wrapMode: Text.Wrap
                font.pixelSize: 18
            }
            Label {
                Layout.fillWidth: true
                visible: helper.errorText !== ""
                text: helper.errorText
                textFormat: Text.PlainText
                wrapMode: Text.Wrap
                color: "#812d27"
            }
        }
    }

    TextField {
        id: question
        visible: !helper.practice
        Layout.fillWidth: true
        Layout.preferredHeight: 47
        leftPadding: 12
        rightPadding: 12
        placeholderText: "Ask about this lesson"
        text: helper.initialQuestion
        font.pixelSize: 17
        maximumLength: 900
        enabled: !helper.waiting
        onAccepted: send.clicked()
        background: Rectangle {
            color: question.activeFocus ? "#e8e8e1" : "#f0f0eb"
        }
    }

    ScrollView {
        visible: helper.practice && !!helper.exercise
        Layout.fillWidth: true
        Layout.preferredHeight: 100
        clip: true

        TextArea {
            id: solution
            placeholderText: "Your solution"
            wrapMode: TextEdit.Wrap
            font.pixelSize: 17
            padding: 12
            enabled: !helper.waiting
            background: Rectangle {
                color: solution.activeFocus ? "#e8e8e1" : "#f0f0eb"
            }
        }
    }

    PaperActions {
        PaperButton {
            id: send
            visible: !helper.practice
            filled: true
            text: helper.requestPath === "/api/ask" ? "Thinking…" : "Send"
            enabled: !helper.waiting && !!question.text.trim()
            onClicked: {
                if (!enabled)
                    return
                helper.answer = ""
                helper.answerSource = ""
                helper.pages = []
                helper.request("/api/ask", {question: question.text.trim()})
            }
        }
        PaperButton {
            visible: !helper.practice
            glyph: "search"
            text: helper.requestPath === "/api/study/find" ? "Searching…" : "Find in PDF"
            enabled: !helper.waiting && !!question.text.trim()
            onClicked: {
                helper.answer = ""
                helper.answerSource = ""
                helper.pages = []
                helper.request("/api/study/find", {question: question.text.trim()})
            }
        }
        PaperButton {
            visible: helper.practice
            filled: true
            text: helper.requestPath === "/api/study/check" ? "Checking…" : helper.exercise ? "Check"
                : helper.requestPath === "/api/study/exercise" ? "Preparing a problem…" : helper.result ? "Next Problem" : "Start Practice"
            enabled: !helper.waiting && (!helper.exercise || (solution.text.trim() !== "" && solution.text.length <= 900))
            onClicked: {
                if (helper.exercise)
                    helper.request("/api/study/check", {exercise_id: helper.exercise.id, question: solution.text.trim()})
                else
                    helper.request("/api/study/exercise", {})
            }
        }
        PaperButton {
            text: helper.practice ? "Back to Question" : "Practice"
            enabled: !helper.waiting
            onClicked: {
                helper.practice = !helper.practice
                helper.errorText = ""
            }
        }
    }

    Connections {
        target: helper.backend
        function onReceived(path, data) {
            if (path !== helper.requestPath)
                return
            helper.requestPath = ""
            if (path === "/api/ask") {
                helper.answer = data.text
                helper.answerSource = data.source
                helper.pages = data.pages || []
            } else if (path === "/api/study/find") {
                helper.pages = data.pages || []
                if (!helper.pages.length)
                    helper.errorText = "No matching text found in the downloaded PDFs."
            } else if (path === "/api/study/exercise") {
                helper.exercise = data
                helper.result = null
                solution.text = ""
            } else if (path === "/api/study/check") {
                helper.result = data
                helper.exercise = null
            }
        }
        function onFailed(path, message) {
            if (path === helper.requestPath) {
                helper.requestPath = ""
                helper.errorText = message
            }
        }
    }
}
