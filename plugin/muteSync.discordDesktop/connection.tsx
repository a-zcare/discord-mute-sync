// SPDX-License-Identifier: GPL-3.0-or-later

import { plugins } from "@api/PluginManager";
import { openPluginModal } from "@components/settings";
import { Button } from "@components/Button";
import { showToast, useEffect, useState } from "@webpack/common";

import { forget, pair, snapshot, subscribe } from "./session";

function status(text: string, error = false) {
    showToast({ text: "Mute Sync: " + text, variant: error ? "critical" : undefined });
}

export function ConnectionPanel({ url, defaultGroup }: { url: () => URL | undefined; defaultGroup: string; }) {
    const [group, setGroup] = useState(defaultGroup);
    const [code, setCode] = useState("");
    const [current, setCurrent] = useState(snapshot);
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
            <Button onClick={() => {
                const origin = url();
                if (!origin) return status("Set HTTPS server URL / Укажите адрес HTTPS", true);
                void pair(origin.origin, group.trim(), code.trim());
                setCode("");
            }}>Connect / Подключиться</Button>
            <Button onClick={() => openPluginModal(plugins.RoleColorEverywhere)}>
                Role colors / Цвета ролей
            </Button>
            <Button onClick={() => {
                void forget();
            }}>Forget connection and queue / Удалить подключение и очередь</Button>
        </div>
    );
}
