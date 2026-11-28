const assert = require("node:assert/strict");
const fs = require("node:fs");
const test = require("node:test");
const vm = require("node:vm");

test("invitation composition keeps the password out of network requests", async () => {
    const elements = new Map();
    const element = id => {
        if (!elements.has(id)) elements.set(id, {});
        return elements.get(id);
    };
    element("invite-form").reset = () => { element("invite-password").value = ""; };
    const requests = [];
    const clipboard = [];
    const listeners = {};
    const context = vm.createContext({
        document: { getElementById: element },
        location: { hash: "", origin: "https://fixture.example" },
        navigator: { clipboard: { writeText: async message => { clipboard.push(message); } } },
        URLSearchParams,
        window: { addEventListener: (name, callback) => { listeners[name] = callback; } },
        fetch: (path, options) => {
            if (path === "/api/me") return new Promise(() => {});
            requests.push({ path, options });
            return Promise.resolve({ ok: true, json: async () => ({ code: "fixture-code" }) });
        },
    });
    vm.runInContext(fs.readFileSync(__dirname + "/app.js", "utf8"), context);
    vm.runInContext('adminGroups.add("different-group")', context);
    const submit = () => element("invite-form").onsubmit({ preventDefault() {} });
    element("group").value = "non-admin-group";
    await submit();
    assert.equal(requests.length, 0);

    element("group").value = "different-group";
    element("invite-password").value = "fixture group password";
    await submit();
    assert.equal(requests[0].path, "/api/group/different-group/invitations");
    assert.equal(requests[0].options.body, "{}");
    assert.equal(element("invite-password").value, "");
    await element("copy-invitation").onclick();
    assert.deepEqual(clipboard, [
        "Сайт: https://fixture.example\nGroup ID: different-group\nInvitation code: fixture-code\nGroup password: fixture group password",
    ]);
    assert.equal(element("copy-invitation").disabled, true);

    element("invite-password").value = "second fixture password";
    const pending = submit();
    listeners.pagehide();
    await pending;
    await element("copy-invitation").onclick();
    assert.equal(clipboard.length, 1);
});
