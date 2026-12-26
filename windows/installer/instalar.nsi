Target amd64-unicode
RequestExecutionLevel user
ManifestDPIAware true
Name "Privacy Box"
OutFile "..\..\entrega\PrivacyBox-0.1.6-beta-x64.exe"
InstallDir "$LOCALAPPDATA\PrivacyBox\0.1.6-beta"
Icon "..\ui\box.ico"
UninstallIcon "..\ui\box.ico"
SetCompressor zlib
ShowInstDetails nevershow
AutoCloseWindow true
!include x64.nsh
!define REG "Software\Microsoft\Windows\CurrentVersion\Uninstall\PrivacyBoxBeta"
LoadLanguageFile "${NSISDIR}\Contrib\Language files\PortugueseBR.nlf"
Page instfiles
UninstPage uninstConfirm
UninstPage instfiles

!macro CloseRunningPrivacyBox
  ; Stop any running PrivacyBox.exe (and its QEMU inside %LOCALAPPDATA%\PrivacyBox\)
  ; using native 64-bit installer + Win32_Process ExecutablePath so Windows releases
  ; file locks before overwriting or uninstalling.
  nsExec::Exec `powershell.exe -NoProfile -NonInteractive -WindowStyle Hidden -Command "$$d = (Join-Path $$env:LOCALAPPDATA PrivacyBox) + [char]92; Get-CimInstance Win32_Process -ErrorAction SilentlyContinue | Where-Object { ($$_.Name -eq 'PrivacyBox.exe' -or $$_.Name -eq 'qemu-system-x86_64.exe') -and $$_.ExecutablePath -and $$_.ExecutablePath.StartsWith($$d, [StringComparison]::OrdinalIgnoreCase) } | ForEach-Object { Stop-Process -Id $$_.ProcessId -Force -ErrorAction SilentlyContinue }; for ($$i=0; $$i -lt 30; $$i++) { if (-not (Get-CimInstance Win32_Process -ErrorAction SilentlyContinue | Where-Object { ($$_.Name -eq 'PrivacyBox.exe' -or $$_.Name -eq 'qemu-system-x86_64.exe') -and $$_.ExecutablePath -and $$_.ExecutablePath.StartsWith($$d, [StringComparison]::OrdinalIgnoreCase) })) { break }; Start-Sleep -Milliseconds 200 }"`
  Pop $0
  Sleep 600
!macroend

Function .onInit
 ${IfNot} ${RunningX64}
 MessageBox MB_OK "Esta versão exige Windows x64."
 Abort
 ${EndIf}
FunctionEnd

Section
 SetShellVarContext current
 !insertmacro CloseRunningPrivacyBox
 ; Remove previous beta versions under %LOCALAPPDATA%\PrivacyBox\ so upgrades do not accumulate hundreds of MB
 RMDir /r "$LOCALAPPDATA\PrivacyBox\0.1.4-beta"
 RMDir /r "$LOCALAPPDATA\PrivacyBox\0.1.5-beta"
 SetOutPath "$INSTDIR"
 SetOverwrite on
 AllowSkipFiles off
 File "..\build\PrivacyBox.exe"
 File "..\build\LEIA-ME.txt"
 File /r "..\build\runtime"
 File /r "..\build\avisos"
 WriteUninstaller "$INSTDIR\Desinstalar.exe"
 ; Sweep any orphan AppContainer profiles and 0.1.6+ temporary browser profiles left by forced termination
 nsExec::Exec '"$INSTDIR\PrivacyBox.exe" --limpar'
 Pop $0
 Delete "$SMPROGRAMS\Privacy Box Beta.lnk"
 CreateShortcut "$SMPROGRAMS\Privacy Box.lnk" "$INSTDIR\PrivacyBox.exe" "" "$INSTDIR\PrivacyBox.exe" 0
 CreateShortcut "$DESKTOP\Privacy Box.lnk" "$INSTDIR\PrivacyBox.exe" "" "$INSTDIR\PrivacyBox.exe" 0
 WriteRegStr HKCU "${REG}" "DisplayName" "Privacy Box"
 WriteRegStr HKCU "${REG}" "DisplayVersion" "0.1.6"
 WriteRegStr HKCU "${REG}" "DisplayIcon" "$INSTDIR\PrivacyBox.exe"
 WriteRegStr HKCU "${REG}" "UninstallString" '"$INSTDIR\Desinstalar.exe"'
 WriteRegDWORD HKCU "${REG}" "NoModify" 1
 WriteRegDWORD HKCU "${REG}" "NoRepair" 1
 IfSilent +2 0
 Exec '"$INSTDIR\PrivacyBox.exe"'
SectionEnd

Section "Uninstall"
 SetShellVarContext current
 !insertmacro CloseRunningPrivacyBox
 nsExec::Exec '"$INSTDIR\PrivacyBox.exe" --limpar'
 Pop $0
 Delete "$DESKTOP\Privacy Box.lnk"
 Delete "$SMPROGRAMS\Privacy Box.lnk"
 Delete "$SMPROGRAMS\Privacy Box Beta.lnk"
 DeleteRegKey HKCU "${REG}"
 Delete "$INSTDIR\runtime\guest.cpio.tmp"
 Delete "$INSTDIR\runtime\guest.cpio.bak"
 Delete "$INSTDIR\runtime\opencode-version.txt.tmp"
 Delete "$INSTDIR\runtime\.models.json.tmp"
 Delete "$INSTDIR\runtime\.opencode.tar.gz.tmp"
 Delete "$INSTDIR\runtime\.opencode.bin.tmp"
 !include "..\build\remover.nsh"
 Delete "$INSTDIR\Desinstalar.exe"
 RMDir "$INSTDIR\runtime"
 RMDir "$INSTDIR"
 RMDir "$LOCALAPPDATA\PrivacyBox"
SectionEnd
