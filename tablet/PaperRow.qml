import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ItemDelegate {
    id: row
    property string detail
    property string status
    property bool showArrowWithStatus: false
    property var mathBackend: null
    property int maximumTitleLines: 3
    property bool answerChoice: false
    property bool selectedAnswer: false

    leftPadding: 0
    rightPadding: 8
    topPadding: 13
    bottomPadding: 13
    font.pixelSize: 20
    font.weight: Font.Medium

    background: Rectangle {
        implicitHeight: 52
        color: row.down || row.visualFocus ? "#e4e4de" : row.hovered ? "#eeeee9" : "transparent"
    }

    contentItem: RowLayout {
        spacing: 18

        Rectangle {
            visible: row.answerChoice
            Layout.preferredWidth: 25
            Layout.preferredHeight: 25
            color: "transparent"
            border.color: "#393935"
            Label {
                anchors.centerIn: parent
                visible: row.selectedAnswer
                text: "×"
                font.pixelSize: 22
                font.weight: Font.Bold
            }
        }

        ColumnLayout {
            Layout.fillWidth: true
            Layout.minimumWidth: 0
            spacing: 3

            MathLabel {
                Layout.fillWidth: true
                Layout.minimumWidth: 0
                mathBackend: row.mathBackend
                notation: row.text
                wrapMode: Text.Wrap
                maximumLineCount: row.maximumTitleLines
                elide: Text.ElideRight
                font: row.font
                color: row.enabled ? "#222220" : "#595954"
            }
            Label {
                Layout.fillWidth: true
                Layout.minimumWidth: 0
                visible: row.detail !== ""
                text: row.detail
                textFormat: Text.PlainText
                wrapMode: Text.Wrap
                maximumLineCount: 2
                elide: Text.ElideRight
                font.pixelSize: 15
                color: "#585853"
            }
        }

        Label {
            visible: row.status !== ""
            text: row.status
            font.pixelSize: 14
            color: "#585853"
        }
        PaperIcon {
            visible: !row.answerChoice && row.enabled && (row.status === "" || row.showArrowWithStatus)
            glyph: "next"
            ink: "#585853"
            implicitWidth: 16
            implicitHeight: 16
        }
    }
}
