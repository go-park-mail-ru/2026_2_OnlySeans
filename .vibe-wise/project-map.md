# Project Map

## Purpose

OnlySeans is a film catalog and discovery service inspired by Kinopoisk.

## Requirements

- A shared space lists discussion topics. Opening a topic opens a live chat.
- A chat can be general or linked to a specific film. Film chats appear on that film's page.
- Users can create topics and specify a film. The frontend preselects the film when users create a topic from its page.
- People can reply to messages and react to them.
- Each topic has one title, and the topic list displays its creator.

## Components

- The Go API gateway exposes film routes and calls internal services over gRPC. See `api-gateway/internal/delivery/router/router.go` and `api-gateway/cmd/app.go`.
- Catalog serves film data. The gateway has routes for film detail and film reviews.
- Auth resolves session cookies to account IDs and uses Redis as its session store. See `api-gateway/internal/middleware/auth.go` and `services/auth/cmd/app.go`.
- PostgreSQL migration 000040 extends the existing film_discussion table with public topic UUIDs, titles, and an optional film link, including support for multiple topics per film. Internal numeric discussion IDs and message IDs are preserved. The database enforces same-topic replies and unique reactions. Development fixtures for fresh seed runs include a general topic, a film topic, a reply, a reaction, and a moderation task.
- No chat route, service, or WebSocket handler was found in the Go backend.

## Main Flow

Existing film page data: frontend → HTTP API gateway → catalog over gRPC → PostgreSQL.

Proposed by the learner: on opening a topic, the frontend requests its messages and opens a live WebSocket chat. The frontend handles incoming reaction events. Chat service placement, the exact shape of reactions in the history response, and persistence semantics are open. The learner proposed returning reactions as part of each message, associating each reaction with a user, and checking for an existing matching reaction before adding it. Proposed WebSocket behavior: handle a duplicate add as a no-op and broadcast only after a successful insert is committed.

Agreed data model: each topic has a UUID and can reference a film. One topic has one message stream, so the topic itself represents the chat without a separately stored chat record. Messages belong to the topic. A reply stores the original message ID. The server looks up that ID within the current topic and saves the reply only if it finds a match. A reaction links a message, account, and emoji. The learner approved two additions proposed by Codex: a nullable foreign key to the film and a unique constraint on the reaction triple.

Agreed first API slice: the API gateway calls a dedicated Go discussion service over gRPC. GET /discussions and GET /films/{film_id}/discussions provide cursor-paginated lists with current creator summaries. The discussion service will use the shared PostgreSQL database.

## Data and Trust Boundaries

Session identity comes from the auth service. Discussion messages reference the account and topic in PostgreSQL. The public topic UUID maps to its internal numeric discussion ID. Migration 41 adds a nullable creator account reference and sorted indexes for the global and film-specific topic lists. Moderation tasks retain their existing message references.

## Build and Deployment

Docker Compose runs the API gateway, Go services, PostgreSQL, and Redis. A fresh database applies migration 40 through db/apply_all.sql. Existing databases use db/upgrade_calendar.sql. The frontend is maintained in a separate repository linked from the root README.

## Unknowns

Exact history response and event shape, service placement, and transport implementation.
