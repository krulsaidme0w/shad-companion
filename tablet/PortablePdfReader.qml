import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ColumnLayout {
    id: reader
    required property var backend
    required property url documentURL
    property int initialPage: 1
    property bool canSend: false
    signal back()
    signal send()
    property int page: 1
    property int pages: 0
    property bool loading: true
    property string failure: ""

    function load(pageNumber) {
        loading = true
        failure = ""
        backend.renderPDF(documentURL, pageNumber)
    }

    Component.onCompleted: load(initialPage)

    Connections {
        target: reader.backend
        function onPdfPageReady(document, page, pages, image) {
            if (document.toString() !== reader.documentURL.toString())
                return
            preview.source = image
            reader.page = page
            reader.pages = pages
            reader.loading = false
        }
        function onPdfPageFailed(document, message) {
            if (document.toString() !== reader.documentURL.toString())
                return
            reader.failure = message
            reader.loading = false
        }
    }


    Label {
        Layout.fillWidth: true
        visible: text !== ""
        text: reader.loading ? "Opening page…" : reader.failure
        wrapMode: Text.Wrap
    }
    Image {
        id: preview
        objectName: "pdfPage"
        Layout.fillWidth: true
        Layout.fillHeight: true
        cache: false
        fillMode: Image.PreserveAspectFit
    }

    PdfToolbar {
        page: reader.page
        pages: reader.pages
        busy: reader.loading
        canSend: reader.canSend
        onClose: reader.back()
        onSend: reader.send()
        onTurn: page => reader.load(page)
    }
}
