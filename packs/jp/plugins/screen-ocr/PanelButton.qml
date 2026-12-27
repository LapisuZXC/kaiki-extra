import QtQuick

Rectangle {
    id: button

    required property var kaiki
    property string label: ""

    signal clicked()

    implicitWidth: caption.implicitWidth + 22
    implicitHeight: 28
    radius: kaiki.corner(8)
    color: mouse.containsMouse ? kaiki.bg2 : kaiki.bg0
    border.width: activeFocus ? 2 : 1
    border.color: activeFocus ? kaiki.accent1 : kaiki.borderIn
    activeFocusOnTab: true
    Keys.onReturnPressed: clicked()
    Keys.onEnterPressed: clicked()
    Keys.onSpacePressed: clicked()

    Text {
        id: caption
        anchors.centerIn: parent
        text: button.label
        color: button.kaiki.fg0
        font.family: button.kaiki.fontUI
        font.pixelSize: 11
        font.bold: true
    }

    MouseArea {
        id: mouse
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: button.clicked()
    }
}
