import QtQuick
import QtQuick.Controls

Label {
    id: label
    property var mathBackend: null
    property string notation: ""
    property string formatted: ""
    readonly property int mathWidth: Math.floor(width)
    readonly property bool needsMath: notation.includes("$") || notation.includes("\\(") || notation.includes("\\[")

    text: formatted || notation
    textFormat: formatted ? Text.RichText : Text.PlainText

    function schedule() {
        if (needsMath && mathBackend && visible && mathWidth > 0)
            typeset.restart()
    }

    onNotationChanged: {
        formatted = ""
        schedule()
    }
    onMathBackendChanged: schedule()
    onMathWidthChanged: schedule()
    onFontChanged: schedule()
    onVisibleChanged: schedule()
    Component.onCompleted: {
        // The Paper Pro Qt build can omit the Accessible attached type.
        if (label.Accessible)
            label.Accessible.name = Qt.binding(function() { return label.notation })
        schedule()
    }

    Timer {
        id: typeset
        interval: 65
        onTriggered: {
            if (label.needsMath && label.mathBackend && label.visible)
                label.mathBackend.formatMath(label.notation, label.font.pixelSize, label.mathWidth)
        }
    }
    Connections {
        target: label.mathBackend
        function onMathFormatted(source, fontSize, width, html) {
            if (source === label.notation && fontSize === label.font.pixelSize && width === label.mathWidth)
                label.formatted = html
        }
    }
}
