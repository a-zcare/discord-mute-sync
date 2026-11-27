// SPDX-License-Identifier: GPL-3.0-or-later

import { definePluginSettings } from "@api/Settings";
import definePlugin, { OptionType } from "@utils/types";
import type { User } from "@vencord/discord-types";
import { Menu, UserStore } from "@webpack/common";

const settings = definePluginSettings({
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

export default definePlugin({
    name: "MuteSync",
    description: "Open the private mute group for a selected user / Открыть групповую запись мута",
    authors: [{ name: "a-zcare", id: 0n }],
    settings,
    contextMenus: {
        "user-context": (children, { user }: { user?: User }) => {
            const url = dashboardUrl();
            const account = UserStore.getCurrentUser();
            if (!account || !user || user.id === account.id) return;

            children.push(
                <Menu.MenuItem
                    id="mute-sync"
                    label="Mute Sync"
                    disabled={!url}
                    action={() => {
                        if (!url) return;
                        url.hash = new URLSearchParams({ target: user.id, account: account.id }).toString();
                        void VencordNative.native.openExternal(url.href);
                    }}
                />
            );
        },
    },
});
