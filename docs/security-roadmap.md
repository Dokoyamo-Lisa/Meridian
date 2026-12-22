# Security: the next steps

What [health checks](health.md) and [Security](../SECURITY.md) describe is in place. This page lists what is
**not** done yet, in the order it makes sense to do it: what each step needs first, and how to tell that it is
finished. Nothing here is a promise of a date.

| | Step | Needs first |
| --- | --- | --- |
| 1 | [Narrower tokens and rights](#1-narrower-tokens-and-rights) | - |
| 2 | [Proving who you are again](#2-proving-who-you-are-again-before-serious-steps) | - (shares the list of serious steps with 1) |
| 3 | [A record kept elsewhere](#3-a-record-kept-elsewhere) | 1, for a right that can only add to it |
| 4 | [Cutting one server off](#4-cutting-one-server-off) | 2 and 3 |
| 5 | [Practising a restore](#5-practising-a-restore) | 1 and 3 |

## 1. Narrower tokens and rights

**Today** an API token reads everything of its account or may change everything a token may change. A token made for
one job (a monitoring page, a script that registers an address) can do far more than the job. It can have an end date, and the
panel shows when and from where it was last used.

**To do**: rights by area (servers, users, protocols, health, statistics; read or change) and, if wanted, by server; an
end date by default; the address ranges a token may be used from; the same rights for MCP tools. Each server's own agent token is already limited to that server; write down and test that it stays so.

**Depends on**: every route naming the area it belongs to, in `apiOps`, next to its scope. Tokens made before keep
the rights they have and are marked as wide, with a way to narrow them.

**Finished when**

- a test walks every route in `apiOps` with a token of every area and only the matching ones answer; a route without an
  area fails the build;
- a token for one server gets "not found" for another server's objects, in lists as well as by number;
- an expired token, and one used from an address outside its ranges, are refused and the refusal is in the change log;
- a token made before the upgrade works as before and the panel lists it as wide.

## 2. Proving who you are again before serious steps

**Today** a signed-in browser may take every step after a confirmation. Whoever gets hold of an open session has the same
power.

**To do**: a fresh proof (passkey, or password and second factor) no older than a few minutes before the steps that hurt most: turning
protections off, stopping a process or quarantining a file, a server's console, setup scripts, making tokens, downloading or restoring
a backup, deleting a server, changing the sign-in itself. The proof belongs to the session and the kind of step and is spent by it.

**Depends on**: the passkey and two-factor sign-in there is today; one list of serious steps in the code, used by the
routes, the UI and the tests. Decide first what happens to someone who has only a password.

**Finished when**

- each step on the list is refused by the API without a fresh proof, whatever the UI does, and accepted once with it;
- a proof from another session, another step or an older time is refused;
- the change log says which way it was proved;
- somebody whose passkey is lost still gets back in with the command on the panel's own server, and the guide says how.

## 3. A record kept elsewhere

**Today** the change log and the findings are in the panel's own database: who controls the panel can change them.

**To do**: chain the entries (each holds the digest of the one before it) and send them, as they happen, to a place the panel can
only add to: a syslog server over TLS, or a storage bucket whose objects cannot be changed for a time. A command that checks the chain
against the copy. Secrets stay out, as they do now.

**Depends on**: 1, for the credential that can add and nothing else; the owner choosing the place - only a reputable
provider, over HTTPS or TLS.

**Finished when**

- changing, removing or reordering one entry in the database is found by the check, which names the first wrong one;
- with the other side unreachable for a day, entries wait, nothing is lost, and the panel says so;
- the panel's credential cannot change or delete what it sent - tried against the real service, not a stand-in;
- a test looks for every secret-named field in what is sent and finds none.

## 4. Cutting one server off

**Today** a server that looks broken into can have a process stopped or an address blocked. There is no single step that contains it.

**To do**: *Isolate this server*, by a person's click only: new connections are refused except from the panel and the addresses
the supervisor names; its credentials for other servers (exits, relays, shares) stop working there; users' links leave it out. What was seen is kept first. *End isolation* puts everything back.

**Depends on**: 2 (it cuts people off) and 3 (the record must not be on the server in doubt); the port policy's
rules and its 10-minute trial; new keys for the exits a server used.

**Finished when**

- in the local test VM: SSH from the named address and the agent's link stay, everything else is closed over IPv4 and IPv6,
  containers' published ports included;
- a trial that nobody confirms ends by itself, also with the panel unreachable;
- the isolated server's old credentials are refused by every other server at once, and the other servers' users notice nothing;
- ending it brings back exactly the rules and links from before; a core is never restarted by it.

## 5. Practising a restore

**Today** backups are written and can be restored; whether one works is known only when it is needed.

**To do**: a command and a monthly job that restore the newest backup into a temporary folder, open it, run the migrations and the
database's own check, compare counts, and delete it again - without touching the running panel or contacting any server. A written exercise
for losing the panel's machine altogether, with how long it took.

**Depends on**: 1, so a backup place's credential can be read-only; 3, so what happened after the backup can be read
elsewhere; room on the disk for one copy.

**Finished when**

- a damaged or truncated backup fails the practice and raises a notification that says what to do;
- the practice makes no connection to a server or a user, shown by a test;
- a panel restored on an empty machine has its servers connected again without touching their traffic, tried in the
  local VMs from the written steps alone;
- the panel shows when a restore was last practised and how long it took.
