pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ColumnLayout {
    id: row
    required property var problem
    required property var backend
    required property bool canOpen
    property bool examPage: false
    signal selected()

    readonly property var latest: (problem.attempts || []).slice(-1)[0]
    readonly property string outcome: problem.due ? "Due"
        : !latest ? "" : !latest.correct ? "Needs Review" : latest.assisted ? "Solved with Help"
        : latest.phase === "review" ? "Passed Review" : "Solved"
    spacing: examPage ? 8 : 0

    Label {
        Layout.fillWidth: true
        Layout.minimumWidth: 0
        visible: row.examPage
        text: [row.problem.label, row.outcome].filter(Boolean).join(" · ")
        color: "#585853"
        font.pixelSize: 15
        wrapMode: Text.Wrap
    }
    MathLabel {
        Layout.fillWidth: true
        Layout.minimumWidth: 0
        visible: row.examPage
        mathBackend: row.backend
        notation: row.problem.prompt
        font.pixelSize: 18
        lineHeight: 1.2
        wrapMode: Text.Wrap
    }
    PaperButton {
        visible: row.examPage
        enabled: row.canOpen
        text: "Open in reMarkable"
        filled: true
        onClicked: row.selected()
    }

    PaperRow {
        Layout.fillWidth: true
        visible: !row.examPage
        enabled: row.canOpen
        mathBackend: row.backend
        text: row.problem.prompt
        font.pixelSize: 17
        detail: row.problem.label || ""
        status: row.outcome
        onClicked: row.selected()
    }

}
