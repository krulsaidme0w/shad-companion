pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ColumnLayout {
    id: panel
    required property var backend
    required property var lesson
    required property string errorText
    property string pendingPDF: ""
    property string pendingTitle: ""
    property string pendingPacket: ""
    property string downloadStatus: ""
    readonly property var attachments: lesson ? lesson.attachments || [] : []
    readonly property var lectureFiles: attachments.filter(item => item.section !== "homework")
    readonly property var homeworkFiles: attachments.filter(item => item.section === "homework")
    readonly property bool busy: pendingPDF !== "" || pendingPacket !== ""

    signal ask(var material)
    signal start()
    signal openPDF(string filePath, string title)

    spacing: 12

    function openAttachment(attachment) {
        downloadStatus = ""
        if (attachment.pdf) {
            const saved = backend.savedPDF(attachment.pdf)
            if (saved) {
                openPDF(saved, attachment.title)
            } else {
                pendingTitle = attachment.title
                pendingPDF = attachment.pdf
                backend.savePDF(pendingPDF)
            }
        } else if (!Qt.openUrlExternally(attachment.url)) {
            downloadStatus = "This link requires a browser."
        }
    }

    function openPacket() {
        downloadStatus = ""
        pendingPacket = "/api/study/courses/" + encodeURIComponent(lesson.course_id)
            + "/lessons/" + encodeURIComponent(lesson.id) + "/packet"
        backend.get(pendingPacket)
    }

    component MaterialRow: PaperRow {
        required property var modelData
        Layout.fillWidth: true
        Layout.minimumWidth: 0
        font.pixelSize: 17
        topPadding: 7
        bottomPadding: 7
        maximumTitleLines: 2
        text: modelData.title
        detail: {
            if (modelData.kind === "presentation")
                return modelData.pdf ? "Slides · PDF" : "Slides · Link"
            return modelData.pdf ? "PDF" : "External Link"
        }
        enabled: !panel.busy
        onClicked: panel.openAttachment(modelData)
    }

    component SectionTitle: Label {
        Layout.fillWidth: true
        Layout.topMargin: 10
        font.pixelSize: 16
        font.weight: Font.DemiBold
        color: "#585853"
    }

    Label {
        Layout.fillWidth: true
        Layout.minimumWidth: 0
        text: panel.lesson ? panel.lesson.title : panel.errorText || "Loading lesson…"
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
        maximumLineCount: 2
        elide: Text.ElideRight
        font.pixelSize: panel.width < 420 ? 25 : 32
        font.weight: Font.DemiBold
        color: "#1b1b1b"
    }

    Flickable {
        id: lessonScroll
        Layout.fillWidth: true
        Layout.fillHeight: true
        Layout.minimumWidth: 0
        Layout.minimumHeight: 0
        contentWidth: width
        contentHeight: lessonContent.implicitHeight
        boundsBehavior: Flickable.StopAtBounds
        clip: true

        ColumnLayout {
            id: lessonContent
            width: lessonScroll.width
            spacing: 4
            SectionTitle { visible: panel.lectureFiles.length > 0; text: "Materials" }
            Repeater {
                model: panel.lectureFiles
                delegate: MaterialRow {}
            }
            Label {
                Layout.fillWidth: true
                Layout.minimumWidth: 0
                Layout.topMargin: panel.lectureFiles.length > 0 ? 14 : 0
                visible: text !== ""
                text: panel.lesson ? panel.lesson.text : ""
                textFormat: Text.PlainText
                wrapMode: Text.Wrap
                font.pixelSize: 18
                lineHeight: 1.3
                color: "#1b1b1b"
            }
            SectionTitle {
                visible: !!(panel.lesson && panel.lesson.homework) || panel.homeworkFiles.length > 0
                text: "Homework"
            }
            Label {
                Layout.fillWidth: true
                Layout.minimumWidth: 0
                visible: text !== ""
                text: panel.lesson && panel.lesson.homework ? panel.lesson.homework : ""
                textFormat: Text.PlainText
                wrapMode: Text.Wrap
                font.pixelSize: 18
                lineHeight: 1.3
                color: "#1b1b1b"
            }
            Repeater {
                model: panel.homeworkFiles
                delegate: MaterialRow {}
            }
        }
    }

    Label {
        Layout.fillWidth: true
        visible: text !== ""
        text: panel.pendingPDF ? "Downloading PDF…" : panel.downloadStatus
        textFormat: Text.PlainText
        wrapMode: Text.WrapAnywhere
        maximumLineCount: 3
        elide: Text.ElideRight
        color: "#585853"
    }

    PaperActions {
        visible: !!panel.lesson
        PaperButton {
            visible: !!(panel.lesson && panel.lesson.course_id)
            enabled: !panel.busy
            filled: true
            text: "Start Lesson"
            onClicked: panel.start()
        }
        PaperButton {
            visible: !!(panel.lesson && panel.lesson.course_id)
            enabled: !panel.busy
            glyph: "document"
            text: panel.pendingPacket ? "Building PDF…" : "Study Packet"
            onClicked: panel.openPacket()
        }
        PaperButton {
            enabled: !panel.busy
            text: "Ask"
            onClicked: panel.ask(panel.lesson)
        }
    }

    PageTurns { viewport: lessonScroll }

    Connections {
        target: panel.backend
        function onReceived(path, data) {
            if (path === panel.pendingPacket) {
                panel.pendingPacket = ""
                const file = panel.backend.saveStudyPacket(data)
                if (file)
                    panel.openPDF(file, "SHAD · " + panel.lesson.title)
                else
                    panel.downloadStatus = "Prepare the course or open its attachments to build a study packet."
            }
        }
        function onFileSaved(path, filePath) {
            if (path === panel.pendingPDF) {
                panel.pendingPDF = ""
                panel.openPDF(filePath, panel.pendingTitle)
            }
        }
        function onFailed(path, message) {
            if (path === panel.pendingPDF) {
                panel.pendingPDF = ""
                panel.downloadStatus = message
            } else if (path === panel.pendingPacket) {
                panel.pendingPacket = ""
                panel.downloadStatus = message
            }
        }
    }
}
