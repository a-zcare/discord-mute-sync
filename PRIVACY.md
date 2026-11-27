# Privacy

The server stores verified Discord account IDs and usernames, selected mute target IDs, group membership, mute history, delivery and manual confirmation records, personal exceptions, device sessions, and access revocation history. Group members can see mute target IDs, initiators, and the group member list. Group administrators can see group device metadata and revoke access.

The OAuth2 access token is used in memory for the identify request. The application does not persist it or request email, messages, friends or voice data. It uses its own session cookie. Group passwords and session or invitation credentials are stored as hashes. Backups contain the same private records as the database. Restrict access to the server, configuration and backup files.

Use synthetic data in fixtures and reports. To request deletion of private records, contact the group operator. The development preview has no automated retention or deletion workflow.
