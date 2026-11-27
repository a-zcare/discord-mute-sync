// SPDX-License-Identifier: GPL-3.0-or-later

import { definePluginSettings } from "@api/Settings";
import definePlugin, { OptionType } from "@utils/types";
import type { User } from "@vencord/discord-types";
import { MediaEngineStore, Menu, showToast, UserStore } from "@webpack/common";

const settings = definePluginSettings({
    inspectLocalMute: {
        type: OptionType.BOOLEAN,
        default: false,
        description: "Test local mute for 60 seconds / Проверять личный мут в течение 60 секунд",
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

export default definePlugin({
    name: "MuteSync",
    description: "Open the private mute group for a selected user / Открыть групповую запись мута",
    authors: [{ name: "a-zcare", id: 0n }],
    settings,
    stop: () => stopInspection?.(),
    contextMenus: {
        "user-context": (children, { user }: { user?: User }) => {
            const url = dashboardUrl();
            const inspecting = settings.store.inspectLocalMute;
            const account = UserStore.getCurrentUser();
            if (!account || !user || user.id === account.id) return;

            children.push(
                <Menu.MenuItem
                    id="mute-sync"
                    label="Mute Sync"
                    disabled={!url && !inspecting}
                    action={() => {
                        if (inspecting) {
                            inspectLocalMute(user.id, account.id);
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
