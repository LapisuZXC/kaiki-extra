import QtQuick
import Quickshell
import Quickshell.Io

// What was read off the screen, newest first.
FocusScope {
    id: panel

    required property var kaiki

    property var entries: []
    property string said: ""
    readonly property string home: Quickshell.env("HOME") || ""
    readonly property string script: (Quickshell.env("XDG_CONFIG_HOME") || home + "/.config") + "/kaiki-ocr/ocr.sh"
    readonly property bool vertical: kaiki.settings.vertical === true

    focus: true

    function take(text) {
        var found = [];
        text.split("\n").forEach(function(line) {
            try {
                var entry = JSON.parse(line);
                if (entry && entry.text) found.unshift(entry);
            } catch (e) {
                // A line that is still being written comes with the next change.
            }
        });
        entries = found;
        list.currentIndex = found.length > 0 ? 0 : -1;
    }

    // The values the panel was started with may be old by now: without them the
    // script asks kaiki.
    function run(args) {
        Quickshell.execDetached(["env", "-u", "KAIKI_PLUGIN_SETTINGS", "sh", script].concat(args));
    }

    // The window would stand in front of what is to be read.
    function read(args) {
        run(["read"].concat(args));
        kaiki.close();
    }

    function copy(index) {
        var entry = entries[index];
        if (!entry) return;
        Quickshell.execDetached(["wl-copy", "--type", "text/plain", "--", entry.text]);
        said = "Copied";
        forget.restart();
    }

    Keys.onPressed: function(event) {
        var key = kaiki.shortcutKey(event);
        if (event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier)) return;
        if (key === Qt.Key_Down || key === Qt.Key_J) list.incrementCurrentIndex();
        else if (key === Qt.Key_Up || key === Qt.Key_K) list.decrementCurrentIndex();
        else return;
        list.forceActiveFocus();
        event.accepted = true;
    }

    FileView {
        path: (Quickshell.env("XDG_STATE_HOME") || panel.home + "/.local/state") + "/kaiki-ocr/history.jsonl"
        watchChanges: true
        printErrors: false
        onFileChanged: reload()
        onLoaded: panel.take(text())
    }

    Timer {
        id: forget
        interval: 1600
        onTriggered: panel.said = ""
    }

    ListView {
        id: list
        anchors { left: parent.left; right: parent.right; top: parent.top; bottom: bar.top; bottomMargin: 10 }
        clip: true
        spacing: 6
        focus: true
        model: panel.entries
        Keys.onReturnPressed: panel.copy(currentIndex)
        Keys.onEnterPressed: panel.copy(currentIndex)

        delegate: Rectangle {
            id: row
            required property var modelData
            required property int index

            width: ListView.view.width
            height: words.implicitHeight + 18
            radius: panel.kaiki.corner(8)
            color: panel.kaiki.bg0
            border.width: ListView.isCurrentItem && list.activeFocus ? 2 : 1
            border.color: ListView.isCurrentItem ? panel.kaiki.accent1 : panel.kaiki.borderIn

            Text {
                id: words
                anchors { left: parent.left; right: when.left; top: parent.top; margins: 9; rightMargin: 12 }
                textFormat: Text.PlainText
                text: row.modelData.text
                color: panel.kaiki.fg0
                font.family: panel.kaiki.fontCJK
                font.pixelSize: 15
                wrapMode: Text.Wrap
                maximumLineCount: 4
                elide: Text.ElideRight
            }

            Text {
                id: when
                anchors { right: parent.right; top: parent.top; margins: 11 }
                text: row.modelData.at ? Qt.formatDateTime(new Date(row.modelData.at * 1000), "d MMM  HH:mm") : ""
                color: panel.kaiki.noteColor
                font.family: panel.kaiki.fontUI
                font.pixelSize: 11
            }

            MouseArea {
                anchors.fill: parent
                cursorShape: Qt.PointingHandCursor
                onClicked: {
                    list.currentIndex = row.index;
                    list.forceActiveFocus();
                    panel.copy(row.index);
                }
            }
        }
    }

    Text {
        anchors.centerIn: list
        width: list.width - 40
        visible: panel.entries.length === 0
        horizontalAlignment: Text.AlignHCenter
        text: "Nothing read yet. SUPER + J reads an area of the screen."
        color: panel.kaiki.noteColor
        font.family: panel.kaiki.fontUI
        font.pixelSize: 12
        wrapMode: Text.Wrap
    }

    Item {
        id: bar
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
        height: 28

        Row {
            id: buttons
            spacing: 8
            PanelButton { kaiki: panel.kaiki; label: "Read lines"; onClicked: panel.read(panel.vertical ? ["other"] : []) }
            PanelButton { kaiki: panel.kaiki; label: "Read columns"; onClicked: panel.read(panel.vertical ? [] : ["other"]) }
            PanelButton { visible: panel.entries.length > 0; kaiki: panel.kaiki; label: "Clear"; onClicked: panel.run(["clear"]) }
        }

        Text {
            // The theme picks the font, so the hint gets what the buttons leave.
            anchors { left: buttons.right; leftMargin: 12; right: parent.right; verticalCenter: parent.verticalCenter }
            horizontalAlignment: Text.AlignRight
            elide: Text.ElideRight
            text: panel.said !== "" ? panel.said : panel.entries.length > 0 ? "↑↓ move · Enter copy · Esc close" : "Esc close"
            color: panel.said !== "" ? panel.kaiki.ok : panel.kaiki.noteColor
            font.family: panel.kaiki.fontUI
            font.pixelSize: 11
        }
    }
}
