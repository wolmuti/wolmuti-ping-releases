; Wolmuti Ping - installer Windows, per il solo utente: non chiede i permessi di amministratore.
Unicode true
!include MUI2.nsh
!include LogicLib.nsh
!include FileFunc.nsh
!include x64.nsh
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\UniversalPing"
Name "Wolmuti Ping BETA"
OutFile "${OUT}"
InstallDir "$LOCALAPPDATA\Programs\Wolmuti Ping"
InstallDirRegKey HKCU "${KEY}" "InstallLocation"
RequestExecutionLevel user
SetCompressor /SOLID lzma
BrandingText "Wolmuti Ping BETA"
VIProductVersion "${VI}"
VIAddVersionKey /LANG=1033 ProductName "Wolmuti Ping"
VIAddVersionKey /LANG=1033 CompanyName "wolmuti"
VIAddVersionKey /LANG=1033 LegalCopyright "(c) 2026 wolmuti"
VIAddVersionKey /LANG=1033 FileDescription "Wolmuti Ping BETA"
VIAddVersionKey /LANG=1033 FileVersion "${VERSION}"
VIAddVersionKey /LANG=1033 ProductVersion "${VERSION}"
!define MUI_ICON "${RES}\icon.ico"
!define MUI_UNICON "${RES}\icon.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "${RES}\side.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "${RES}\side.bmp"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\WolmutiPing.exe"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "$(LIC)"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Italian"
!insertmacro MUI_LANGUAGE "French"
!insertmacro MUI_LANGUAGE "Portuguese"
!insertmacro MUI_LANGUAGE "Spanish"
!insertmacro MUI_RESERVEFILE_LANGDLL
LicenseLangString LIC ${LANG_ENGLISH} "${LIC}\EN.txt"
LicenseLangString LIC ${LANG_ITALIAN} "${LIC}\IT.txt"
LicenseLangString LIC ${LANG_FRENCH} "${LIC}\FR.txt"
LicenseLangString LIC ${LANG_PORTUGUESE} "${LIC}\PT.txt"
LicenseLangString LIC ${LANG_SPANISH} "${LIC}\ES.txt"
LangString RUNNING ${LANG_ENGLISH} "Wolmuti Ping is running. Close it with Quit, then press Retry."
LangString RUNNING ${LANG_ITALIAN} "Wolmuti Ping è aperto. Chiudilo con Esci, poi premi Riprova."
LangString RUNNING ${LANG_FRENCH} "Wolmuti Ping est ouvert. Ferme-le avec Quitter, puis appuie sur Réessayer."
LangString RUNNING ${LANG_PORTUGUESE} "O Wolmuti Ping está aberto. Fecha-o com Sair e depois prime Repetir."
LangString RUNNING ${LANG_SPANISH} "Wolmuti Ping está abierto. Ciérralo con Salir y pulsa Reintentar."
LangString KEEP ${LANG_ENGLISH} "Also delete your addresses, logs and settings? This cannot be undone."
LangString KEEP ${LANG_ITALIAN} "Vuoi cancellare anche indirizzi, registri e impostazioni? Non si può annullare."
LangString KEEP ${LANG_FRENCH} "Supprimer aussi tes adresses, journaux et paramètres ? Cette action est irréversible."
LangString KEEP ${LANG_PORTUGUESE} "Apagar também os teus endereços, registos e definições? Não é possível anular."
LangString KEEP ${LANG_SPANISH} "¿Borrar también tus direcciones, registros y ajustes? No se puede deshacer."
LangString WRONG ${LANG_ENGLISH} "This file is for computers with an ARM processor. Download the x64 version from wolmuti.com."
LangString WRONG ${LANG_ITALIAN} "Questo file è per i computer con processore ARM. Scarica la versione x64 da wolmuti.com."
LangString WRONG ${LANG_FRENCH} "Ce fichier est destiné aux ordinateurs avec un processeur ARM. Télécharge la version x64 sur wolmuti.com."
LangString WRONG ${LANG_PORTUGUESE} "Este ficheiro é para computadores com processador ARM. Descarrega a versão x64 em wolmuti.com."
LangString WRONG ${LANG_SPANISH} "Este archivo es para ordenadores con procesador ARM. Descarga la versión x64 en wolmuti.com."
LangString BETTER ${LANG_ENGLISH} "This computer has an ARM processor: the arm64 version on wolmuti.com works better. Continue anyway?"
LangString BETTER ${LANG_ITALIAN} "Questo computer ha un processore ARM: la versione arm64 su wolmuti.com funziona meglio. Vuoi continuare lo stesso?"
LangString BETTER ${LANG_FRENCH} "Cet ordinateur a un processeur ARM : la version arm64 sur wolmuti.com fonctionne mieux. Continuer quand même ?"
LangString BETTER ${LANG_PORTUGUESE} "Este computador tem um processador ARM: a versão arm64 em wolmuti.com funciona melhor. Continuar mesmo assim?"
LangString BETTER ${LANG_SPANISH} "Este ordenador tiene un procesador ARM: la versión arm64 de wolmuti.com funciona mejor. ¿Continuar de todos modos?"
LangString FAILED ${LANG_ENGLISH} "The files could not be copied. The previous version is still there. Free some disk space and try again."
LangString FAILED ${LANG_ITALIAN} "Non è stato possibile copiare i file. La versione precedente è rimasta al suo posto. Libera spazio sul disco e riprova."
LangString FAILED ${LANG_FRENCH} "Les fichiers n’ont pas pu être copiés. La version précédente est toujours là. Libère de l’espace disque et réessaie."
LangString FAILED ${LANG_PORTUGUESE} "Não foi possível copiar os ficheiros. A versão anterior continua instalada. Liberta espaço no disco e tenta de novo."
LangString FAILED ${LANG_SPANISH} "No se han podido copiar los archivos. La versión anterior sigue instalada. Libera espacio en el disco e inténtalo de nuevo."
Var UPD
; aspetta che il programma aperto (col nome nuovo o con quello di prima) si chiuda
!macro WAITCLOSE un
Function ${un}WaitClose
  StrCpy $1 0
  again:
  StrCpy $2 "$INSTDIR\WolmutiPing.exe"
  IfFileExists $2 0 second
  ClearErrors
  FileOpen $0 $2 a
  IfErrors busy
  FileClose $0
  second:
  StrCpy $2 "$INSTDIR\UniversalPing.exe"
  IfFileExists $2 0 free
  ClearErrors
  FileOpen $0 $2 a
  IfErrors busy
  FileClose $0
  Goto free
  busy:
  IntOp $1 $1 + 1
  Sleep 500
  ${If} $1 < 40
    IfSilent again
    ${If} $1 < 4
      Goto again
    ${EndIf}
  ${EndIf}
  MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(RUNNING)" /SD IDCANCEL IDRETRY retry
  SetErrorLevel 2
  Quit
  retry:
  StrCpy $1 0
  Goto again
  free:
FunctionEnd
!macroend
!insertmacro WAITCLOSE ""
!insertmacro WAITCLOSE "un."
!macro OLDFILES
  Delete "$INSTDIR\UniversalPing.exe"
  Delete "$INSTDIR\Manuale-Universal-Ping-BETA-ITA.pdf"
  Delete "$INSTDIR\User-Guide-Universal-Ping-BETA-ENG.pdf"
  Delete "$INSTDIR\Wolmuti-Ping-*.pdf"
  Delete "$SMPROGRAMS\Universal Ping.lnk"
!macroend
Function .onInit
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/UPDATE" $UPD
  ${If} ${Errors}
    StrCpy $UPD "no"
  ${Else}
    StrCpy $UPD "yes"
  ${EndIf}
!if "${ARCH}" == "arm64"
  ${IfNot} ${IsNativeARM64}
    MessageBox MB_OK|MB_ICONSTOP "$(WRONG)" /SD IDOK
    SetErrorLevel 3
    Quit
  ${EndIf}
!else
  ${If} ${IsNativeARM64}
    MessageBox MB_YESNO|MB_ICONQUESTION "$(BETTER)" /SD IDYES IDYES +2
    Quit
  ${EndIf}
!endif
FunctionEnd
Section
  Call WaitClose
  SetOutPath "$INSTDIR"
  ; la versione installata resta da parte finché la copia non è riuscita
  Delete "$INSTDIR\*.old"
  Rename "$INSTDIR\WolmutiPing.exe" "$INSTDIR\WolmutiPing.exe.old"
  Rename "$INSTDIR\uping.exe" "$INSTDIR\uping.exe.old"
  ClearErrors
  SetOverwrite try
  File "${SRC}\WolmutiPing.exe"
  File "${SRC}\uping.exe"
  ${If} ${Errors}
    Delete "$INSTDIR\WolmutiPing.exe"
    Delete "$INSTDIR\uping.exe"
    Rename "$INSTDIR\WolmutiPing.exe.old" "$INSTDIR\WolmutiPing.exe"
    Rename "$INSTDIR\uping.exe.old" "$INSTDIR\uping.exe"
    MessageBox MB_OK|MB_ICONSTOP "$(FAILED)" /SD IDOK
    ${If} $UPD == "yes"
      IfFileExists "$INSTDIR\WolmutiPing.exe" 0 +3
      Exec '"$INSTDIR\WolmutiPing.exe"'
      Goto +2
      Exec '"$INSTDIR\UniversalPing.exe"'
    ${EndIf}
    SetErrorLevel 4
    Quit
  ${EndIf}
  Delete "$INSTDIR\*.old"
  IfFileExists "$DESKTOP\Universal Ping.lnk" 0 nodesk
  Delete "$DESKTOP\Universal Ping.lnk"
  CreateShortcut "$DESKTOP\Wolmuti Ping.lnk" "$INSTDIR\WolmutiPing.exe"
  nodesk:
  !insertmacro OLDFILES
  File "${SRC}\LICENZA-LICENSE.txt"
  File "${SRC}\THIRD-PARTY.txt"
  File "${SRC}\Wolmuti-Ping-*.pdf"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\Wolmuti Ping.lnk" "$INSTDIR\WolmutiPing.exe"
  ${If} $UPD == "no"
    CreateShortcut "$DESKTOP\Wolmuti Ping.lnk" "$INSTDIR\WolmutiPing.exe"
  ${EndIf}
  ; avvio con il computer: se era attivo punta al programma col nome nuovo
  ReadRegStr $0 HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "UniversalPing"
  ${If} $0 != ""
    WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "UniversalPing" '"$INSTDIR\WolmutiPing.exe" -background'
  ${EndIf}
  WriteRegStr HKCU "${KEY}" "DisplayName" "Wolmuti Ping BETA"
  WriteRegStr HKCU "${KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${KEY}" "Publisher" "wolmuti"
  WriteRegStr HKCU "${KEY}" "URLInfoAbout" "https://wolmuti.com"
  WriteRegStr HKCU "${KEY}" "DisplayIcon" "$INSTDIR\WolmutiPing.exe"
  WriteRegStr HKCU "${KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${KEY}" "NoRepair" 1
  ${If} $UPD == "yes"
    Exec '"$INSTDIR\WolmutiPing.exe" -after-update'
  ${EndIf}
SectionEnd
Section "Uninstall"
  Call un.WaitClose
  Delete "$INSTDIR\WolmutiPing.exe"
  Delete "$INSTDIR\uping.exe"
  Delete "$INSTDIR\*.old"
  Delete "$INSTDIR\LICENZA-LICENSE.txt"
  Delete "$INSTDIR\THIRD-PARTY.txt"
  !insertmacro OLDFILES
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\Wolmuti Ping.lnk"
  Delete "$DESKTOP\Wolmuti Ping.lnk"
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "UniversalPing"
  DeleteRegKey HKCU "${KEY}"
  MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "$(KEEP)" /SD IDNO IDNO done
  RMDir /r "$LOCALAPPDATA\Universal Ping"
  done:
SectionEnd
