// SPDX-License-Identifier: GPL-3.0-or-later

import * as DataStore from "@api/DataStore";
import type { PluginNative } from "@utils/types";
import { MediaEngineStore, SelectedChannelStore, UserStore, VoiceStateStore } from "@webpack/common";

import { clearVoice, reconcileVoice } from "./audio";
import type * as native from "./native";

const nativeHelpers = VencordNative.pluginHelpers?.MuteSync;
const Native = nativeHelpers as PluginNative<typeof native> | undefined;
const key = (account: string) => "mute-sync-alpha2:" + account;
type Intent = { operation: string; target: string; active: boolean; };
type Pairing = { origin: string; group: string; encrypted: string; queue: Intent[]; };
type Event = { actor: string; target: string; active: boolean; revision: number; };
type Connection = {
    account: string;
    pairing: Pairing;
    code: string;
    list: Map<string, Set<string>>;
    excluded: Set<string>;
    committed: Map<string, { active: boolean; through: number; }>;
    revision: number;
    delay: number;
    ready: boolean;
    halted: boolean;
    hydrated: boolean;
    socket?: WebSocket;
    retry?: ReturnType<typeof setTimeout>;
    watchdog?: ReturnType<typeof setTimeout>;
    inflight?: string;
    writes: Promise<unknown>;
};

const messageListeners = new Set<() => void>();
let state = "Disconnected / Отключено";
let voice = "";
let active: Connection | undefined;
let account: string | undefined;
let epoch = 0;
let autoMute = () => false;
let stores: Array<typeof MediaEngineStore | typeof VoiceStateStore | typeof SelectedChannelStore> = [];
let pairingStage = "not attempted";
let pairingResult = "not attempted";
let savedPairingStatus = "not checked";
let websocketEvent = "not started";
const snowflake = /^[1-9][0-9]{16,19}$/;

function setPairingDiagnostic(stage: string, result: string) {
    pairingStage = stage;
    pairingResult = result;
    messageListeners.forEach(listener => listener());
}

function errorCategory(error: unknown) {
    const name = error instanceof Error ? error.name : "UnknownError";
    const allowed = new Set(["Error", "TypeError", "DOMException", "AbortError", "DataError", "DataCloneError",
        "NotAllowedError", "QuotaExceededError", "SecurityError", "TransactionInactiveError"]);
    return allowed.has(name) ? name : "OtherError";
}

export function subscribe(listener: () => void) {
    messageListeners.add(listener);
    return () => { messageListeners.delete(listener); };
}

function report(next: string) {
    state = next;
    messageListeners.forEach(listener => listener());
}

export function snapshot() {
    return `${state} · Groups mutes / Общих мутов: ${active?.list.size ?? 0} · Queue / Очередь: ${active?.pairing.queue.length ?? 0}${voice ? " · " + voice : ""}`;
}

export function refreshVoice() {
    const connection = active;
    const targets = new Set<string>();
    if (connection?.hydrated && !connection.halted && autoMute()) {
        for (const [target, actors] of connection.list) {
            if (actors.size && !connection.excluded.has(target) && target !== connection.account) targets.add(target);
        }
        const intents = [...connection.committed].map(([target, value]) => ({ target, active: value.active }));
        for (const { target, active } of [...intents, ...connection.pairing.queue]) {
            if (connection.excluded.has(target)) continue;
            if (active) targets.add(target);
            else if (![...(connection.list.get(target) ?? [])].some(actor => actor !== connection.account)) targets.delete(target);
        }
    }
    const next = reconcileVoice(targets);
    if (next !== voice) {
        voice = next;
        messageListeners.forEach(listener => listener());
    }
}

function close(connection?: Connection) {
    if (!connection) return;
    clearTimeout(connection.retry);
    clearTimeout(connection.watchdog);
    const socket = connection.socket;
    connection.socket = undefined;
    connection.ready = false;
    connection.inflight = undefined;
    socket?.close();
}

function deactivate() {
    close(active);
    active = undefined;
    clearVoice();
    voice = "";
}

function validOrigin(origin: string) {
    const url = new URL(origin);
    return url.protocol === "https:" && url.origin === origin && !url.username && !url.password;
}

function persist(connection: Connection) {
    const pairing = { ...connection.pairing, queue: [...connection.pairing.queue] };
    const write = connection.writes.catch(() => undefined).then(() => DataStore.set(key(connection.account), pairing));
    connection.writes = write;
    return write;
}

async function flush(connection: Connection) {
    const writes = connection.writes;
    try { await writes; } catch { return; }
    if (writes !== connection.writes || active !== connection) return;
    if (!connection.ready || connection.inflight || !connection.pairing.queue.length ||
        connection.socket?.readyState !== WebSocket.OPEN) return;
    const request = connection.pairing.queue[0];
    connection.socket.send(JSON.stringify({ type: "mute", ...request }));
    connection.inflight = request.operation;
    report("Sent / Отправлено");
}

function startSocket(connection: Connection) {
    if (active !== connection || connection.halted) return;
    const endpoint = new URL("/api/group/" + connection.pairing.group + "/plugin-stream", connection.pairing.origin);
    endpoint.protocol = "wss:";
    const socket = new WebSocket(endpoint, "mute-sync.alpha2");
    connection.socket = socket;
    websocketEvent = "connecting";
    report("Connecting / Подключение");
    function refreshWatchdog() {
        clearTimeout(connection.watchdog);
        connection.watchdog = setTimeout(() => socket.close(), 45_000);
    }
    refreshWatchdog();
    socket.onopen = () => {
        if (connection.socket !== socket) return;
        websocketEvent = "open; waiting for server authentication";
        socket.send(JSON.stringify({ type: "hello", code: connection.code, account: connection.account, after: connection.revision }));
    };
    socket.onmessage = async ({ data }) => {
        if (connection.socket !== socket || active !== connection) return;
        refreshWatchdog();
        try {
            const message = JSON.parse(data);
            switch (message.type) {
                case "heartbeat": break;
                case "reset":
                    connection.list.clear();
                    connection.committed.clear();
                    connection.revision = 0;
                    connection.hydrated = false;
                    refreshVoice();
                    break;
                case "exceptions":
                    connection.excluded = new Set(message.targets);
                    refreshVoice();
                    break;
                case "ready":
                    connection.ready = connection.hydrated = true;
                    connection.delay = 500;
                    websocketEvent = "authenticated and synchronized";
                    report("Connected / Подключено");
                    refreshVoice();
                    flush(connection);
                    break;
                case "saved":
                    if (message.operation !== connection.inflight || connection.pairing.queue[0]?.operation !== message.operation) break;
                    {
                        const confirmed = connection.pairing.queue.shift()!;
                        if (message.changed && message.through > connection.revision) {
                            connection.committed.set(confirmed.target, { active: confirmed.active, through: message.through });
                        }
                        try {
                            await persist(connection);
                        } catch (error) {
                            connection.pairing.queue.unshift(confirmed);
                            throw error;
                        }
                    }
                    if (connection.socket !== socket || active !== connection) return;
                    connection.inflight = undefined;
                    report("Saved / Сохранено");
                    refreshVoice();
                    flush(connection);
                    break;
                case "events":
                    for (const event of message.events as Event[]) {
                        if (event.revision <= connection.revision) continue;
                        const actors = connection.list.get(event.target) ?? new Set<string>();
                        if (event.actor === connection.account && event.revision >= (connection.committed.get(event.target)?.through ?? 0)) {
                            connection.committed.delete(event.target);
                        }
                        if (event.active) actors.add(event.actor);
                        else actors.delete(event.actor);
                        if (actors.size) connection.list.set(event.target, actors);
                        else connection.list.delete(event.target);
                        connection.revision = event.revision;
                    }
                    if (connection.revision) socket.send(JSON.stringify({ type: "delivery", revision: connection.revision }));
                    if (connection.ready) {
                        report("Received / Получено");
                        refreshVoice();
                    }
                    break;
                case "error":
                    websocketEvent = "server returned an error event";
                    report("Save error. Retrying / Ошибка сохранения. Повторяем");
                    socket.close();
                    break;
            }
        } catch {
            report("Protocol or storage error / Ошибка протокола или хранилища");
            socket.close();
        }
    };
    socket.onerror = () => {
        if (connection.socket === socket) {
            websocketEvent = "transport error";
            report("WSS error / Ошибка WSS");
        }
    };
    socket.onclose = event => {
        if (connection.socket !== socket) return;
        websocketEvent = `closed with code ${event.code}`;
        close(connection);
        if (event.code === 1008) {
            connection.halted = true;
            refreshVoice();
            report("Pairing expired or denied / Код истёк или доступ отозван");
            return;
        }
        report("Offline. Reconnecting / Нет связи. Переподключение");
        connection.retry = setTimeout(() => startSocket(connection), connection.delay + Math.random() * 350);
        connection.delay = Math.min(connection.delay * 2, 30_000);
    };
}

async function loadCurrent(force = false) {
    const current = UserStore.getCurrentUser()?.id;
    if (!force && current === account) return;
    const attempt = ++epoch;
    account = current;
    deactivate();
    report("Disconnected / Отключено");
    if (!current) {
        savedPairingStatus = "no Discord account detected";
        return;
    }
    try {
        const pairing = await DataStore.get<Pairing>(key(current));
        if (!pairing) {
            savedPairingStatus = "no saved record for current account";
            return;
        }
        savedPairingStatus = "record found for current account; decrypting";
        if (attempt !== epoch || !validOrigin(pairing.origin)) return;
        if (!Native || typeof Native.unsealPairing !== "function") {
            setPairingDiagnostic("restore secure pairing", "native-ipc-handler-missing");
            report("Native pairing handler missing / Нет native IPC обработчика");
            return;
        }
        const code = await Native.unsealPairing(pairing.encrypted);
        if (attempt !== epoch) return;
        savedPairingStatus = "restored for current account";
        active = {
            account: current, pairing, code, list: new Map(), excluded: new Set(), committed: new Map(), revision: 0,
            delay: 500, ready: false, hydrated: false, halted: false, writes: Promise.resolve()
        };
        startSocket(active);
    } catch (error) {
        if (attempt === epoch) {
            savedPairingStatus = "restore failed";
            setPairingDiagnostic("restore saved pairing", errorCategory(error));
            report("Saved pairing could not be restored / Не удалось восстановить сохранённое подключение");
        }
    }
}

const accountChanged = () => { void loadCurrent(); };

export function startSession(enabled: () => boolean) {
    autoMute = enabled;
    stores = [MediaEngineStore, SelectedChannelStore, VoiceStateStore].filter(Boolean);
    for (const store of stores) store.addChangeListener(refreshVoice);
    UserStore.addChangeListener(accountChanged);
    void loadCurrent(true);
}

export function stopSession() {
    epoch++;
    UserStore?.removeChangeListener(accountChanged);
    for (const store of stores) store.removeChangeListener(refreshVoice);
    stores = [];
    deactivate();
    account = undefined;
}

export async function pair(origin: string, group: string, code: string) {
    setPairingDiagnostic("validate input", "in progress");
    const owner = UserStore.getCurrentUser()?.id;
    if (!owner || !validOrigin(origin) || !/^[a-zA-Z0-9_-]{1,64}$/.test(group) || !/^[a-f0-9]{64}$/.test(code)) {
        setPairingDiagnostic("validate input", "invalid input or no active Discord account");
        report("Check account, group and code / Проверьте аккаунт, группу и код");
        return false;
    }
    let stage = "native IPC encryption";
    try {
        if (!Native || typeof Native.sealPairing !== "function") {
            setPairingDiagnostic(stage, "native-ipc-handler-missing");
            report("Native secure storage handler unavailable / Нет native IPC обработчика");
            return false;
        }
        const encrypted = await Native.sealPairing(code);
        if (UserStore.getCurrentUser()?.id !== owner) {
            setPairingDiagnostic("account binding", "account changed during Connect");
            report("Discord account changed; retry Connect / Сменился аккаунт Discord; повторите подключение");
            return false;
        }
        const previous = active;
        if (previous) {
            close(previous);
            await previous.writes;
        }
        stage = "read existing IndexedDB record";
        const old = await DataStore.get<Pairing>(key(owner));
        const queue = old?.origin === origin && old?.group === group ? old.queue : [];
        stage = "write encrypted IndexedDB record";
        await DataStore.set(key(owner), { origin, group, encrypted, queue });
        savedPairingStatus = "saved for current account";
        setPairingDiagnostic("save pairing", "passed");
        report("Pairing saved locally; connecting / Подключение сохранено; подключаемся");
        await loadCurrent(true);
        return true;
    } catch (error) {
        const result = errorCategory(error);
        setPairingDiagnostic(stage, result);
        report(`Pairing failed at ${stage} (${result}) / Ошибка подключения на этапе ${stage} (${result})`);
        return false;
    }
}

export async function collectDiagnostics(origin?: string) {
    const current = UserStore.getCurrentUser()?.id;
    const lines = [
        "Mute Sync diagnostics v0.1.0-alpha.6",
        `Vencord renderer API: ${typeof VencordNative.pluginHelpers === "object" ? "available" : "unavailable"}`,
        `Discord account: ${current ? "detected" : "not detected"}`,
        `Native plugin IPC registry: ${nativeHelpers ? "MuteSync entry present" : "MuteSync entry missing"}`,
        `Pairing IPC methods: ${Native && typeof Native.sealPairing === "function" && typeof Native.unsealPairing === "function" ? "present" : "missing"}`,
    ];

    if (Native && typeof Native.diagnoseSecureStorage === "function") {
        try {
            const storage = await Native.diagnoseSecureStorage();
            lines.push(`Secure storage IPC: available; platform=${storage.platform}; Electron=${storage.electron}`);
            lines.push(`Secure storage: ${storage.available ? "available" : "unavailable"}; backend=${storage.backend}; round-trip=${storage.roundTrip ? "passed" : "failed"}${storage.error ? `; result=${storage.error}` : ""}`);
        } catch (error) {
            lines.push(`Secure storage IPC: failed (${errorCategory(error)})`);
        }
    } else {
        lines.push("Secure storage IPC: diagnostic handler missing; reinstall Alpha.6 and fully restart Discord");
    }

    const probeKey = `mute-sync-diagnostics:${crypto.randomUUID()}`;
    let persistenceOK = false;
    let persistenceError = "";
    try {
        if (!Native || typeof Native.sealPairing !== "function" || typeof Native.unsealPairing !== "function") {
            persistenceError = "native-ipc-handler-missing";
        } else {
            const testCode = [...crypto.getRandomValues(new Uint8Array(32))].map(value => value.toString(16).padStart(2, "0")).join("");
            const encrypted = await Native.sealPairing(testCode);
            await DataStore.set(probeKey, { origin: "https://diagnostics.invalid", group: "diagnostics", encrypted, queue: [] });
            const restored = await DataStore.get<Pairing>(probeKey);
            if (!restored) persistenceError = "indexeddb-readback-empty";
            else persistenceOK = await Native.unsealPairing(restored.encrypted) === testCode;
            if (!persistenceOK && !persistenceError) persistenceError = "encrypted-pairing-roundtrip-mismatch";
        }
    } catch (error) {
        persistenceError = errorCategory(error);
    } finally {
        try { await DataStore.del(probeKey); } catch { persistenceOK = false; persistenceError ||= "cleanup-failed"; }
    }
    lines.push(`Temporary encrypted pairing save/restore/delete: ${persistenceOK ? "passed" : `failed (${persistenceError || "unknown"})`}`);

    if (origin) {
        try {
            const allowed = await VencordNative.csp.isDomainAllowed(origin, ["connect-src"]);
            lines.push(`Server connect-src permission: ${allowed ? "granted" : "not granted"}`);
        } catch (error) {
            lines.push(`Server connect-src permission check: failed (${errorCategory(error)})`);
        }
    } else {
        lines.push("Server connect-src permission: server URL is invalid or missing");
    }

    const readyState = active?.socket?.readyState;
    lines.push(`WebSocket: ${readyState === WebSocket.OPEN ? "connected" : readyState === WebSocket.CONNECTING ? "connecting" : active ? "disconnected" : "no saved session"}`);
    lines.push(`WebSocket last event: ${websocketEvent}`);
    lines.push(`Saved pairing: ${savedPairingStatus}`);
    lines.push(`Last pairing step: ${pairingStage}`);
    lines.push(`Last pairing result: ${pairingResult}`);
    lines.push("Excluded from diagnostics: pairing code, encrypted credentials, Discord IDs, cookies, passwords and message data");
    return lines.join("\n");
}

export async function forget() {
    const current = account;
    const writes = active?.writes;
    epoch++;
    deactivate();
    try {
        await writes?.catch(() => undefined);
        if (current) await DataStore.del(key(current));
        report("Disconnected / Отключено");
    } catch {
        report("Could not remove pairing / Не удалось удалить подключение");
    }
}

export function muteState(target: string, owner: string) {
    const connection = active;
    if (connection?.account !== owner) return undefined;
    const actors = [...(connection.list.get(target) ?? [])];
    const queued = connection.pairing.queue.findLast(item => item.target === target);
    return {
        checked: actors.some(actor => actor !== owner) || (queued?.active ?? connection.committed.get(target)?.active ?? actors.includes(owner)),
        actors,
        disabled: !connection.hydrated || connection.halted || connection.pairing.queue.length >= 128,
    };
}

export async function toggleMute(target: string, owner: string) {
    const connection = active;
    if (!connection || connection.account !== owner || muteState(target, owner)?.disabled ||
        target === owner || !snowflake.test(target)) return;
    const last = connection.pairing.queue.findLast(item => item.target === target);
    const own = last?.active ?? connection.committed.get(target)?.active ?? connection.list.get(target)?.has(owner) ?? false;
    const intent = { operation: crypto.randomUUID(), target, active: !own };
    connection.pairing.queue.push(intent);
    try {
        await persist(connection);
    } catch {
        connection.pairing.queue = connection.pairing.queue.filter(item => item !== intent);
        report("Queue storage error / Ошибка записи очереди");
        return;
    }
    if (active !== connection) return;
    report("Queued / В очереди");
    refreshVoice();
    flush(connection);
}
