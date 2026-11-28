"use strict";

const byId = id => document.getElementById(id);
const status = byId("status");
const group = byId("group");
const target = byId("target");
let user, socket, retry, revision = 0, delay = 500, generation = 0;
const entries = new Map();
const versions = new Map();
let exceptions = new Set();
const history = [];

const snowflake = /^[1-9][0-9]{16,19}$/;
const link = new URLSearchParams(location.hash.slice(1));
if (snowflake.test(link.get("target") ?? "") && snowflake.test(link.get("account") ?? "")) {
    sessionStorage.setItem("mute-target", link.get("target"));
    sessionStorage.setItem("mute-account", link.get("account"));
    historyReplace();
}

function historyReplace() {
    window.history.replaceState(null, "", location.pathname + location.search);
}

async function request(path, data) {
    const response = await fetch(path, data === undefined ? {} : {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(data),
    });
    if (!response.ok) throw new Error(await response.text());
    if (response.status !== 204) return response.json();
}

function groupPath() {
    return "/api/group/" + encodeURIComponent(group.value);
}

function render() {
    const filter = byId("search").value.trim();
    const list = byId("active");
    list.replaceChildren();
    byId("count").textContent = entries.size + " active mute(s)";
    for (const [id, actors] of entries) {
        if (!id.includes(filter)) continue;
        const row = document.createElement("li");
        row.textContent = id + " · " + Array.from(actors).join(", ");
        const excluded = exceptions.has(id);
        const exception = document.createElement("button");
        exception.textContent = excluded ? "Remove my exception" : "Except for me";
        exception.onclick = async () => {
            const current = generation;
            try {
                await request(groupPath() + "/exception", { target: id, active: !excluded });
                await loadExceptions(current);
            } catch (error) { status.textContent = error.message; }
        };
        row.append(exception);
        if (!excluded) {
            const confirm = document.createElement("button");
            confirm.textContent = "Confirm manual mute";
            confirm.onclick = async () => {
                try {
                    const result = await request(groupPath() + "/confirm", { target: id, revision: versions.get(id) });
                    status.textContent = result.recorded ? "Manual mute confirmation saved." : "Already confirmed or superseded.";
                } catch (error) { status.textContent = error.message; }
            };
            row.append(confirm);
        }
        if (actors.has(user)) {
            const remove = document.createElement("button");
            remove.textContent = "Remove my mute";
            remove.onclick = () => mutate(id, false);
            row.append(remove);
        }
        list.append(row);
    }
    byId("history").replaceChildren(...history.map(event => {
        const row = document.createElement("li");
        row.textContent = new Date(event.created * 1000).toLocaleString() +
            " · " + event.actor + (event.active ? " added " : " removed ") + event.target;
        return row;
    }));
}

function connect() {
    const current = generation;
    const url = new URL(groupPath() + "/stream", location.href);
    url.protocol = "wss:";
    url.searchParams.set("after", revision);
    socket = new WebSocket(url);
    socket.onopen = () => { if (current === generation) status.textContent = "Connected"; };
    socket.onmessage = ({ data }) => {
        if (current !== generation) return;
        for (const event of JSON.parse(data)) {
            if (event.revision <= revision) continue;
            const actors = entries.get(event.target) ?? new Set();
            if (event.active) actors.add(event.actor);
            else actors.delete(event.actor);
            if (actors.size) entries.set(event.target, actors);
            else entries.delete(event.target);
            revision = event.revision;
            versions.set(event.target, revision);
            history.unshift(event);
            if (history.length > 50) history.pop();
        }
        delay = 500;
        render();
        request(groupPath() + "/ack", { revision }).catch(() => {
            if (current === generation) status.textContent = "Delivery confirmation failed";
        });
    };
    socket.onclose = ({ code }) => {
        if (current !== generation) return;
        if (code === 1008) {
            status.textContent = "Group or device access revoked";
            byId("mutes").hidden = true;
            return;
        }
        status.textContent = "Disconnected. Reconnecting…";
        retry = setTimeout(connect, delay + Math.random() * 300);
        delay = Math.min(delay * 2, 30000);
    };
}

let adminGroups = new Set();
let invitationMessage = "";
let invitationGeneration = 0;

function clearInvitation() {
    invitationGeneration++;
    invitationMessage = "";
    byId("invite-form").reset();
    byId("generate-invite").disabled = false;
    byId("copy-invitation").disabled = true;
    byId("invite-status").textContent = "";
}

function selectGroup() {
    clearInvitation();
    byId("invite-members").hidden = !adminGroups.has(group.value);
    byId("invite-members").open = false;
    generation++;
    clearTimeout(retry);
    socket?.close();
    revision = 0;
    entries.clear();
    versions.clear();
    byId("pair-code").value = "";
    byId("copy-code").disabled = true;
    exceptions = new Set();
    byId("members").replaceChildren();
    history.length = 0;
    render();
    byId("mutes").hidden = !group.value;
    if (group.value) {
        loadExceptions(generation).catch(error => { status.textContent = error.message; });
        connect();
    }
    else status.textContent = "Join a group to start";
}

async function loadExceptions(current) {
    const result = await request(groupPath() + "/exceptions");
    if (current !== generation) return;
    exceptions = new Set(result);
    render();
}

async function loadMembers() {
    const current = generation;
    const data = await request(groupPath() + "/members");
    if (current !== generation) return;
    const rows = data.members.map(member => {
        const row = document.createElement("li");
        row.textContent = member.name + " · " + member.role +
            (member.device ? " · last sign-in " + new Date(member.seen * 1000).toLocaleString() +
                " · delivered through revision " + member.revision : "");
        if (data.admin && member.user !== user) {
            for (const device of member.device ? ["", member.device] : [""]) {
                const revoke = document.createElement("button");
                revoke.textContent = device ? "Revoke device" : "Remove member";
                revoke.onclick = async () => {
                    if (!window.confirm(revoke.textContent + "?")) return;
                    try {
                        await request(groupPath() + "/revoke", { user: member.user, device });
                        await loadMembers();
                    } catch (error) { status.textContent = error.message; }
                };
                row.append(revoke);
            }
        }
        return row;
    });
    byId("members").replaceChildren(...rows);
}

byId("members-panel").ontoggle = event => {
    if (event.currentTarget.open && group.value) loadMembers().catch(error => { status.textContent = error.message; });
};

async function mutate(id, active) {
    try {
        await request(groupPath() + "/mute", { target: id, active });
        status.textContent = "Saved. Apply audio changes in Discord.";
    } catch (error) {
        status.textContent = error.message;
    }
}

async function load() {
    try {
        const account = await request("/api/me");
        const expected = sessionStorage.getItem("mute-account");
        if (expected && expected !== account.user) {
            byId("private").hidden = false;
            byId("join").closest("details").hidden = true;
            group.disabled = true;
            status.textContent = "Sign out and use the Discord account that opened Mute Sync.";
            return;
        }
        user = account.user;
        adminGroups = new Set(account.admin_groups ?? []);
        target.value = sessionStorage.getItem("mute-target") ?? "";
        byId("private").hidden = false;
        byId("login").hidden = true;
        group.replaceChildren(...account.groups.map(id => new Option(id, id)));
        selectGroup();
    } catch (error) {
        byId("login").hidden = false;
        status.textContent = error.message;
    }
}

group.onchange = selectGroup;
byId("search").oninput = render;
byId("mute").onsubmit = event => {
    event.preventDefault();
    mutate(target.value, true);
};
byId("join").onsubmit = async event => {
    event.preventDefault();
    const form = event.currentTarget;
    try {
        await request("/api/join", Object.fromEntries(new FormData(form)));
        form.reset();
        await load();
    } catch (error) {
        status.textContent = error.message;
    }
};
byId("logout").onclick = async () => {
    clearInvitation();
    try {
        await request("/api/logout", {});
        location.replace("/");
    } catch (error) {
        status.textContent = error.message;
    }
};
byId("invite-form").onsubmit = async event => {
    event.preventDefault();
    const groupID = group.value;
    if (!adminGroups.has(groupID)) return;
    const password = byId("invite-password").value;
    clearInvitation();
    const current = invitationGeneration;
    byId("generate-invite").disabled = true;
    try {
        const { code } = await request(groupPath() + "/invitations", {});
        if (current !== invitationGeneration) return;
        invitationMessage = [
            "Сайт: " + location.origin,
            "Group ID: " + groupID,
            "Invitation code: " + code,
            "Group password: " + password,
        ].join("\n");
        byId("copy-invitation").disabled = false;
        byId("invite-status").textContent = "Invitation ready to copy.";
    } catch (error) {
        if (current === invitationGeneration) byId("invite-status").textContent = error.message;
    } finally {
        if (current === invitationGeneration) byId("generate-invite").disabled = false;
    }
};

byId("copy-invitation").onclick = async () => {
    const current = invitationGeneration;
    const message = invitationMessage;
    if (!message) return;
    try {
        await navigator.clipboard.writeText(message);
        if (current !== invitationGeneration || message !== invitationMessage) return;
        clearInvitation();
        byId("invite-status").textContent = "Invitation copied.";
    } catch {
        if (current === invitationGeneration) byId("invite-status").textContent = "Could not copy. Check clipboard permissions and retry.";
    }
};

window.addEventListener("pagehide", clearInvitation);

load();

byId("pair").onclick = async () => {
    const current = generation;
    try {
        const result = await request(groupPath() + "/plugin-code", {});
        if (current !== generation) return;
        byId("pair-code").value = result.code;
        byId("copy-code").disabled = false;
        status.textContent = "Desktop pairing code created. It expires in 8 hours.";
    } catch (error) {
        status.textContent = error.message;
    }
};
byId("copy-code").onclick = async () => {
    try {
        await navigator.clipboard.writeText(byId("pair-code").value);
        status.textContent = "Code copied. Paste it into Mute Sync settings.";
    } catch {
        byId("pair-code").type = "text";
        byId("pair-code").select();
    }
};
