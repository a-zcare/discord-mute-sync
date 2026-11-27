// SPDX-License-Identifier: GPL-3.0-or-later

import { IpcMainInvokeEvent, safeStorage } from "electron";

export function sealPairing(_: IpcMainInvokeEvent, code: string) {
    if (process.platform !== "win32" || !safeStorage.isEncryptionAvailable() || !/^[a-f0-9]{64}$/.test(code)) {
        throw new Error("Windows secure storage unavailable");
    }
    return safeStorage.encryptString(code).toString("base64");
}

export function unsealPairing(_: IpcMainInvokeEvent, encrypted: string) {
    if (process.platform !== "win32" || !safeStorage.isEncryptionAvailable() || encrypted.length > 2048) {
        throw new Error("Windows secure storage unavailable");
    }
    const code = safeStorage.decryptString(Buffer.from(encrypted, "base64"));
    if (!/^[a-f0-9]{64}$/.test(code)) throw new Error("Invalid pairing credential");
    return code;
}
