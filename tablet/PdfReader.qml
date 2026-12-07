import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import QtQuick.Pdf

ColumnLayout {
    id: reader
    required property url documentURL
    property int initialPage: 1
    property bool canSend: false
    signal back()
    signal send()
    property int page: 0

    spacing: 10
    PdfDocument {
        id: pdf
        source: reader.documentURL
        onStatusChanged: if (status === PdfDocument.Ready)
            reader.page = Math.max(0, Math.min(pageCount, reader.initialPage) - 1)
    }


    Label {
        visible: pdf.status === PdfDocument.Error
        text: "Could not open the PDF."
    }

    PdfPageImage {
        objectName: "pdfPage"
        Layout.fillWidth: true
        Layout.fillHeight: true
        document: pdf
        currentFrame: reader.page
        sourceSize.width: Math.min(1800, Math.round(width * Screen.devicePixelRatio))
        asynchronous: true
        fillMode: Image.PreserveAspectFit
    }

    PdfToolbar {
        page: reader.page + 1
        pages: pdf.pageCount
        canSend: reader.canSend
        onClose: reader.back()
        onSend: reader.send()
        onTurn: page => { reader.page = page - 1 }
    }

}
