// SPDX-License-Identifier: GPL-3.0-or-later

import { plugins } from "@api/PluginManager";
import { openPluginModal } from "@components/settings";
import { Button } from "@components/Button";
import { UserStore, useState, showToast } from "@webpack/common";

const protocol = "mute-sync.alpha1";
let socket: WebSocket | undefined;
let online = false;
let pending = false;
let identity: string | undefined;
const own = new Set<string>();

export function disconnect() {
    const previous = socket;
    socket = undefined;
    online = pending = false;
    identity = undefined;
    own.clear();
    if (previous) UserStore?.removeChangeListener(checkAccount);
    previous?.close();
}

function checkAccount() {
    if (UserStore.getCurrentUser()?.id !== identity) disconnect();
}

function status(text: string, error = false) {
    showToast({ text: "Mute Sync: " + text, variant: error ? "critical" : undefined });
}

function connect(url: URL, group: string, code: string) {
    const account = UserStore.getCurrentUser()?.id;
    if (!account || !/^[a-zA-Z0-9_-]{1,64}$/.test(group) || !/^[a-f0-9]{64}$/.test(code)) {
        status("Check account, group ID and pairing code / Проверьте аккаунт, группу и код", true);
        return;
    }
    disconnect();
    const endpoint = new URL("/api/group/" + group + "/plugin-stream", url);
    endpoint.protocol = "wss:";
    const next = new WebSocket(endpoint, protocol);
    socket = next;
    identity = account;
    UserStore.addChangeListener(checkAccount);
    next.onopen = () => {
        if (socket !== next) return;
        next.send(JSON.stringify({ type: "hello", code, account }));
        code = "";
    };
    next.onmessage = ({ data }) => {
        if (socket !== next) return;
        try {
            const message = JSON.parse(data);
            switch (message.type) {
                case "ready":
                    online = true;
                    status("Connected / Подключено");
                    break;
                case "saved":
                    if (message.active) own.add(message.target);
                    else own.delete(message.target);
                    pending = false;
                    status("Saved on server / Сохранено");
                    break;
                case "events":
                    for (const event of message.events) {
                        if (event.actor !== account) continue;
                        if (event.active) own.add(event.target);
                        else own.delete(event.target);
                    }
                    if (online && message.events.length) status("Received / Получено");
                    break;
                case "error":
                    pending = false;
                    status("Server could not save the change / Ошибка сохранения", true);
                    break;
            }
        } catch {
            disconnect();
            status("Invalid server response / Ошибка ответа сервера", true);
        }
    };
    next.onerror = () => {
        if (socket === next) status("Connection error / Ошибка соединения", true);
    };
    next.onclose = () => {
        if (socket !== next) return;
        disconnect();
        status("Disconnected / Отключено");
    };
}

export function syncStatus(userId: string, accountId: string) {
    if (!online || identity !== accountId) return undefined;
    return { active: own.has(userId), pending };
}

export function sendMute(userId: string, accountId: string) {
    if (!socket || !online || pending || accountId !== identity || socket.readyState !== WebSocket.OPEN) return;
    socket.send(JSON.stringify({ type: "mute", target: userId, active: !own.has(userId) }));
    pending = true;
    status("Sent / Отправлено");
}

export function ConnectionPanel({ url }: { url: () => URL | undefined; }) {
    const [group, setGroup] = useState("");
    const [code, setCode] = useState("");
    return (
        <div style={{ display: "grid", gap: 8 }}>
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
                connect(origin, group.trim(), code.trim());
                setCode("");
            }}>Connect / Подключиться</Button>
            <Button onClick={() => openPluginModal(plugins.RoleColorEverywhere)}>
                Role colors / Цвета ролей
            </Button>
            <Button onClick={() => {
                disconnect();
                status("Disconnected / Отключено");
            }}>Disconnect / Отключиться</Button>
        </div>
    );
}
