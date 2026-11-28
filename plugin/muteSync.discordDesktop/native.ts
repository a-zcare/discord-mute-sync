// SPDX-License-Identifier: GPL-3.0-or-later

import { IpcMainInvokeEvent, safeStorage } from "electron";

const storageWithBackend = safeStorage as typeof safeStorage & { getSelectedStorageBackend?: () => string; };

function requireProtectedStorage() {
    if (process.platform !== "win32" || !safeStorage.isEncryptionAvailable()) {
        throw new Error("secure-storage-unavailable");
    }
    if (storageWithBackend.getSelectedStorageBackend?.() === "basic_text") {
        throw new Error("secure-storage-backend-unprotected");
    }
}

export function diagnoseSecureStorage(_: IpcMainInvokeEvent) {
    const available = process.platform === "win32" && safeStorage.isEncryptionAvailable();
    const backend = storageWithBackend.getSelectedStorageBackend?.() ?? "platform-default";
    let roundTrip = false;
    let error = "";
    if (!available) error = "encryption-unavailable";
    else if (backend === "basic_text") error = "unprotected-backend";
    else {
        try {
            const probe = `MuteSync secure storage check ${process.pid} ${Date.now()}`;
            const encrypted = safeStorage.encryptString(probe);
            roundTrip = safeStorage.decryptString(encrypted) === probe;
            if (!roundTrip) error = "roundtrip-failed";
        } catch {
            error = "encryption-call-failed";
        }
    }
    return {
        platform: process.platform,
        electron: process.versions.electron ?? "unknown",
        available,
        backend,
        roundTrip,
        error,
    };
}

export function sealPairing(_: IpcMainInvokeEvent, code: string) {
    requireProtectedStorage();
    if (!/^[a-f0-9]{64}$/.test(code)) throw new Error("invalid-pairing-format");
    return safeStorage.encryptString(code).toString("base64");
}

export function unsealPairing(_: IpcMainInvokeEvent, encrypted: string) {
    requireProtectedStorage();
    if (encrypted.length > 2048) throw new Error("invalid-encrypted-pairing");
    const code = safeStorage.decryptString(Buffer.from(encrypted, "base64"));
    if (!/^[a-f0-9]{64}$/.test(code)) throw new Error("Invalid pairing credential");
    return code;
}
