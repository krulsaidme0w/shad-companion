import QtQuick

Canvas {
    id: icon
    property string glyph
    property color ink: "#222220"

    implicitWidth: 18
    implicitHeight: 18
    onGlyphChanged: requestPaint()
    onInkChanged: requestPaint()
    onPaint: {
        const ctx = getContext("2d")
        ctx.reset()
        ctx.clearRect(0, 0, width, height)
        ctx.scale(width / 24, height / 24)
        ctx.strokeStyle = ink
        ctx.lineWidth = 1.6
        ctx.lineCap = "round"
        ctx.lineJoin = "round"
        ctx.beginPath()

        switch (glyph) {
        case "back":
            ctx.moveTo(20, 12); ctx.lineTo(4, 12)
            ctx.moveTo(10, 6); ctx.lineTo(4, 12); ctx.lineTo(10, 18)
            break
        case "previous":
            ctx.moveTo(15, 5); ctx.lineTo(8, 12); ctx.lineTo(15, 19)
            break
        case "next":
            ctx.moveTo(9, 5); ctx.lineTo(16, 12); ctx.lineTo(9, 19)
            break
        case "document":
            ctx.moveTo(6, 3); ctx.lineTo(14, 3); ctx.lineTo(19, 8)
            ctx.lineTo(19, 21); ctx.lineTo(6, 21); ctx.closePath()
            ctx.moveTo(14, 3); ctx.lineTo(14, 8); ctx.lineTo(19, 8)
            break
        case "pencil":
            ctx.moveTo(4, 20); ctx.lineTo(5, 15); ctx.lineTo(16, 4)
            ctx.lineTo(20, 8); ctx.lineTo(9, 19); ctx.closePath()
            ctx.moveTo(13, 7); ctx.lineTo(17, 11)
            break
        case "plus":
            ctx.moveTo(5, 12); ctx.lineTo(19, 12)
            ctx.moveTo(12, 5); ctx.lineTo(12, 19)
            break
        case "progress":
            ctx.moveTo(4, 20); ctx.lineTo(20, 20)
            ctx.moveTo(7, 15); ctx.lineTo(7, 11)
            ctx.moveTo(12, 15); ctx.lineTo(12, 7)
            ctx.moveTo(17, 15); ctx.lineTo(17, 4)
            break
        case "download":
            ctx.moveTo(12, 3); ctx.lineTo(12, 15)
            ctx.moveTo(7, 10); ctx.lineTo(12, 15); ctx.lineTo(17, 10)
            ctx.moveTo(4, 16); ctx.lineTo(4, 21); ctx.lineTo(20, 21); ctx.lineTo(20, 16)
            break
        case "search":
            ctx.arc(10, 10, 5.5, 0, 2 * Math.PI)
            ctx.moveTo(14, 14); ctx.lineTo(20, 20)
            break
        case "close":
            ctx.moveTo(6, 6); ctx.lineTo(18, 18)
            ctx.moveTo(18, 6); ctx.lineTo(6, 18)
            break
        }
        ctx.stroke()
    }
}
