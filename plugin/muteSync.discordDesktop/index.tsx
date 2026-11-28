// SPDX-License-Identifier: GPL-3.0-or-later

import type { MessageDecorationProps } from "@api/MessageDecorations";
import { definePluginSettings } from "@api/Settings";
import definePlugin, { OptionType } from "@utils/types";
import type { User } from "@vencord/discord-types";
import { MediaEngineStore, Menu, React, SelectedChannelStore, showToast, UserStore, VoiceStateStore } from "@webpack/common";

import { ConnectionPanel } from "./connection";
import { muteState, refreshVoice, startSession, stopSession, subscribe, toggleMute } from "./session";

const settings = definePluginSettings({
    connection: {
        type: OptionType.COMPONENT,
        component: () => <ConnectionPanel url={dashboardUrl} defaultGroup={settings.store.defaultGroup} />,
    },
    autoMute: {
        type: OptionType.BOOLEAN,
        default: false,
        description: "Experimental voice application / Экспериментальное применение голосовых мутов",
        onChange: refreshVoice,
    },
    inspectLocalMute: {
        type: OptionType.BOOLEAN,
        default: false,
        description: "Advanced: Test local mute for 60 seconds / Проверять личный мут в течение 60 секунд",
        onChange: refreshVoice,
    },
    testEngineWrite: {
        type: OptionType.BOOLEAN,
        default: false,
        description: "Advanced: When inspecting, test a 5-second local engine mute / При диагностике проверять 5-секундный мут",
    },
    defaultGroup: {
        type: OptionType.STRING,
        default: "",
        description: "Default group / Группа по умолчанию",
    },
    dashboard: {
        type: OptionType.STRING,
        default: "",
        description: "HTTPS dashboard URL / HTTPS-адрес панели",
    },
});

function dashboardUrl(): URL | undefined {
    try {
        const url = new URL(settings.store.dashboard);
        if (url.protocol === "https:" && !url.username && !url.password && url.pathname === "/" && !url.search) return url;
    } catch {
        return undefined;
    }
}

let stopInspection: (() => void) | undefined;

function inspectLocalMute(userId: string, accountId: string) {
    stopInspection?.();
    const store = MediaEngineStore;
    if (!store || typeof store.isLocalMute !== "function" || typeof store.getSettings !== "function" ||
        typeof store.addChangeListener !== "function" || typeof store.removeChangeListener !== "function") {
        showToast({ text: "Mute Sync: MediaEngineStore unavailable", variant: "critical" });
        return;
    }

    let previous: string | undefined;
    const update = () => {
        if (UserStore.getCurrentUser()?.id !== accountId) {
            stopInspection?.();
            return;
        }

        try {
            const settings = store.getSettings("default");
            const localMutes = settings?.localMutes;
            const muted = store.isLocalMute(userId, "default");
            const entry = localMutes && Object.hasOwn(localMutes, userId) ? localMutes[userId] : "absent";
            const engine = store.getMediaEngine?.();
            const connectionStates: boolean[] = [];
            engine?.eachConnection?.(connection => {
                if (typeof connection.getLocalMute === "function") {
                    connectionStates.push(connection.getLocalMute(userId));
                }
            }, "default");
            const audio = connectionStates.length ? connectionStates.join("/") : "unavailable";
            const snapshot = `selector=${muted}, map=${localMutes ? entry : "unavailable"}, connection=${audio}`;
            if (snapshot === previous) return;
            if (previous === undefined && localMutes) {
                const count = Object.values(localMutes).filter(value => value === true).length;
                showToast({ text: `Mute Sync: ${snapshot}, muted entries=${count}` });
            } else {
                showToast({ text: `Mute Sync: ${snapshot}` });
            }
            previous = snapshot;
        } catch {
            stopInspection?.();
            showToast({ text: "Mute Sync: local mute read failed", variant: "critical" });
        }
    };

    const timeout = setTimeout(() => stopInspection?.(), 60_000);
    stopInspection = () => {
        clearTimeout(timeout);
        store.removeChangeListener(update);
        stopInspection = undefined;
    };
    store.addChangeListener(update);
    update();
}

let restoreEngine: (() => void) | undefined;

function testEngineMute(userId: string, accountId: string) {
    restoreEngine?.();
    const fail = (text: string) => showToast({ text: "Mute Sync: " + text, variant: "critical" });
    try {
        const channel = SelectedChannelStore.getVoiceChannelId();
        if (!channel || VoiceStateStore.getVoiceStateForUser(userId)?.channelId !== channel) {
            fail("Join the same test voice channel / Войдите в общий тестовый голосовой канал");
            return;
        }
        const store = MediaEngineStore;
        const engine = store.getMediaEngine();
        const candidates: Parameters<Parameters<typeof engine.eachConnection>[0]>[0][] = [];
        engine.eachConnection(conn => candidates.push(conn), "default");
        const [conn] = candidates;
        if (candidates.length !== 1 || typeof conn.setLocalMute !== "function" ||
            typeof conn.getLocalMute !== "function" || conn.getLocalMute(userId) ||
            store.isLocalMute(userId, "default")) {
            fail("Requires one active connection and an unmuted user / Нужны одно соединение и пользователь без мута");
            return;
        }
        const timer = setTimeout(() => restoreEngine?.(), 5000);
        restoreEngine = () => {
            clearTimeout(timer);
            restoreEngine = undefined;
            try {
                if (UserStore.getCurrentUser()?.id !== accountId || SelectedChannelStore.getVoiceChannelId() !== channel) return;
                if (store.isLocalMute(userId, "default")) {
                    fail("Store changed; check Discord's own mute toggle / Проверьте штатный переключатель мута");
                    return;
                }
                if (conn.getLocalMute(userId)) conn.setLocalMute(userId, false);
                if (conn.getLocalMute(userId)) fail("The engine still reports muted / Движок всё ещё сообщает о мюте");
            } catch {
                fail("Mute reset failed / Не удалось восстановить звук");
            }
        };
        conn.setLocalMute(userId, true);
        if (conn.getLocalMute(userId)) {
            showToast({ text: "Mute Sync: Applied in engine / Применено в движке. Check audio / Проверьте звук." });
        } else {
            fail("Engine has not confirmed mute / Движок не подтвердил мут");
        }
    } catch {
        restoreEngine?.();
        fail("Engine test failed / Ошибка проверки движка");
    }
}

function initiators(target: string) {
    const account = UserStore.getCurrentUser()?.id;
    const group = account ? muteState(target, account) : undefined;
    if (!group?.checked) return "";
    return "Mute Sync · " + (group.actors.length
        ? group.actors.map(id => UserStore.getUser(id)?.username ?? id).join(", ")
        : "Pending / В очереди");
}

function GroupMuteBadge({ message }: MessageDecorationProps) {
    const read = () => initiators(message.author.id);
    const label = React.useSyncExternalStore(subscribe, read);
    return label ? <span title={label} aria-label={label}>🔇</span> : null;
}

export default definePlugin({
    name: "MuteSync",
    description: "Open the private mute group for a selected user / Открыть групповую запись мута",
    authors: [{ name: "a-zcare", id: 0n }],
    settings,
    renderMessageDecoration: GroupMuteBadge,
    start: () => startSession(() => settings.store.autoMute && !settings.store.inspectLocalMute),
    stop: () => { restoreEngine?.(); stopInspection?.(); stopSession(); },
    contextMenus: {
        "user-context": (children, { user }: { user?: User }) => {
            const url = dashboardUrl();
            const inspecting = settings.store.inspectLocalMute;
            const account = UserStore.getCurrentUser();
            if (!account || !user || user.id === account.id) return;

            const sync = inspecting ? undefined : muteState(user.id, account.id);
            if (sync) {

                children.push(<Menu.MenuCheckboxItem id="mute-sync"
                    label={sync.checked ? "🔇 Mute Sync" : "Mute Sync"}
                    subtext={initiators(user.id) || undefined}
                    checked={sync.checked} disabled={sync.disabled}
                    action={() => void toggleMute(user.id, account.id)} />);
                return;
            }

            children.push(
                <Menu.MenuItem
                    id="mute-sync"
                    label="Mute Sync"
                    disabled={!url && !inspecting}
                    action={() => {
                        if (inspecting) {
                            inspectLocalMute(user.id, account.id);
                            if (settings.store.testEngineWrite) testEngineMute(user.id, account.id);
                            return;
                        }
                        if (!url) return;
                        url.hash = new URLSearchParams({ target: user.id, account: account.id }).toString();
                        void VencordNative.native.openExternal(url.href);
                    }}
                />
            );
        },
    },
});
