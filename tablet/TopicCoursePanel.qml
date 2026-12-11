pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ColumnLayout {
    id: panel
    required property var backend
    required property string courseID
    required property string courseTitle
    property var entryStep: null
    property bool globalReview: false
    signal nextReview()
    signal showPlan()
    signal entryOpened()
    signal openPDF(string filePath, int page, string title, var material)

    readonly property string preparationPath: "/api/study/courses/" + encodeURIComponent(courseID)
    readonly property string path: preparationPath + "/topics"
    property var summary: ({})
    property var topic: null
    property string pending: ""
    property bool loading: false
    property bool starting: false
    property bool initialized: false
    property string errorText: ""
    property string initialTask: ""
    property string initialMode: ""
    readonly property var topics: summary.topics || []
    readonly property TopicWorkPanel workPanel: work.item as TopicWorkPanel
    readonly property string backText: workPanel ? workPanel.backText : "Courses"

    function refresh() {
        if (!courseID || loading)
            return
        loading = true
        backend.get(path)
    }

    function openTopic(id, task, mode) {
        if (pending)
            return
        errorText = ""
        initialTask = task || ""
        initialMode = mode || ""
        pending = path + "/" + encodeURIComponent(id)
        backend.get(pending)
    }

    function openNext(step) {
        openTopic(step.topic_id, step.task_id, step.mode || (step.review ? "review" : ""))
    }

    function openEntry() {
        if (entryStep && entryStep.course_id === courseID && !pending) {
            topic = null
            openNext(entryStep)
            entryOpened()
        }
    }

    function prepare() {
        errorText = ""
        starting = true
        backend.post(preparationPath, {})
    }

    function previous() {
        if (!topic) {
            if (pending) {
                pending = ""
                return true
            }
            return false
        }
        if (!workPanel || !workPanel.previous()) {
            topic = null
            refresh()
        }
        return true
    }

    function updateTask(task, learning) {
        const tasks = topic.tasks.map(item => item.id === task.id ? task : item)
        topic = Object.assign({}, topic, {tasks: tasks, solved: tasks.filter(item => item.solved).length})
        if (learning)
            topic = Object.assign({}, topic, {skills: learning.skills || [], practice_id: learning.practice_id || "",
                exam_evidence: learning.exam_evidence || topic.exam_evidence})
        refresh()
    }

    Component.onCompleted: {
        initialized = true
        refresh()
        openEntry()
    }
    onCourseIDChanged: {
        if (!initialized)
            return
        topic = null
        summary = ({})
        pending = ""
        errorText = ""
        loading = false
        starting = false
        Qt.callLater(panel.refresh)
    }
    onEntryStepChanged: Qt.callLater(panel.openEntry)
    onVisibleChanged: if (visible) refresh()

    Timer {
        running: panel.visible && !panel.topic && !!panel.summary.running
        repeat: true
        interval: 4000
        onTriggered: panel.refresh()
    }

    Connections {
        target: panel.backend
        function onReceived(path, data) {
            if (path === panel.preparationPath && panel.starting) {
                panel.starting = false
                panel.summary = Object.assign({}, panel.summary, {running: true})
                panel.refresh()
            } else if (path === panel.path) {
                panel.loading = false
                panel.errorText = ""
                panel.summary = data
            } else if (path === panel.pending) {
                panel.pending = ""
                panel.topic = data
            }
        }
        function onFailed(path, message) {
            if (path === panel.preparationPath && panel.starting) {
                panel.starting = false
            } else if (path === panel.path) {
                panel.loading = false
            } else if (path === panel.pending)
                panel.pending = ""
            else
                return
            panel.errorText = message
        }
    }

    ColumnLayout {
        visible: !panel.topic
        Layout.fillWidth: true
        Layout.fillHeight: true
        Layout.minimumHeight: 0
        spacing: 10

        RowLayout {
            Layout.fillWidth: true
            Label {
                Layout.fillWidth: true
                Layout.minimumWidth: 0
                text: panel.courseTitle
                textFormat: Text.PlainText
                wrapMode: Text.Wrap
                maximumLineCount: 3
                elide: Text.ElideRight
                font.pixelSize: panel.width < 420 ? 24 : 30
                font.weight: Font.DemiBold
            }
            PageTurns {
                viewport: list
                compact: true
                Layout.alignment: Qt.AlignTop
            }
        }
        PaperRow {
            visible: panel.summary.review_count > 0 && !!panel.summary.next
            Layout.fillWidth: true
            text: "Review"
            status: panel.summary.review_count + " due"
            showArrowWithStatus: true
            onClicked: panel.openNext(panel.summary.next)
        }
        Label {
            Layout.fillWidth: true
            visible: text !== ""
            text: panel.summary.running || panel.starting
                ? "Preparing topics in the background"
                    + (panel.summary.lessons_total > 0 ? " · " + (panel.summary.lessons_ready || 0)
                        + " of " + panel.summary.lessons_total + " lessons ready" : "")
                : panel.loading ? "Opening course…" : ""
            wrapMode: Text.Wrap
            color: "#585853"
            font.pixelSize: 17
        }
        ListView {
            id: list
            Layout.fillWidth: true
            Layout.fillHeight: true
            Layout.minimumHeight: 0
            clip: true
            model: panel.topics
            delegate: Column {
                id: topicRow
                required property var modelData
                required property int index
                width: list.width
                Label {
                    visible: !!topicRow.modelData.lesson_title && (topicRow.index === 0
                        || panel.topics[topicRow.index - 1]?.lesson_title !== topicRow.modelData.lesson_title)
                    text: topicRow.modelData.lesson_title || ""
                    topPadding: topicRow.index === 0 ? 8 : 20
                    bottomPadding: 3
                    font.pixelSize: 15
                    font.weight: Font.DemiBold
                    color: "#585853"
                }
                PaperRow {
                    width: topicRow.width
                    font.pixelSize: 17
                    maximumTitleLines: 2
                    topPadding: 5
                    bottomPadding: 5
                    text: topicRow.modelData.title
                    status: topicRow.modelData.progress_percent > 0 ? topicRow.modelData.progress_percent + "%" : ""
                    showArrowWithStatus: true
                    enabled: !panel.pending
                    onClicked: panel.openTopic(topicRow.modelData.id)
                }
            }
        }
        Label {
            Layout.fillWidth: true
            visible: text !== ""
            text: panel.errorText || (!panel.summary.running && panel.summary.error)
                || ""
            textFormat: Text.PlainText
            wrapMode: Text.Wrap
            maximumLineCount: 3
            elide: Text.ElideRight
            color: "#585853"
        }
        PaperActions {
            PaperButton {
                visible: !panel.loading && !panel.summary.running && (!panel.topics.length || !!panel.summary.needs_preparation)
                enabled: !panel.starting
                filled: !panel.summary.next
                text: "Prepare Topics"
                onClicked: panel.prepare()
            }
            PaperButton {
                visible: !!panel.summary.running || !!panel.summary.error
                text: "Preparation Details"
                onClicked: panel.showPlan()
            }
        }
    }

    Loader {
        id: work
        active: !!panel.topic
        visible: !!panel.topic
        Layout.fillWidth: true
        Layout.fillHeight: true
        Layout.minimumHeight: 0
        sourceComponent: TopicWorkPanel {
            backend: panel.backend
            topic: panel.topic
            path: panel.path + "/" + panel.topic.id
            initialTask: panel.initialTask
            initialMode: panel.initialMode
            globalReview: panel.globalReview
            courseTitle: panel.courseTitle
            courseID: panel.courseID
            onOpenPDF: (filePath, page, title) => panel.openPDF(filePath, page, title, {
                id: "topic-" + panel.topic.id, course_id: panel.courseID, title: panel.topic.title
            })
            onTaskUpdated: (task, learning) => panel.updateTask(task, learning)
            onReloadTopic: mode => {
                const id = panel.topic.id
                panel.topic = null
                panel.openTopic(id, "", mode)
            }
            onNextReview: panel.nextReview()
        }
    }
}
