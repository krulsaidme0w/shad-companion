import QtQuick
import QtQuick.Layouts

RowLayout {
    id: pages
    required property Flickable viewport
    property bool sections: false
    property bool compact: false
    property bool canGoBack: false
    property bool canGoNext: false
    signal previousSection()
    signal nextSection()
    signal contentTurned()

    readonly property real firstY: viewport ? viewport.originY : 0
    readonly property real lastY: viewport
        ? firstY + Math.max(0, viewport.contentHeight - viewport.height) : firstY

    Layout.fillWidth: !compact
    readonly property bool canTurnBack: !!viewport && viewport.contentY > firstY + 1
    readonly property bool canTurnNext: !!viewport && viewport.contentY < lastY - 1
    visible: !!viewport && viewport.visible && viewport.height > 0 && (sections || lastY - firstY > 1)

    Binding {
        target: pages.viewport
        property: "interactive"
        value: false
    }

    function turn(direction) {
        contentTurned()
        viewport.cancelFlick()
        const step = Math.max(1, viewport.height - Math.min(44, viewport.height / 4))
        viewport.contentY = Math.max(firstY, Math.min(lastY, viewport.contentY + direction * step))
    }

    PaperButton {
        implicitHeight: 48
        Layout.minimumWidth: pages.compact ? 48 : implicitWidth
        iconOnly: pages.compact
        glyph: "previous"
        text: "Previous"
        enabled: pages.canTurnBack || pages.canGoBack
        onClicked: pages.canTurnBack ? pages.turn(-1) : pages.previousSection()
    }
    Item {
        visible: !pages.compact
        Layout.fillWidth: true
    }
    PaperButton {
        implicitHeight: 48
        Layout.minimumWidth: pages.compact ? 48 : implicitWidth
        iconOnly: pages.compact
        glyph: "next"
        text: "Next"
        filled: !pages.compact
        enabled: pages.canTurnNext || pages.canGoNext
        onClicked: pages.canTurnNext ? pages.turn(1) : pages.nextSection()
    }
}
