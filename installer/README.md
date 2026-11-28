# Windows All-in-One installer

`MuteSync-Setup-Windows.exe` is a self-contained x64 Windows GUI executable. The installer UI uses native Win32 controls; it does not invoke PowerShell, .NET WinForms, WebView2, or any separately installed language runtime. The bundled Vencord Installer CLI is the official Vencord v1.5.2 release and its SHA256 is checked both during packaging and before execution.

Run the installer and choose Install, Update, Repair, or Uninstall. Confirm the Vencord installation and preset server using the checkboxes. Close Discord first. Existing custom Vencord user plugins are preserved by refusing to replace a build that contains them; the installer also makes a backup before replacing its own supported build. Repair and the backup restore instructions are in [INSTALLATION.md](../INSTALLATION.md).

The installer always appends diagnostics to `%TEMP%\MuteSync-Installer.log`. To enable verbose diagnostics, launch from Command Prompt or PowerShell with:

```powershell
& .\MuteSync-Setup-Windows.exe --debug
```

The log contains installer phases and errors. Do not send it publicly without reviewing it first. The installer does not record Discord credentials, tokens, passwords, invitation codes, or account identifiers.

For reproducible upstream source and licenses, see `MuteSync-Vencord-Source.tar.gz` in the release. It includes the pinned Vencord source, official Installer source, Mute Sync plugin source, and their license notices.

Vencord is an unofficial Discord modification. Discord can change its client and break compatibility. No clean Windows 10/11 install/update/repair/uninstall matrix or real-account Discord test is claimed until documented in `TEST_RESULTS.md`.
