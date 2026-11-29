// SPDX-License-Identifier: GPL-3.0-or-later

import { plugins } from "@api/PluginManager";
import { openPluginModal } from "@components/settings";
import { Button } from "@components/Button";
import { copyToClipboard } from "@utils/clipboard";
import { showToast, useEffect, useState } from "@webpack/common";

import { collectDiagnostics, forget, pair, snapshot, subscribe } from "./session";

function status(text: string, error = false) {
    showToast({ text: "Mute Sync: " + text, variant: error ? "critical" : undefined });
}

export function ConnectionPanel({ url, defaultGroup }: { url: () => URL | undefined; defaultGroup: string; }) {
    const [group, setGroup] = useState(defaultGroup);
    const [code, setCode] = useState("");
    const [current, setCurrent] = useState(snapshot);
    const [diagnostics, setDiagnostics] = useState("");
    const [diagnosticsBusy, setDiagnosticsBusy] = useState(false);
    useEffect(() => subscribe(() => setCurrent(snapshot())), []);
    return (
        <div style={{ display: "grid", gap: 8 }}>
            <output role="status">{current}</output>
            <Button onClick={async () => {
                const origin = url();
                if (!origin) return status("Set HTTPS server URL / Укажите адрес HTTPS", true);
                const result = await VencordNative.csp.requestAddOverride(origin.origin, ["connect-src"], "Mute Sync");
                status(result === "ok" ? "Restart Discord / Перезапустите Discord" :
                    `Host permission / Разрешение адреса: ${result}`);
            }}>Allow server / Разрешить сервер</Button>
            <Button onClick={() => {
                const origin = url();
                if (origin) void VencordNative.native.openExternal(origin.href);
                else status("Set HTTPS server URL / Укажите адрес HTTPS", true);
            }}>Open group dashboard / Открыть панель группы</Button>
            <label>Group ID <input value={group} onChange={event => setGroup(event.target.value)} /></label>
            <label>Pairing code / Код подключения <input type="password" value={code}
                autoComplete="off" onChange={event => setCode(event.target.value)} /></label>
            <Button onClick={async () => {
                const origin = url();
                if (!origin) return status("Set HTTPS server URL / Укажите адрес HTTPS", true);
                const saved = await pair(origin.origin, group.trim(), code.trim());
                if (saved) setCode("");
            }}>Connect / Подключиться</Button>
            <details>
                <summary>Advanced diagnostics / Расширенная диагностика</summary>
                <div style={{ display: "grid", gap: 8, paddingTop: 8 }}>
                    <Button disabled={diagnosticsBusy} onClick={async () => {
                        setDiagnosticsBusy(true);
                        try {
                            const origin = url();
                            setDiagnostics(await collectDiagnostics(origin?.origin));
                        } catch {
                            setDiagnostics("Diagnostics failed unexpectedly. No credentials were copied. / Ошибка диагностики. Секреты не копировались.");
                        } finally {
                            setDiagnosticsBusy(false);
                        }
                    }}>Run diagnostics / Запустить диагностику</Button>
                    <Button disabled={!diagnostics} onClick={async () => {
                        try {
                            await copyToClipboard(diagnostics);
                            status("Diagnostics copied; pairing code and Discord IDs are excluded / Диагностика скопирована; код и Discord ID исключены");
                        } catch {
                            status("Could not copy diagnostics / Не удалось скопировать диагностику", true);
                        }
                    }}>Copy diagnostics / Копировать диагностику</Button>
                    {diagnostics && <pre style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere", userSelect: "text" }}>{diagnostics}</pre>}
                </div>
            </details>
            <Button onClick={() => openPluginModal(plugins.RoleColorEverywhere)}>
                Role colors / Цвета ролей
            </Button>
            <Button onClick={() => {
                void forget();
            }}>Forget connection and queue / Удалить подключение и очередь</Button>
        </div>
    );
}
