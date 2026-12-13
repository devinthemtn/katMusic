; katMusic's own installer steps, kept out of wails_tools.nsh, which Wails
; regenerates:
;  - closing a running katMusic before files are replaced or removed;
;  - its file types: an "Open with" choice for audio and playlist files, and
;    an entry under Settings > Apps > Default apps.
;
!include "LogicLib.nsh"
;
; It never takes over a file type's default app: Windows keeps that choice
; with the user.
;
; SHELL_CONTEXT is HKCU for the per-user install and HKLM for a machine-wide
; one (set by wails.setShellContext).

!define KATMUSIC_PROGID_AUDIO    "katMusic.Audio"
!define KATMUSIC_PROGID_PLAYLIST "katMusic.Playlist"
!define KATMUSIC_CAPS            "Software\katMusic\Capabilities"
!define KATMUSIC_APPKEY          "Software\Classes\Applications\${PRODUCT_EXECUTABLE}"

; One extension (without the dot) for a ProgID.
!macro _katmusic.assocExt EXT PROGID
    WriteRegStr SHELL_CONTEXT "Software\Classes\.${EXT}\OpenWithProgids" "${PROGID}" ""
    WriteRegStr SHELL_CONTEXT "${KATMUSIC_APPKEY}\SupportedTypes" ".${EXT}" ""
    WriteRegStr SHELL_CONTEXT "${KATMUSIC_CAPS}\FileAssociations" ".${EXT}" "${PROGID}"
!macroend

!macro _katmusic.unassocExt EXT PROGID
    DeleteRegValue SHELL_CONTEXT "Software\Classes\.${EXT}\OpenWithProgids" "${PROGID}"
    ; drop the keys only if nothing else is left in them
    DeleteRegKey /ifempty SHELL_CONTEXT "Software\Classes\.${EXT}\OpenWithProgids"
    DeleteRegKey /ifempty SHELL_CONTEXT "Software\Classes\.${EXT}"
!macroend

; The audio types match meta.Extensions (internal/meta/meta.go), except .mp4,
; which is usually video.
!macro _katmusic.eachType MACRO
    !insertmacro ${MACRO} "mp3"  "${KATMUSIC_PROGID_AUDIO}"
    !insertmacro ${MACRO} "flac" "${KATMUSIC_PROGID_AUDIO}"
    !insertmacro ${MACRO} "ogg"  "${KATMUSIC_PROGID_AUDIO}"
    !insertmacro ${MACRO} "oga"  "${KATMUSIC_PROGID_AUDIO}"
    !insertmacro ${MACRO} "opus" "${KATMUSIC_PROGID_AUDIO}"
    !insertmacro ${MACRO} "m4a"  "${KATMUSIC_PROGID_AUDIO}"
    !insertmacro ${MACRO} "m4b"  "${KATMUSIC_PROGID_AUDIO}"
    !insertmacro ${MACRO} "aac"  "${KATMUSIC_PROGID_AUDIO}"
    !insertmacro ${MACRO} "wav"  "${KATMUSIC_PROGID_AUDIO}"
    !insertmacro ${MACRO} "wma"  "${KATMUSIC_PROGID_AUDIO}"
    !insertmacro ${MACRO} "aiff" "${KATMUSIC_PROGID_AUDIO}"
    !insertmacro ${MACRO} "aif"  "${KATMUSIC_PROGID_AUDIO}"
    !insertmacro ${MACRO} "ape"  "${KATMUSIC_PROGID_AUDIO}"
    !insertmacro ${MACRO} "wv"   "${KATMUSIC_PROGID_AUDIO}"
    !insertmacro ${MACRO} "mka"  "${KATMUSIC_PROGID_AUDIO}"
    !insertmacro ${MACRO} "m3u"  "${KATMUSIC_PROGID_PLAYLIST}"
    !insertmacro ${MACRO} "m3u8" "${KATMUSIC_PROGID_PLAYLIST}"
!macroend

!macro _katmusic.progid PROGID DESCRIPTION
    WriteRegStr SHELL_CONTEXT "Software\Classes\${PROGID}" "" "${DESCRIPTION}"
    WriteRegStr SHELL_CONTEXT "Software\Classes\${PROGID}\DefaultIcon" "" "$INSTDIR\${PRODUCT_EXECUTABLE},0"
    WriteRegStr SHELL_CONTEXT "Software\Classes\${PROGID}\shell" "" "open"
    WriteRegStr SHELL_CONTEXT "Software\Classes\${PROGID}\shell\open" "" "Play with ${INFO_PRODUCTNAME}"
    WriteRegStr SHELL_CONTEXT "Software\Classes\${PROGID}\shell\open\command" "" '"$INSTDIR\${PRODUCT_EXECUTABLE}" "%1"'
!macroend

!macro katmusic.associate
    !insertmacro _katmusic.progid "${KATMUSIC_PROGID_AUDIO}" "Audio file"
    !insertmacro _katmusic.progid "${KATMUSIC_PROGID_PLAYLIST}" "Playlist"

    ; how "Open with" names and starts katMusic
    WriteRegStr SHELL_CONTEXT "${KATMUSIC_APPKEY}" "FriendlyAppName" "${INFO_PRODUCTNAME}"
    WriteRegStr SHELL_CONTEXT "${KATMUSIC_APPKEY}\DefaultIcon" "" "$INSTDIR\${PRODUCT_EXECUTABLE},0"
    WriteRegStr SHELL_CONTEXT "${KATMUSIC_APPKEY}\shell\open\command" "" '"$INSTDIR\${PRODUCT_EXECUTABLE}" "%1"'

    ; Default apps
    WriteRegStr SHELL_CONTEXT "${KATMUSIC_CAPS}" "ApplicationName" "${INFO_PRODUCTNAME}"
    WriteRegStr SHELL_CONTEXT "${KATMUSIC_CAPS}" "ApplicationDescription" "Music and audiobook player with a floating mini bar"
    WriteRegStr SHELL_CONTEXT "${KATMUSIC_CAPS}" "ApplicationIcon" "$INSTDIR\${PRODUCT_EXECUTABLE},0"
    WriteRegStr SHELL_CONTEXT "Software\RegisteredApplications" "${INFO_PRODUCTNAME}" "${KATMUSIC_CAPS}"

    !insertmacro _katmusic.eachType _katmusic.assocExt

    ; tell Explorer the associations changed (SHCNE_ASSOCCHANGED)
    System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
!macroend

!macro katmusic.unassociate
    !insertmacro _katmusic.eachType _katmusic.unassocExt

    DeleteRegValue SHELL_CONTEXT "Software\RegisteredApplications" "${INFO_PRODUCTNAME}"
    DeleteRegKey SHELL_CONTEXT "Software\katMusic"
    DeleteRegKey SHELL_CONTEXT "${KATMUSIC_APPKEY}"
    DeleteRegKey SHELL_CONTEXT "Software\Classes\${KATMUSIC_PROGID_AUDIO}"
    DeleteRegKey SHELL_CONTEXT "Software\Classes\${KATMUSIC_PROGID_PLAYLIST}"

    System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
!macroend

; Closes a running katMusic so its files can be replaced or removed (upgrades
; through winget run while the app may be open). Asks it to close first, the
; way Alt-F4 would, so it saves its session; forces it after ~5 s, and gives
; up with an error if it's still running ~5 s after that.
;
; Only the current user's katMusic is closed, never other users' sessions.
; System tools are called by full path, so another find.exe or tasklist.exe
; earlier in PATH (MSYS2, Cygwin) can't change the result.

; Sets $0 to 0 while the current user's katMusic is running ($1 = user name).
!macro _katmusic.isRunning
    nsExec::Exec '"$SYSDIR\cmd.exe" /d /c ""$SYSDIR\tasklist.exe" /NH /FI "IMAGENAME eq ${PRODUCT_EXECUTABLE}" /FI "USERNAME eq $1" | "$SYSDIR\find.exe" /I "${PRODUCT_EXECUTABLE}""'
    Pop $0
!macroend

; Polls up to ~5 s for katMusic to exit; $0 stays 0 if it's still running.
!macro _katmusic.waitExit
    StrCpy $2 0
    ${Do}
        !insertmacro _katmusic.isRunning
        ${If} $0 != 0
        ${OrIf} $2 >= 10
            ${Break}
        ${EndIf}
        Sleep 500
        IntOp $2 $2 + 1
    ${Loop}
!macroend

!macro katmusic.closeRunning
    Push $0
    Push $1
    Push $2
    ReadEnvStr $1 USERNAME
    !insertmacro _katmusic.isRunning
    ${If} $0 == 0
        DetailPrint "Closing ${INFO_PRODUCTNAME}…"
        nsExec::Exec '"$SYSDIR\taskkill.exe" /FI "IMAGENAME eq ${PRODUCT_EXECUTABLE}" /FI "USERNAME eq $1"'
        Pop $0
        !insertmacro _katmusic.waitExit
        ${If} $0 == 0
            nsExec::Exec '"$SYSDIR\taskkill.exe" /F /FI "IMAGENAME eq ${PRODUCT_EXECUTABLE}" /FI "USERNAME eq $1"'
            Pop $0
            !insertmacro _katmusic.waitExit
            ${If} $0 == 0
                MessageBox MB_OK|MB_ICONSTOP "${INFO_PRODUCTNAME} is still running and couldn't be closed. Close it, then run this again." /SD IDOK
                SetErrorLevel 1
                Abort
            ${EndIf}
        ${EndIf}
    ${EndIf}
    Pop $2
    Pop $1
    Pop $0
!macroend
