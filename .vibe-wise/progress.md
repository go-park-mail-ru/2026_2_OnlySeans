# Learning Progress

## Real-time chats

- Learner proposed WebSocket for live updates and sending reactions as messages for frontend handling.
- Learner proposed that the frontend requests message history when opening a topic.
- Learner proposed including reactions in each message returned by the history request.

- Learner proposed associating each reaction with its user and checking whether that reaction already exists before adding it again.

- Introduced: concurrent requests can both see no reaction before inserting. A PostgreSQL unique constraint on message, account, and emoji together with conflict handling can enforce one reaction and avoid a second live event.

- Learner proposed user-created topics with a UUID and film tag, film preselection on the film page, and initially a chat foreign key to the topic UUID.
- Learner simplified the model to a topic representing its single chat because the relationship is one to one.

- Learner proposed sending the original message ID and validating it by looking up that message within the current topic before saving the reply.

- Learner proposed replacing the existing chat seed fixtures with fixtures for the new model.
- Existing seed fixtures include a discussion, a message, and a pending moderation task used by db/tests/check.sql. Seed application version 1 is skipped on previously seeded databases.

- Implemented after approval: migration 40 and new chat fixtures for fresh seed runs. PostgreSQL 18.1 verified fresh and existing schema paths, seed and schema retries, seed rollback, preserved moderation links, same-topic replies, and reaction uniqueness. The 41 existing SQL checks passed.

- Discussed cursor pagination for a list that receives new topics. The learner proposed a shared discussion listing and a film-specific listing.

- Learner decided to use one title without a subtopic and wants the topic creator stored and displayed.

- Learner proposed including the creator profile identifier, nickname, and avatar in the discussion response to avoid per-topic frontend requests.

- Learner proposed resolving each creator's current profile by its ID.
- Explained that a list query can join the shared account and avatar data by creator ID, retaining older topics with an unknown creator and avoiding a separate lookup for every topic.

- Learner proposed placing discussions in a dedicated microservice.

- Learner approved the two discussion list contracts and the response shape discussed for the first service slice.

- Learner narrowed the implementation to the database migration. Migration 41 adds optional creator_id, preserves topics when an account is physically deleted, and adds the global and film-filtered cursor indexes.

- Learner requested service architecture consistent with reviews and catalog. Discussion listing now flows from the gRPC handler through ListDiscussionsUseCase and the domain repository port to PostgreSQL. The service uses the common storage logger. Use-case and gateway Go tests passed.

## Message history

- Discussed loading recent messages in pages and requesting older pages by the oldest message ID.
- The learner favored returning reply previews directly in the history response. Current interpretation: derive the preview from the original message via reply_to_message_id, so it reflects edits. For a deleted original, the learner approved keeping the reply visible and showing “Сообщение удалено” in the quote. The API should return a deletion flag and omit the original text.

## Pending decision

Discussion list integration remains in progress. Local Compose and OpenAPI wiring and an end-to-end run against PostgreSQL remain from the approved scope.

History API design pending confirmation: GET /discussions/{discussion_id}/messages, default page size 30, older pages via before_id and next_before_id, chronological order inside each page, live reply previews with a deleted state, and reaction summaries per message.

- When planning message deletion, remind the learner to decide whether soft-deleted message text is retained for moderation or cleared. The deletion operation and WebSocket event are deferred.
- For the current step, the user asked to recap the read-only message history endpoint before implementation.
