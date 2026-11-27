# Vencord compatibility

Source snapshot `ff5810de5ac334c912321d7528d6d923d28c2db5`. The prototype uses the documented user-plugin source directory and Vencord's context-menu and settings APIs.

| Upstream plugin | Finding |
| --- | --- |
| ReviewDB | Registers a `user-context` hook and uses Vencord's menu component with the selected user's ID. |
| RoleColorEverywhere | Uses guild role color data and has an existing voice member list option. It can be enabled independently to show role colors. |
| BetterRoleDot | Uses Discord's role UI to change dot presentation. It provides no per-guild Mute Sync role policy. |

The typed media engine exposes a local-mute selector and internal engine mute methods. Type declarations alone do not establish a supported muting API, the lifetime of changes, ownership when users change the built-in control, or runtime compatibility. The prototype calls no Discord-internal mute methods. A user can use Discord's built-in audio controls and record their confirmation in the dashboard. Automatic audio mute, ordinary mute capture, and Mute Sync voice annotations remain pending.

The plugin is GPL-3.0-or-later. Vencord is GPL-3.0 and carries its notices in derived distributions. This prototype uses Vencord APIs and contains original plugin source. The independent server and dashboard use the repository's MIT license. If distributing a Vencord build, retain the upstream notices and provide the corresponding source.

Vencord is an unofficial Discord client modification. Upstream states that using it violates Discord's terms. Discord updates can break custom integrations. The pinned build was compiled and type checked on Linux. Runtime behavior on Windows with Discord Desktop requires a separate test.

- [Vencord source](https://github.com/Vendicated/Vencord/tree/ff5810de5ac334c912321d7528d6d923d28c2db5)
- [Vencord documentation](https://docs.vencord.dev/)
