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

    Canvas {
        anchors.fill: parent
        onPaint: {
            const ctx = getContext("2d")
            ctx.fillStyle = "#d9d9d4"
            for (let y = 212; y < height - 90; y += 23)
                for (let x = 44; x < width - 40; x += 23)
                    ctx.fillRect(x, y, 1.4, 1.4)
        }
    }

    Column {
        x: 44
        y: 58
        width: parent.width - 88
        spacing: 15
        Label {
            text: "One-to-One Functions"
            font.pixelSize: 28
            font.weight: Font.DemiBold
        }
        Label {
            width: parent.width
            wrapMode: Text.Wrap
            text: "Both −2 and 2 square to 4. " + sheet.prompt
            font.pixelSize: 19
        }
    }

    Column {
        id: proof
        x: 61
        y: 240
        spacing: 4

        component Ink: Text {
            font.family: handwriting.name
            font.pixelSize: 33
            color: "#252525"
        }

        Ink { text: "Take a, b ≥ 0." }
        Ink { x: 6; rotation: -1; text: "If a² = b², then" }
        Ink { x: 1; text: "(a − b)(a + b) = 0" }
        Ink { id: division; x: 7; rotation: 1; text: "Divide by a + b, so a = b." }
    }

    Rectangle {
        x: proof.x + division.x + 113
        y: proof.y + division.y + division.height
        width: 61
        height: 1
        color: "#909089"
    }

    Rectangle {
        x: proof.x + division.x
        y: proof.y + proof.height + 24
        width: 374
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
                text: "Good factoring. Before you divide by a + b, what happens when it’s zero?"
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
