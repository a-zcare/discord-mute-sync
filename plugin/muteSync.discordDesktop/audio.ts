// SPDX-License-Identifier: GPL-3.0-or-later

import { MediaEngineStore, SelectedChannelStore, VoiceStateStore } from "@webpack/common";

type Engine = ReturnType<typeof MediaEngineStore.getMediaEngine>;
type Connection = Parameters<Parameters<Engine["eachConnection"]>[0]>[0];

const owned = new Map<string, Connection>();
const manuallyReleased = new Set<string>();
let applying = false;

export function reconcileVoice(desired: ReadonlySet<string>) {
    if (applying) return "";
    applying = true;
    try {
        const store = MediaEngineStore;
        const channel = SelectedChannelStore?.getVoiceChannelId();
        let current: Connection | undefined;
        let connections = 0;
        if (channel) store?.getMediaEngine?.()?.eachConnection?.(connection => {
            current = connection;
            connections++;
        }, "default");
        if (connections !== 1) current = undefined;

        for (const id of manuallyReleased) {
            if (!desired.has(id)) manuallyReleased.delete(id);
        }
        for (const [id, connection] of owned) {
            if (connection !== current) {
                owned.delete(id);
                continue;
            }
            if (!desired.has(id)) {
                if (!store.isLocalMute(id, "default") && connection.getLocalMute(id)) {
                    connection.setLocalMute(id, false);
                    if (connection.getLocalMute(id)) return "Engine did not confirm release / Движок не подтвердил снятие мута";
                }
                owned.delete(id);
            } else if (!connection.getLocalMute(id)) {
                owned.delete(id);
                manuallyReleased.add(id);
            }
        }
        if (!current) return desired.size ? "Waiting for voice / Ожидает голосового подключения" : "";
        let waiting = 0;
        let observed = 0;
        for (const id of desired) {
            if (VoiceStateStore?.getVoiceStateForUser(id)?.channelId !== channel) {
                waiting++;
                continue;
            }
            if (manuallyReleased.has(id)) continue;
            if (!store.isLocalMute(id, "default") && !current.getLocalMute(id)) {
                current.setLocalMute(id, true);
                if (!current.getLocalMute(id)) return "Engine did not confirm mute / Движок не подтвердил мут";
                owned.set(id, current);
            }
            if (current.getLocalMute(id)) observed++;
        }
        return desired.size ? `Engine muted / Движок сообщает о муте: ${observed}; pending / ожидает: ${waiting}` : "";
    } catch {
        return "Voice engine unavailable / Голосовой движок недоступен";
    } finally {
        applying = false;
    }
}

export function clearVoice() {
    reconcileVoice(new Set());
    owned.clear();
    manuallyReleased.clear();
}
