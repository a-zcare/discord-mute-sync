Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
$form = New-Object Windows.Forms.Form
$form.Text = 'MuteSync Setup'
$form.StartPosition = 'CenterScreen'
$form.ClientSize = New-Object Drawing.Size(624, 315)
$form.FormBorderStyle = 'FixedDialog'
$form.MaximizeBox = $false
$title = New-Object Windows.Forms.Label
$title.Text = 'Discord Mute Sync | v0.1.0-alpha.3'
$title.Font = New-Object Drawing.Font('Segoe UI', 15)
$title.SetBounds(18, 14, 580, 34)
$form.Controls.Add($title)
$instructions = New-Object Windows.Forms.Label
$instructions.Text = "Close all Discord windows from the system tray before continuing.`r`nЗакройте Discord через системный трей перед продолжением.`r`n`r`nInstall, update, repair or restore the previous Vencord build.`r`nУстановите, обновите, восстановите или удалите сборку MuteSync.`r`n`r`nAfter signing in on the dashboard, use your invitation to join friends.`r`nПосле входа на сайт подключитесь к friends по приглашению."
$instructions.SetBounds(20, 58, 585, 130)
$form.Controls.Add($instructions)
$vencord = New-Object Windows.Forms.CheckBox
$vencord.Text = 'Allow bundled Vencord installation / Разрешить установку Vencord'
$vencord.SetBounds(20, 186, 585, 25)
$form.Controls.Add($vencord)
$server = New-Object Windows.Forms.CheckBox
$server.Text = 'Allow https://az-mutesync.duckdns.org (friends) / Разрешить сервер'
$server.SetBounds(20, 217, 585, 25)
$form.Controls.Add($server)
$actions = @('Install','Update','Repair','Uninstall')
for ($i = 0; $i -lt $actions.Count; $i++) {
    $button = New-Object Windows.Forms.Button
    $button.Text = $actions[$i]
    $button.SetBounds((20 + 148 * $i), 263, 137, 34)
    $button.Add_Click({
        param($sender, $event)
        $script:selection = $sender.Text.ToLowerInvariant()
        $form.Close()
    })
    $form.Controls.Add($button)
}
if ($env:MUTESYNC_CHECK_GUI -eq '1') {
    [Console]::WriteLine(($form.Controls | Where-Object { $_ -is [Windows.Forms.Button] } | ForEach-Object Text) -join ',')
    $form.Dispose()
    return
}
$script:selection = ''
[void]$form.ShowDialog()
if ($script:selection) {
    [Console]::WriteLine("$script:selection $($vencord.Checked) $($server.Checked)")
}
