pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ColumnLayout {
    id: panel
    required property var backend
    required property var course
    signal openLesson(string id, bool practice)
    signal openPDF(string filePath, int page, var material)

    readonly property string path: "/api/study/courses/" + encodeURIComponent(course.id)
    property var plan: ({})
    property string selected: ""
    readonly property var lessons: plan.lessons || []
    readonly property var entry: lessons.find(item => item.id === selected)
    readonly property int available: lessons.filter(item => !item.locked).length
    readonly property int done: lessons.filter(item => item.done && !item.locked).length
    property bool fetching: false
    property string startPath: ""
    property var pendingPDF: null
    property string errorText: ""

    spacing: 12

    function poll() {
        if (fetching)
            return
        fetching = true
        backend.get(path)
    }

    function start(refresh) {
        errorText = ""
        startPath = path + (refresh ? "?refresh=1" : "?refresh=0")
        backend.post(startPath, {})
    }

    function detail(item) {
        if (item.locked)
            return "Locked"
        if (!item.done)
            return "Pending"
        const note = item.notes && item.notes[0]
        return note ? note.goals[0] : "No learning goals in the available text"
    }

    function openSource(note) {
        errorText = ""
        const file = backend.savedPDF(note.pdf)
        if (file) {
            showPDF(note, file)
        } else {
            pendingPDF = {note: note, lesson: entry.id}
            backend.savePDF(note.pdf)
        }
    }

    function showPDF(note, file) {
        openPDF(file, note.first_page, {id: entry.id, course_id: course.id, title: entry.title})
    }

    Component.onCompleted: poll()
    onVisibleChanged: if (visible) poll()

    Timer {
        running: panel.visible && !!panel.plan.running
        interval: 2500
        repeat: true
        onTriggered: panel.poll()
    }

    Label {
        Layout.fillWidth: true
        text: panel.entry ? panel.entry.title : "Study Plan"
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
        font.pixelSize: panel.width < 420 ? 25 : 32
        font.weight: Font.DemiBold
        color: "#222220"
    }

    Label {
        Layout.fillWidth: true
        visible: !panel.entry
        text: {
            if (!panel.lessons.length)
                return panel.plan.running ? "Loading course syllabus…"
                    : panel.fetching ? "Loading study plan…" : "The assistant builds topics from lessons and PDFs."
            const locked = panel.lessons.length - panel.available
            return (panel.plan.running ? "Preparing course · " : "") + "Lessons ready " + panel.done
                + " of " + panel.available + (locked ? " · Locked " + locked : "")
        }
        font.pixelSize: 16
        color: "#585853"
        wrapMode: Text.Wrap
    }

    PaperRow {
        visible: !panel.entry && !!panel.plan.next
        Layout.fillWidth: true
        text: panel.plan.next ? panel.plan.next.title : ""
        detail: panel.plan.next && panel.plan.next.review ? "Next · Practice"
            : "Next · Study"
        onClicked: panel.openLesson(panel.plan.next.lesson_id, panel.plan.next.review)
    }

    ListView {
        id: outline
        visible: !panel.entry
        Layout.fillWidth: true
        Layout.fillHeight: true
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        model: panel.lessons

        delegate: ColumnLayout {
            id: lessonRow
            required property var modelData
            required property int index
            width: outline.width
            spacing: 0

            Label {
                Layout.fillWidth: true
                Layout.topMargin: 14
                topPadding: 3
                visible: text !== "" && (lessonRow.index === 0
                    || lessonRow.modelData.section !== panel.lessons[lessonRow.index - 1].section)
                text: lessonRow.modelData.section
                textFormat: Text.PlainText
                wrapMode: Text.Wrap
                font.pixelSize: 15
                color: "#585853"
            }
            PaperRow {
                Layout.fillWidth: true
                font.pixelSize: 18
                text: lessonRow.modelData.title
                detail: panel.detail(lessonRow.modelData)
                enabled: !lessonRow.modelData.locked
                onClicked: panel.selected = lessonRow.modelData.id
            }
        }
    }

    Flickable {
        id: sources
        visible: !!panel.entry
        Layout.fillWidth: true
        Layout.fillHeight: true
        contentWidth: width
        contentHeight: sourceContent.implicitHeight
        boundsBehavior: Flickable.StopAtBounds
        clip: true

        ColumnLayout {
            id: sourceContent
            width: sources.width
            spacing: 14

            Repeater {
                model: panel.entry ? panel.entry.notes || [] : []
                delegate: ColumnLayout {
                    id: source
                    required property var modelData
                    Layout.fillWidth: true
                    spacing: 2

                    PaperRow {
                        visible: !!source.modelData.pdf
                        Layout.fillWidth: true
                        enabled: !panel.pendingPDF
                        font.pixelSize: 16
                        text: source.modelData.title + " · p. " + source.modelData.first_page
                            + (source.modelData.last_page > source.modelData.first_page ? "–" + source.modelData.last_page : "")
                        onClicked: panel.openSource(source.modelData)
                    }
                    Label {
                        Layout.fillWidth: true
                        text: source.modelData.goals.join("\n")
                        textFormat: Text.PlainText
                        wrapMode: Text.Wrap
                        font.pixelSize: 18
                        lineHeight: 1.3
                    }
                }
            }
            Label {
                Layout.fillWidth: true
                visible: text !== ""
                text: {
                    if (!panel.entry)
                        return ""
                    const skipped = panel.entry.skipped || []
                    if (skipped.length)
                        return "Skipped\n" + skipped.join("\n")
                    return panel.entry.notes && panel.entry.notes.length ? "" : panel.detail(panel.entry)
                }
                textFormat: Text.PlainText
                wrapMode: Text.Wrap
                color: "#585853"
            }
        }
    }

    Label {
        Layout.fillWidth: true
        visible: text !== ""
        text: panel.errorText || panel.plan.error || ""
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
        color: "#812d27"
    }

    PaperActions {
        PaperButton {
            visible: !panel.entry && !panel.plan.running
            enabled: !panel.fetching && panel.startPath === ""
            filled: panel.done === 0 || panel.done < panel.available
            text: panel.done === 0 ? "Prepare Course" : panel.done < panel.available ? "Continue Preparing" : "Refresh Plan"
            onClicked: panel.start(panel.done > 0 && panel.done === panel.available)
        }
        PaperButton {
            visible: !!panel.entry
            filled: true
            text: "Open Lesson"
            onClicked: panel.openLesson(panel.entry.id, false)
        }
        PaperButton {
            visible: !!panel.entry && !!panel.entry.done
            text: "Practice"
            onClicked: panel.openLesson(panel.entry.id, true)
        }
    }

    PageTurns { viewport: panel.entry ? sources : outline }

    Connections {
        target: panel.backend
        function onReceived(path, data) {
            if (path === panel.path) {
                panel.fetching = false
                if (JSON.stringify(panel.plan) !== JSON.stringify(data))
                    panel.plan = data
            } else if (path === panel.startPath) {
                panel.startPath = ""
                panel.poll()
            }
        }
        function onFailed(path, message) {
            if (path === panel.path) {
                panel.fetching = false
                panel.errorText = message
            } else if (path === panel.startPath) {
                panel.startPath = ""
                panel.errorText = message
            } else if (panel.pendingPDF && path === panel.pendingPDF.note.pdf) {
                panel.pendingPDF = null
                panel.errorText = message
            }
        }
        function onFileSaved(path, file) {
            if (panel.pendingPDF && path === panel.pendingPDF.note.pdf) {
                const pending = panel.pendingPDF
                panel.pendingPDF = null
                if (panel.entry && panel.entry.id === pending.lesson)
                    panel.showPDF(pending.note, file)
            }
        }
    }
}
