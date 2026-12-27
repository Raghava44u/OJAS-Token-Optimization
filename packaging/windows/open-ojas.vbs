Set files = CreateObject("Scripting.FileSystemObject")
Set shell = CreateObject("WScript.Shell")
binary = files.BuildPath(files.GetParentFolderName(WScript.ScriptFullName), "ojas.exe")
shell.Run Chr(34) & binary & Chr(34) & " desktop", 0, False
