import QtQuick

Timer {
    id: clock
    required property var backend
    required property var subject
    required property string mode
    required property bool foreground
    property var previous: null
    property double started: 0

    interval: 15000
    repeat: true
    running: !!subject && foreground
    onTriggered: roll()
    onRunningChanged: roll()
    onSubjectChanged: roll()
    onModeChanged: roll()

    function roll() {
        const now = Date.now()
        const elapsed = Math.floor((now - started) / 1000)
        if (previous && elapsed > 0 && elapsed <= 30) {
            previous.seconds = elapsed
            backend.post("/api/study/time", previous)
        }
        started = now
        previous = running ? Object.assign({}, subject, {mode: mode}) : null
    }
}
