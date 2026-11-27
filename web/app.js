"use strict";

const byId = id => document.getElementById(id);
const status = byId("status");
const group = byId("group");
const target = byId("target");
let user, socket, retry, revision = 0, delay = 500, generation = 0;
const entries = new Map();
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
    for (const [id, actors] of entries) {
        if (!id.includes(filter)) continue;
        const row = document.createElement("li");
        row.textContent = id + " · " + Array.from(actors).join(", ");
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

function selectGroup() {
    generation++;
    clearTimeout(retry);
    socket?.close();
    revision = 0;
    entries.clear();
    history.length = 0;
    render();
    byId("mutes").hidden = !group.value;
    if (group.value) connect();
    else status.textContent = "Join a group to start";
}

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
    try {
        await request("/api/logout", {});
        location.replace("/");
    } catch (error) {
        status.textContent = error.message;
    }
};
load();
