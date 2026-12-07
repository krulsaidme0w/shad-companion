import QtQuick
import QtQuick.Controls

Button {
    id: button
    property bool filled: false
    property bool iconOnly: false
    property string glyph
    implicitHeight: 42
    implicitWidth: Math.max(42, caption.implicitWidth + leftPadding + rightPadding)
    horizontalPadding: filled ? 16 : 8
    font.pixelSize: 15
    font.weight: filled ? Font.DemiBold : Font.Medium
    opacity: enabled ? 1 : 0.45

    background: Rectangle {
        color: {
            if (button.down || button.visualFocus)
                return button.filled ? "#51514c" : "#e4e4de"
            if (button.filled)
                return "#222220"
            return button.hovered ? "#eeeee9" : "transparent"
        }
    }

    contentItem: Item {
        Row {
            id: caption
            anchors.centerIn: parent
            spacing: 7

            PaperIcon {
                anchors.verticalCenter: parent.verticalCenter
                visible: button.glyph !== ""
                glyph: button.glyph
                ink: label.color
            }
            Text {
                id: label
                anchors.verticalCenter: parent.verticalCenter
                visible: !button.iconOnly && button.text !== ""
                text: button.text
                textFormat: Text.PlainText
                font: button.font
                color: button.filled ? "#ffffff" : "#222220"
            }
        }
    }
}
