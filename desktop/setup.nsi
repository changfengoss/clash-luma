; Luma desktop, per-user installer. The optional OS service belongs to the
; app's separate, explicitly elevated service manager.
Unicode True
RequestExecutionLevel user
!include "MUI2.nsh"
!include "x64.nsh"
!include "LogicLib.nsh"
!ifndef LUMA_EXE
  !define LUMA_EXE "..\build\desktop\windows\Luma.exe"
!endif
!ifdef PUBLISHER
  !uninstfinalize 'signtool.exe sign /sha1 "${PUBLISHER}" /fd SHA256 /tr "${TIMESTAMP_URL}" /td SHA256 "%1"' = 0
  !uninstfinalize 'signtool.exe verify /pa "%1"' = 0
!endif
!define UninstallKey "Software\Microsoft\Windows\CurrentVersion\Uninstall\LumaDesktop"
!define RunKey "Software\Microsoft\Windows\CurrentVersion\Run"
Name "Luma ${VERSION}"
OutFile "${OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\Luma"
SetCompressor /SOLID lzma
SetCompressorDictSize 32
ShowInstDetails show
ShowUninstDetails show
VIProductVersion "${FILEVERSION}"
VIAddVersionKey /LANG=2052 "ProductName" "Luma"
VIAddVersionKey /LANG=2052 "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=2052 "FileDescription" "Luma 安装向导"
VIAddVersionKey /LANG=2052 "FileVersion" "${FILEVERSION}"
VIAddVersionKey /LANG=2052 "LegalCopyright" "Luma contributors · GPL-3.0"
VIAddVersionKey /LANG=1033 "ProductName" "Luma"
VIAddVersionKey /LANG=1033 "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=1033 "FileDescription" "Luma Setup"
VIAddVersionKey /LANG=1033 "FileVersion" "${FILEVERSION}"
VIAddVersionKey /LANG=1033 "LegalCopyright" "Luma contributors · GPL-3.0"
!define MUI_ICON "Luma.ico"
!define MUI_UNICON "Luma.ico"
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "$(WelcomeTitle)"
!define MUI_WELCOMEPAGE_TEXT "$(WelcomeBody)"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "..\LICENSE"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\Luma.exe"
!define MUI_FINISHPAGE_RUN_NOTCHECKED
!define MUI_FINISHPAGE_RUN_TEXT "$(LaunchApp)"
!insertmacro MUI_PAGE_FINISH
!define MUI_WELCOMEPAGE_TEXT "$(RemoveBody)"
!insertmacro MUI_UNPAGE_WELCOME
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_UNPAGE_FINISH
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "SimpChinese"

LangString WelcomeTitle ${LANG_ENGLISH} "Welcome to Luma ${VERSION} Setup"
LangString WelcomeTitle ${LANG_SIMPCHINESE} "欢迎安装 Luma ${VERSION}"
LangString WelcomeBody ${LANG_ENGLISH} "This installs Luma for your Windows account.$\r$\n$\r$\nBefore upgrading, quit Luma from the system tray. Your profiles and preferences will be kept.$\r$\n$\r$\nRequires Windows 10 or 11 (64-bit) and Microsoft Edge WebView2 Runtime. Setup will leave the system proxy unchanged and skip TUN service installation."
LangString WelcomeBody ${LANG_SIMPCHINESE} "将为当前用户安装 Luma 桌面客户端。$\r$\n$\r$\n升级前，请从托盘完全退出旧版 Luma。已有的订阅和偏好设置会保留。$\r$\n$\r$\n需要 Windows 10/11 x64 和 Microsoft Edge WebView2 运行时。安装向导不会启用系统代理或安装 TUN 服务。"
LangString LaunchApp ${LANG_ENGLISH} "Open Luma"
LangString LaunchApp ${LANG_SIMPCHINESE} "打开 Luma"
LangString RemoveBody ${LANG_ENGLISH} "Before uninstalling, remove the TUN service in Settings if you no longer need it, then quit Luma from the system tray.$\r$\n$\r$\nYour subscriptions, configuration folder and any separately installed system service will be kept."
LangString RemoveBody ${LANG_SIMPCHINESE} "卸载前，请在偏好设置中移除不再使用的 TUN 常驻服务，再从托盘退出 Luma。$\r$\n$\r$\n卸载将保留订阅与配置目录。独立安装的系统服务不会自动移除。"
LangString Need64 ${LANG_ENGLISH} "This version requires 64-bit Windows."
LangString Need64 ${LANG_SIMPCHINESE} "此版本需要 64 位 Windows。"
LangString QuitFirst ${LANG_ENGLISH} "Quit Luma from the system tray and check write access to the installation folder."
LangString QuitFirst ${LANG_SIMPCHINESE} "请从托盘退出正在运行的 Luma，并检查安装目录写入权限。"
LangString AppFiles ${LANG_ENGLISH} "Luma desktop client (required)"
LangString AppFiles ${LANG_SIMPCHINESE} "Luma 桌面客户端（必选）"
LangString StageError ${LANG_ENGLISH} "Could not create a temporary installation file. Check folder permissions and free disk space."
LangString StageError ${LANG_SIMPCHINESE} "无法创建安装暂存文件，请检查目录权限和可用空间。"
LangString ReplaceError ${LANG_ENGLISH} "Could not replace Luma. Your previous version was kept. Quit it completely and check free disk space."
LangString ReplaceError ${LANG_SIMPCHINESE} "无法替换 Luma，原程序已保留。请完全退出旧版并检查磁盘空间。"
LangString ShortcutName ${LANG_ENGLISH} "Desktop shortcut"
LangString ShortcutName ${LANG_SIMPCHINESE} "桌面快捷方式"
LangString PendingProxy ${LANG_ENGLISH} "System proxy recovery is pending. We recommend canceling, reopening Luma and quitting normally to restore network settings. Uninstall anyway?"
LangString PendingProxy ${LANG_SIMPCHINESE} "检测到未完成的系统代理恢复。建议先退出卸载，重新打开 Luma 并正常退出，确认系统网络已恢复。仍要卸载吗？"
LangString ServiceFound ${LANG_ENGLISH} "The Luma TUN service is still installed. We recommend removing it in Settings first. Continue uninstalling and keep the service?"
LangString ServiceFound ${LANG_SIMPCHINESE} "检测到 Luma TUN 常驻服务。卸载客户端会保留该服务。建议先在偏好设置中移除它。仍要继续卸载并保留服务吗？"

; Use the saved UI language during upgrades and removal. On a first
; installation, keep NSIS's Windows language selection.
!macro UseLumaLanguage
  SetShellVarContext current
  ClearErrors
  FileOpen $0 "$APPDATA\Luma\ui-language" r
  ${IfNot} ${Errors}
    FileRead $0 $1 3
    FileClose $0
    ${If} $1 == "zh"
      StrCpy $LANGUAGE ${LANG_SIMPCHINESE}
    ${ElseIf} $1 == "en"
      StrCpy $LANGUAGE ${LANG_ENGLISH}
    ${EndIf}
  ${EndIf}
  ClearErrors
!macroend

Function un.onInit
  !insertmacro UseLumaLanguage
FunctionEnd

Function .onInit
  !insertmacro UseLumaLanguage
  ${IfNot} ${RunningX64}
    MessageBox MB_OK|MB_ICONSTOP "$(Need64)"
    Abort
  ${EndIf}
  SetRegView 64
  SetShellVarContext current
  ReadRegStr $0 HKCU "${UninstallKey}" "InstallLocation"
  ${If} $0 != ""
    StrCpy $INSTDIR $0
  ${EndIf}
FunctionEnd

!macro EnsureStopped
  ${If} ${FileExists} "$INSTDIR\Luma.exe"
    ClearErrors
    FileOpen $0 "$INSTDIR\Luma.exe" a
    ${If} ${Errors}
      MessageBox MB_OK|MB_ICONSTOP "$(QuitFirst)" /SD IDOK
      Abort
    ${EndIf}
    FileClose $0
  ${EndIf}
!macroend

Section "$(AppFiles)" Main
  SectionIn RO
  !insertmacro EnsureStopped
  SetOutPath "$INSTDIR"
  ; Stage on the same volume before replacing the previous executable.
  ; The old client remains usable if extraction or replacement fails.
  ClearErrors
  GetTempFileName $9 "$INSTDIR"
  ${If} ${Errors}
    MessageBox MB_OK|MB_ICONSTOP "$(StageError)" /SD IDOK
    Abort
  ${EndIf}
  SetOverwrite on
  ClearErrors
  File "/oname=$9" "${LUMA_EXE}"
  IfErrors replaceFailed
  StrCpy $8 0
  System::Call 'kernel32::MoveFileExW(w r9, w "$INSTDIR\Luma.exe", i 0x9) i.r8'
  StrCmp $8 0 replaceFailed replaceReady
  replaceFailed:
    Delete "$9"
    MessageBox MB_OK|MB_ICONSTOP "$(ReplaceError)" /SD IDOK
    Abort
  replaceReady:
  SetOutPath "$INSTDIR\Luma-docs"
  File "..\README.md"
  File "..\LICENSE"
  File "THIRD_PARTY_NOTICES.txt"
  File /oname=Luma-source.zip "${SOURCE}"
  SetOutPath "$INSTDIR"
  WriteUninstaller "$INSTDIR\Uninstall-Luma.exe"
  ReadRegStr $1 HKCR "luma\shell\open\command" ""
  ${If} $1 == ""
    WriteRegStr HKCU "Software\Classes\luma" "" "URL:Luma"
    WriteRegStr HKCU "Software\Classes\luma" "URL Protocol" ""
    WriteRegStr HKCU "Software\Classes\luma\shell\open\command" "" '"$INSTDIR\Luma.exe" -import "%1"'
  ${EndIf}
  ReadRegStr $1 HKCR "clash\shell\open\command" ""
  ${If} $1 == ""
    WriteRegStr HKCU "Software\Classes\clash" "" "URL:Luma"
    WriteRegStr HKCU "Software\Classes\clash" "URL Protocol" ""
    WriteRegStr HKCU "Software\Classes\clash\shell\open\command" "" '"$INSTDIR\Luma.exe" -import "%1"'
  ${EndIf}
  CreateShortcut "$SMPROGRAMS\Luma.lnk" "$INSTDIR\Luma.exe"
  WriteRegStr HKCU "${UninstallKey}" "DisplayName" "Luma"
  WriteRegStr HKCU "${UninstallKey}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UninstallKey}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UninstallKey}" "DisplayIcon" "$INSTDIR\Luma.exe"
  WriteRegStr HKCU "${UninstallKey}" "UninstallString" '"$INSTDIR\Uninstall-Luma.exe"'
  WriteRegDWORD HKCU "${UninstallKey}" "NoModify" 1
  WriteRegDWORD HKCU "${UninstallKey}" "NoRepair" 1
SectionEnd

Section /o "$(ShortcutName)" Shortcut
  CreateShortcut "$DESKTOP\Luma.lnk" "$INSTDIR\Luma.exe"
  WriteRegDWORD HKCU "${UninstallKey}" "DesktopShortcut" 1
SectionEnd

Section "Uninstall"
  SetRegView 64
  SetShellVarContext current
  !insertmacro EnsureStopped
  ; Never edit proxy settings or delete the recovery record on uninstall.
  ${If} ${FileExists} "$APPDATA\Luma\proxy-restore.json"
    MessageBox MB_YESNO|MB_ICONEXCLAMATION|MB_DEFBUTTON2 "$(PendingProxy)" /SD IDNO IDYES keepRecord
    Abort
    keepRecord:
  ${EndIf}
  ReadRegStr $2 HKLM "SYSTEM\CurrentControlSet\Services\LumaTUN" "ImagePath"
  ${If} $2 != ""
    MessageBox MB_YESNO|MB_ICONEXCLAMATION|MB_DEFBUTTON2 "$(ServiceFound)" /SD IDYES IDYES keepService
    Abort
    keepService:
  ${EndIf}
  ReadRegStr $0 HKCU "${UninstallKey}" "InstallLocation"
  ${If} $0 == "$INSTDIR"
    ReadRegDWORD $1 HKCU "${UninstallKey}" "DesktopShortcut"
    ${If} $1 == 1
      Delete "$DESKTOP\Luma.lnk"
    ${EndIf}
    Delete "$SMPROGRAMS\Luma.lnk"
    DeleteRegKey HKCU "${UninstallKey}"
  ${EndIf}
  ReadRegStr $1 HKCU "${RunKey}" "Luma Desktop"
  ${If} $1 == '"$INSTDIR\Luma.exe"'
    DeleteRegValue HKCU "${RunKey}" "Luma Desktop"
  ${EndIf}
  ReadRegStr $1 HKCU "Software\Classes\luma\shell\open\command" ""
  ${If} $1 == '"$INSTDIR\Luma.exe" -import "%1"'
    DeleteRegKey HKCU "Software\Classes\luma"
  ${EndIf}
  ReadRegStr $1 HKCU "Software\Classes\clash\shell\open\command" ""
  ${If} $1 == '"$INSTDIR\Luma.exe" -import "%1"'
    DeleteRegKey HKCU "Software\Classes\clash"
  ${EndIf}
  Delete "$INSTDIR\Luma.exe"
  Delete "$INSTDIR\Luma-docs\README.md"
  Delete "$INSTDIR\Luma-docs\LICENSE"
  Delete "$INSTDIR\Luma-docs\THIRD_PARTY_NOTICES.txt"
  Delete "$INSTDIR\Luma-docs\Luma-source.zip"
  RMDir "$INSTDIR\Luma-docs"
  Delete "$INSTDIR\Uninstall-Luma.exe"
  RMDir "$INSTDIR"
SectionEnd
