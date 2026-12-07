pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import "../../tablet" as UI

Rectangle {
    id: sheet
    required property string prompt
    color: "#fdfdfb"
    z: 1

    FontLoader { id: handwriting; source: "fonts/Caveat.ttf" }

    Column {
        x: 44
        y: 58
        width: parent.width - 88
        spacing: 15
        Label {
            text: "Индукция и контрпримеры"
            font.pixelSize: 28
            font.weight: Font.DemiBold
        }
        Label {
            width: parent.width
            wrapMode: Text.Wrap
            text: sheet.prompt
            font.pixelSize: 19
        }
    }

    Column {
        id: proof
        x: 61
        y: 222
        spacing: 4

        component Ink: Text {
            font.family: handwriting.name
            font.pixelSize: 33
            color: "#252525"
        }

        Ink { text: "n = 0: 7⁰ − 1 = 0" }
        Ink { x: 6; rotation: -1; text: "Пусть 7ᵏ − 1 делится на 6." }
        Ink { x: 1; text: "7ᵏ⁺¹ − 1 = 7(7ᵏ − 1) + 6" }
        Ink { x: 7; rotation: 1; text: "Значит, делится на 6." }
    }

    Rectangle {
        x: proof.x + 7
        y: proof.y + proof.height + 24
        width: 376
        height: comment.implicitHeight + 30
        color: "#eeeee9"

        Column {
            id: comment
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.margins: 15
            anchors.verticalCenter: parent.verticalCenter
            spacing: 7
            Label {
                text: "Check this step"
                font.weight: Font.DemiBold
                font.pixelSize: 16
            }
            Label {
                width: parent.width
                text: "Укажи, почему оба слагаемых делятся на 6. Для первого используй предположение индукции."
                wrapMode: Text.Wrap
                font.pixelSize: 16
            }
        }
    }

    Rectangle {
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        anchors.margins: Math.round(parent.width * 0.035)
        width: actions.implicitWidth + 12
        height: actions.implicitHeight + 12
        color: "#fff"
        border.color: "#585853"

        RowLayout {
            id: actions
            anchors.centerIn: parent
            spacing: 9

            component Tool: UI.PaperButton {
                Layout.preferredWidth: 46
                Layout.preferredHeight: 46
                font.pixelSize: 21
            }
            Tool { text: "…" }
            Tool { text: "?" }
            Tool { text: "✓"; filled: true }
            Tool { text: "←" }
        }
    }
}
