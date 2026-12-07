import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

PaperActions {
    id: toolbar
    required property int page
    required property int pages
    property bool busy: false
    property bool canSend: false
    signal close()
    signal send()
    signal turn(int page)

    RowLayout {
        width: parent.width
        spacing: 10

        PaperButton {
            glyph: "close"
            text: "Close"
            leftPadding: 0
            onClicked: toolbar.close()
        }
        PaperButton {
            visible: toolbar.canSend
            enabled: !toolbar.busy
            glyph: "document"
            text: "Send to My Files"
            onClicked: toolbar.send()
        }
        Item { Layout.fillWidth: true }
        PaperButton {
            glyph: "previous"
            enabled: !toolbar.busy && toolbar.page > 1
            onClicked: toolbar.turn(toolbar.page - 1)
        }
        Label {
            text: toolbar.pages ? toolbar.page + " / " + toolbar.pages : "PDF"
            font.pixelSize: 15
            color: "#585853"
            horizontalAlignment: Text.AlignHCenter
            Layout.minimumWidth: 42
        }
        PaperButton {
            glyph: "next"
            enabled: !toolbar.busy && toolbar.page < toolbar.pages
            onClicked: toolbar.turn(toolbar.page + 1)
        }
    }
}
