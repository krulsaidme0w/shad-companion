pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ColumnLayout {
    id: panel
    required property var backend
    required property var course
    required property string errorText
    readonly property var lessons: course ? course.materials || [] : []
    property string pendingPDF: ""
    property var pdfMaterial: null
    property string savedPath: ""
    property string statusText: ""
    signal ask(var material)
    signal openPDF(string filePath, var material)

    spacing: 12
    onCourseChanged: {
        pendingPDF = ""
        pdfMaterial = null
        savedPath = ""
        statusText = ""
    }

    Label {
        Layout.fillWidth: true
        text: panel.course ? panel.course.title : ""
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
        maximumLineCount: 3
        elide: Text.ElideRight
        font.pixelSize: panel.width < 420 ? 25 : 32
        font.weight: Font.DemiBold
        color: "#1b1b1b"
    }

    Label {
        visible: panel.lessons.length === 0
        Layout.fillWidth: true
        Layout.fillHeight: true
        text: panel.errorText || "No lessons are available yet."
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
        font.pixelSize: 20
        color: "#4b4b48"
        verticalAlignment: Text.AlignVCenter
    }

    ListView {
        id: list
        visible: panel.lessons.length > 0
        Layout.fillWidth: true
        Layout.fillHeight: true
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        model: panel.lessons

        delegate: ColumnLayout {
            id: lesson
            required property var modelData
            required property int index
            width: list.width
            spacing: 0

            Label {
                visible: text !== "" && (lesson.index === 0
                    || panel.lessons[lesson.index - 1].section !== lesson.modelData.section)
                Layout.fillWidth: true
                Layout.topMargin: 12
                Layout.bottomMargin: 8
                text: lesson.modelData.section || ""
                textFormat: Text.PlainText
                wrapMode: Text.Wrap
                font.pixelSize: 16
                color: "#585853"
            }

            Label {
                Layout.fillWidth: true
                Layout.topMargin: 12
                Layout.bottomMargin: 12
                text: lesson.modelData.title
                textFormat: Text.PlainText
                wrapMode: Text.Wrap
                font.pixelSize: 24
                color: "#1b1b1b"
            }

            Flow {
                Layout.fillWidth: true
                Layout.bottomMargin: 12
                spacing: 8
                PaperButton {
                    visible: !!lesson.modelData.pdf
                    enabled: panel.pendingPDF === ""
                    glyph: "download"
                    text: panel.pendingPDF === lesson.modelData.pdf ? "Downloading…" : "Download PDF"
                    onClicked: {
                        panel.statusText = ""
                        panel.savedPath = ""
                        panel.pendingPDF = lesson.modelData.pdf
                        panel.pdfMaterial = lesson.modelData
                        panel.backend.savePDF(panel.pendingPDF)
                    }
                }
                PaperButton {
                    visible: !!lesson.modelData.pdf
                    text: "Ask"
                    onClicked: panel.ask(lesson.modelData)
                }
            }
        }
    }

    Label {
        Layout.fillWidth: true
        visible: panel.statusText !== ""
        text: panel.statusText
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
        font.pixelSize: 16
    }

    PaperActions {
        visible: panel.savedPath !== ""

        PaperButton {
            text: "Open PDF"
            glyph: "document"
            filled: true
            onClicked: panel.openPDF(panel.savedPath, panel.pdfMaterial)
        }

    }

    PageTurns { viewport: list }

    Connections {
        target: panel.backend
        function onFileSaved(path, filePath) {
            if (path !== panel.pendingPDF)
                return
            panel.pendingPDF = ""
            panel.savedPath = filePath
            panel.statusText = "PDF saved"
        }
        function onFailed(path, message) {
            if (path !== panel.pendingPDF)
                return
            panel.pendingPDF = ""
            panel.statusText = message
        }
    }
}
