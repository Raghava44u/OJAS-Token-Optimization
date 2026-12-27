#ifndef Version
  #define Version "1.0.0"
#endif
#ifndef BinaryPath
  #define BinaryPath "..\..\dist\ojas-windows-amd64.exe"
#endif

[Setup]
AppId=OJAS-Layer
AppName=OJAS-Layer
AppVersion={#Version}
DefaultDirName={localappdata}\Programs\OJAS-Layer
DefaultGroupName=OJAS-Layer
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
OutputDir=..\..\dist
OutputBaseFilename=OJAS-Layer-{#Version}-windows-x64-setup
Compression=lzma2
SolidCompression=yes

[Files]
Source: "{#BinaryPath}"; DestDir: "{app}"; DestName: "ojas.exe"; Flags: ignoreversion
Source: "open-ojas.vbs"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{userprograms}\OJAS-Layer"; Filename: "{sys}\wscript.exe"; Parameters: """{app}\open-ojas.vbs"""

[Run]
Filename: "{sys}\wscript.exe"; Parameters: """{app}\open-ojas.vbs"""; Description: "Open OJAS-Layer"; Flags: nowait postinstall skipifsilent

[UninstallRun]
Filename: "{app}\ojas.exe"; Parameters: "uninstall"; Flags: runhidden; RunOnceId: "DisconnectOJAS"
