# Windows All-in-One installer

`MuteSync-Setup-Windows.exe` is a self-contained x64 Windows GUI executable. The installer UI uses native Win32 controls; it does not invoke PowerShell, .NET WinForms, WebView2, or any separately installed language runtime. The bundled Vencord Installer CLI is the official Vencord v1.5.2 release and its SHA256 is checked both during packaging and before execution.

Run the installer and choose Install, Update, Repair, or Uninstall. Confirm the Vencord installation and preset server using the checkboxes. Close Discord first. Existing custom Vencord user plugins are preserved by refusing to replace a build that contains them; the installer also makes a backup before replacing its own supported build. Repair and the backup restore instructions are in [INSTALLATION.md](../INSTALLATION.md).

The installer always appends diagnostics to `%TEMP%\MuteSync-Installer.log`. To enable verbose diagnostics, launch from Command Prompt or PowerShell with:

```powershell
& .\MuteSync-Setup-Windows.exe --debug
```

The log contains installer phases and errors. Do not send it publicly without reviewing it first. The installer does not record Discord credentials, tokens, passwords, invitation codes, or account identifiers.

Corresponding source is linked from `SOURCE.md` in the release: [Vencord `ff5810de5ac3`](https://github.com/Vendicated/Vencord/tree/ff5810de5ac334c912321d7528d6d923d28c2db5), [Vencord Installer `1852e8afc1db`](https://github.com/Vencord/Installer/tree/1852e8afc1dbfae3eea725581441719c92e3a7ec) and the Mute Sync plugin and setup source in this repository at the release tag. Their license notices stay with each project.

Vencord is an unofficial Discord modification. Discord can change its client and break compatibility. No clean Windows 10/11 install/update/repair/uninstall matrix or real-account Discord test is claimed until documented in `TEST_RESULTS.md`.
