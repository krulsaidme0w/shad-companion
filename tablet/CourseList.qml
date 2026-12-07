pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls

ListView {
    id: list
    required property var courses
    signal courseSelected(var course)

    model: courses
    clip: true
    boundsBehavior: Flickable.StopAtBounds
    ScrollBar.vertical: ScrollBar {}

    delegate: PaperRow {
        required property var modelData
        width: list.width
        text: modelData.title
        status: typeof modelData.progress_percent === "number" ? modelData.progress_percent + "%" : ""
        showArrowWithStatus: true
        font.pixelSize: 21
        onClicked: list.courseSelected(modelData)
    }
}
