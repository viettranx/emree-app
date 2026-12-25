; The installer for Windows: for one person, without the rights of an administrator. The app also runs it to update itself: setup.exe /S /UPDATE
; The new version is unpacked next to the old one and takes its place only when it is complete, so a failure leaves the old one as it was.
Unicode true
!include MUI2.nsh
!include FileFunc.nsh
!include LogicLib.nsh
Name "${NAME}"
OutFile "${SETUP}"
RequestExecutionLevel user
SetCompressor /SOLID lzma
InstallDir "$LOCALAPPDATA\Programs\${NAME}"
VIProductVersion "${VERSION}.0"
VIAddVersionKey /LANG=0 "ProductName" "${NAME}"
VIAddVersionKey /LANG=0 "FileDescription" "${NAME}"
VIAddVersionKey /LANG=0 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=0 "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=0 "LegalCopyright" "${PUBLISHER}"

!define APP "${NAME}.exe"
!define ENTRY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${ID}"
!define MUI_ICON "${ICON}"
!define MUI_UNICON "${ICON}"
!define MUI_FINISHPAGE_RUN "$INSTDIR\${APP}"
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Vietnamese"
!insertmacro MUI_LANGUAGE "English"

LangString CLOSE ${LANG_VIETNAMESE} "${NAME} đang mở. Bạn thoát app ở biểu tượng cạnh đồng hồ rồi bấm Thử lại nhé."
LangString CLOSE ${LANG_ENGLISH} "${NAME} is open. Quit it from the icon next to the clock, then choose Retry."
LangString FAILED ${LANG_VIETNAMESE} "Chưa cài được. Bạn kiểm tra ổ đĩa còn trống không rồi thử lại nhé."
LangString FAILED ${LANG_ENGLISH} "It could not be installed. Check that the disk has free space, then try again."

Var update

; A program that runs cannot be opened for writing. The app needs a moment to end, and a person may have to be asked.
!macro WAIT un
Function ${un}waitForEnd
  StrCpy $1 0
  again:
  ${IfNot} ${FileExists} "$INSTDIR\${APP}"
    Return
  ${EndIf}
  ClearErrors
  FileOpen $0 "$INSTDIR\${APP}" a
  ${IfNot} ${Errors}
    FileClose $0
    Return
  ${EndIf}
  IntOp $1 $1 + 1
  ${If} $1 < 80
  ${AndIf} ${Silent}
    Sleep 500
    Goto again
  ${EndIf}
  IfSilent stop
  MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(CLOSE)" IDRETRY again
  stop:
  SetErrorLevel 2
  Quit
FunctionEnd
!macroend
!insertmacro WAIT ""
!insertmacro WAIT "un."

Function .onInit
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/UPDATE" $1
  ${IfNot} ${Errors}
    StrCpy $update 1
  ${EndIf}
FunctionEnd

; Starts what is there now: the new version, or the old one after a failure.
Function startAgain
  ${If} $update == 1
  ${AndIf} ${FileExists} "$INSTDIR\${APP}"
    SetOutPath "$INSTDIR"
    Exec '"$INSTDIR\${APP}"'
  ${EndIf}
FunctionEnd

Function giveUp
  SetOutPath "$TEMP"
  RMDir /r "$INSTDIR.new"
  Call startAgain
  IfSilent +2
  MessageBox MB_OK|MB_ICONSTOP "$(FAILED)"
  SetErrorLevel 1
  Quit
FunctionEnd

Section
  Call waitForEnd
  RMDir /r "$INSTDIR.new"
  ClearErrors
  SetOverwrite on
  SetOutPath "$INSTDIR.new"
  File /r "${SOURCE}/*"
  WriteUninstaller "$INSTDIR.new\uninstall.exe"
  ${If} ${Errors}
    Call giveUp
  ${EndIf}
  SetOutPath "$TEMP" ; a folder in use cannot get another name
  RMDir /r "$INSTDIR.old"
  ${If} ${FileExists} "$INSTDIR\*.*"
    StrCpy $1 0
    ${Do} ; a scanner may still look at the old files for a moment
      ClearErrors
      Rename "$INSTDIR" "$INSTDIR.old"
      ${IfNot} ${Errors}
        ${ExitDo}
      ${EndIf}
      IntOp $1 $1 + 1
      ${If} $1 > 20
        Call giveUp
      ${EndIf}
      Sleep 500
    ${Loop}
  ${EndIf}
  ClearErrors
  Rename "$INSTDIR.new" "$INSTDIR"
  ${If} ${Errors}
    Rename "$INSTDIR.old" "$INSTDIR"
    Call giveUp
  ${EndIf}
  RMDir /r "$INSTDIR.old"

  CreateShortcut "$SMPROGRAMS\${NAME}.lnk" "$INSTDIR\${APP}"
  ${If} $update != 1
    CreateShortcut "$DESKTOP\${NAME}.lnk" "$INSTDIR\${APP}"
  ${EndIf}
  WriteRegStr HKCU "${ENTRY}" "DisplayName" "${NAME}"
  WriteRegStr HKCU "${ENTRY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${ENTRY}" "DisplayIcon" "$INSTDIR\${APP}"
  WriteRegStr HKCU "${ENTRY}" "Publisher" "${PUBLISHER}"
  WriteRegStr HKCU "${ENTRY}" "URLInfoAbout" "${HOME}"
  WriteRegStr HKCU "${ENTRY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${ENTRY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${ENTRY}" "NoModify" 1
  WriteRegDWORD HKCU "${ENTRY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  WriteRegDWORD HKCU "${ENTRY}" "EstimatedSize" $0
  Call startAgain
SectionEnd

; Models, chats and settings stay. The app itself deletes them, under "Data and storage".
Section Uninstall
  Call un.waitForEnd
  SetOutPath "$TEMP"
  Delete "$INSTDIR\${APP}"
  Delete "$INSTDIR\uninstall.exe"
  RMDir /r "$INSTDIR\engine"
  RMDir /r "$INSTDIR\speech"
  RMDir /r "$INSTDIR\licences"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\${NAME}.lnk"
  Delete "$DESKTOP\${NAME}.lnk"
  DeleteRegKey HKCU "${ENTRY}"
SectionEnd
